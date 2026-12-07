package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// observeActionsPermissions は Actions permissions を読み取る。選択方式の Actions 許可条件は別の要求のため決めない。
func (c *Client) observeActionsPermissions(ctx context.Context, reference repository.Reference) (observation.ActionsPermissions, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.actionsPermissionsURL(reference), nil, http.StatusOK)
	if err != nil {
		return observation.ActionsPermissions{}, err
	}
	return decodeActionsPermissions(body)
}

// observeSelectedActions は、観測した Actions 許可ポリシーが取得条件に当たれば要求を送らずに観測不能とし、当たらなければ Selected actions を読み取る。
// selected と観測したあとの失敗は、二つの要求のあいだにポリシーが変わった可能性があっても観測不能にせず、error として返す。
func (c *Client) observeSelectedActions(ctx context.Context, reference repository.Reference, allowed observation.SettingObservation[setting.AllowedActionsPolicy]) (observation.SettingObservation[setting.SelectedActionsCriteria], error) {
	if reason, unavailable := selectedActionsUnavailability(allowed); unavailable {
		return observation.Unavailable[setting.SelectedActionsCriteria](reason), nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.selectedActionsURL(reference), nil, http.StatusOK)
	if err != nil {
		return observation.SettingObservation[setting.SelectedActionsCriteria]{}, err
	}
	return decodeSelectedActions(body)
}

// actionsPermissionsPayload は、必須の enabled の欠落と null をポインタで検出し、
// 公式の仕様が省略を許す2項目は欠落と null を区別するため、未解釈のまま受ける。
type actionsPermissionsPayload struct {
	Enabled            *bool           `json:"enabled"`
	AllowedActions     json.RawMessage `json:"allowed_actions"`
	SHAPinningRequired json.RawMessage `json:"sha_pinning_required"`
}

// decodeActionsPermissions は Actions permissions の応答本文を、Actions の有効状態、Actions 許可ポリシー、sha_pinning_required の観測結果に変換する。
// Actions が無効のときは、応答に値があっても設定の状態を示さないため読まない。
// 有効のときの allowed_actions と sha_pinning_required は、公式の仕様が省略を許すため、欠ければその設定だけを観測不能にし、既定値で補わない。
// sha_pinning_required は Actions の有効状態だけを取得条件とするため、ポリシーによらず観測値にする。
func decodeActionsPermissions(data []byte) (observation.ActionsPermissions, error) {
	p, fields, err := decodePayload[actionsPermissionsPayload](data)
	if err != nil {
		return observation.ActionsPermissions{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("enabled", p.Enabled)); err != nil {
		return observation.ActionsPermissions{}, err
	}
	if !*p.Enabled {
		return observation.ActionsPermissions{
			AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
			SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
		}, nil
	}
	allowed, err := optionalEnumObservation("allowed_actions", p.AllowedActions, setting.ParseAllowedActionsPolicy)
	if err != nil {
		return observation.ActionsPermissions{}, err
	}
	shaPinningRequired, err := optionalBoolObservation("sha_pinning_required", p.SHAPinningRequired)
	if err != nil {
		return observation.ActionsPermissions{}, err
	}
	return observation.ActionsPermissions{Enabled: true, AllowedActions: allowed, SHAPinningRequired: shaPinningRequired}, nil
}

// selectedActionsUnavailability は、観測した Actions 許可ポリシーから、Selected actions が観測不能になる理由を返す。
// ポリシーが観測不能なら、取得条件が成り立つかを判断できないため、Actions が無効のときも、知らない値か返らなかったときも、ポリシーと同じ理由にする。
// selected でないときの取得は 409 で拒まれ、送れば観測操作の失敗になり得るため、selected と確かめたときだけ送る。
// 読み取り要求を送るかもこの戻り値で決め、表す理由と送る条件を食い違わせない。
func selectedActionsUnavailability(allowed observation.SettingObservation[setting.AllowedActionsPolicy]) (reason observation.UnavailableReason, unavailable bool) {
	policy, ok := allowed.Value()
	if !ok {
		return allowed.UnavailableReason(), true
	}
	if policy != setting.AllowedActionsSelected {
		return observation.UpperSettingState(setting.AllowedActions), true
	}
	return nil, false
}

// selectedActionsPayload は、公式の仕様が省略を許す3項目の欠落と null を区別するため、未解釈のまま受ける。
type selectedActionsPayload struct {
	GitHubOwnedAllowed json.RawMessage `json:"github_owned_allowed"`
	VerifiedAllowed    json.RawMessage `json:"verified_allowed"`
	PatternsAllowed    json.RawMessage `json:"patterns_allowed"`
}

// decodeSelectedActions は Selected actions の応答本文を選択方式の Actions 許可条件の観測結果に変換する。
// 3項目は一つの値のため、一つでも欠ければ、残りを既定値で補わずに設定の全体を観測不能にする。null と型の違う値は契約外の応答とする。
// 許可パターンの要素をポインタで受けるのは、encoding/json が null の要素を string へ読むと空文字列のまま残し、欠けた値を空文字列と区別できなくなるため。
// 許可パターンは応答本文の一部のため、文言に入れない。
func decodeSelectedActions(data []byte) (observation.SettingObservation[setting.SelectedActionsCriteria], error) {
	var p selectedActionsPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return observation.SettingObservation[setting.SelectedActionsCriteria]{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	githubOwned, githubOwnedReturned, err := optionalValue[bool]("github_owned_allowed", p.GitHubOwnedAllowed)
	if err != nil {
		return observation.SettingObservation[setting.SelectedActionsCriteria]{}, err
	}
	verified, verifiedReturned, err := optionalValue[bool]("verified_allowed", p.VerifiedAllowed)
	if err != nil {
		return observation.SettingObservation[setting.SelectedActionsCriteria]{}, err
	}
	elements, patternsReturned, err := optionalValue[[]*string]("patterns_allowed", p.PatternsAllowed)
	if err != nil {
		return observation.SettingObservation[setting.SelectedActionsCriteria]{}, err
	}
	patterns := make([]string, len(elements))
	for i, pattern := range elements {
		if pattern == nil {
			return observation.SettingObservation[setting.SelectedActionsCriteria]{}, fmt.Errorf("%w: unsupported value: patterns_allowed", observation.ErrUnexpectedResponse)
		}
		patterns[i] = *pattern
	}
	if !githubOwnedReturned || !verifiedReturned || !patternsReturned {
		return observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableNotReturned), nil
	}
	return observation.Observed(setting.SelectedActionsCriteria{GitHubOwnedAllowed: githubOwned, VerifiedAllowed: verified, PatternsAllowed: patterns}), nil
}
