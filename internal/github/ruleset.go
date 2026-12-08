package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// observeRulesets は、公開範囲が取得条件に当たれば Ruleset の要求を一つも送らずに一覧を観測不能とし、当たらなければ一覧を読む。
// 詳細は scope にある Ruleset にだけ一覧の並びで読み、ほかの Ruleset は値を読まないまま一覧の並びに残す。
// 公開と観測したあとの失敗の扱いは、Rulesets の設計の読み取り要求に従う。
func (c *Client) observeRulesets(ctx context.Context, reference repository.Reference, private bool, scope observation.Scope) (observation.Rulesets, error) {
	if reason, unavailable := observation.UnavailableForVisibility(setting.RulesetResource, private); unavailable {
		return observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](reason)}, nil
	}
	items, err := c.listSinglePage(ctx, c.rulesetsExcludingParentsURL(reference))
	if err != nil {
		return observation.Rulesets{}, err
	}
	summaries, err := decodeRulesetSummaries(items)
	if err != nil {
		return observation.Rulesets{}, err
	}
	existing := make([]observation.Ruleset, len(summaries))
	for i, summary := range summaries {
		if !scope.IncludesRuleset(summary.name) {
			existing[i] = observation.UnreadRuleset(summary.id, summary.name)
			continue
		}
		existing[i], err = c.observeRuleset(ctx, reference, summary)
		if err != nil {
			return observation.Rulesets{}, fmt.Errorf("ruleset %q: %w", summary.name, err)
		}
	}
	return observation.Rulesets{Existing: observation.Observed(existing)}, nil
}

// observeRuleset は、一覧の要素 summary の Ruleset の詳細を読み、一覧と同じ実体から読んだと確かめる。
func (c *Client) observeRuleset(ctx context.Context, reference repository.Reference, summary rulesetSummary) (observation.Ruleset, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.rulesetURL(reference, summary.id), nil, http.StatusOK)
	if err != nil {
		return observation.Ruleset{}, err
	}
	detail, err := decodeRuleset(body)
	if err != nil {
		return observation.Ruleset{}, err
	}
	if err := checkRulesetDetail(summary, detail); err != nil {
		return observation.Ruleset{}, err
	}
	return detail, nil
}

// checkRulesetDetail は、詳細 detail が一覧の要素 summary と同じ実体から読んだものかを確かめる。
// ID か名前が違えば、二つの要求のあいだに作り直されたか、別の Ruleset を読んだため、値を一覧の名前に結び付けない。名前は綴りの完全一致で比べる。
func checkRulesetDetail(summary rulesetSummary, detail observation.Ruleset) error {
	if detail.ID != summary.id || detail.Name != summary.name {
		return fmt.Errorf("%w: the ruleset differs from the one in the list", observation.ErrUnexpectedResponse)
	}
	return nil
}
