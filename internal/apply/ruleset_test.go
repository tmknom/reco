package apply

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/setting"
)

// TestApplyPlan_RulesetValueUpdateAndCreation は、既存の Ruleset の値の変更と Ruleset の作成が混ざる変更計画を、
// 承認を一度だけ求めてから、宣言の並びで別々の論理的な設定変更として実行することを確かめる。
// 値の変更を先に宣言し、作成を先に並べ替える実装を失敗させる。
//
//trace:checks INV-003 FR-010 FR-011
func TestApplyPlan_RulesetValueUpdateAndCreation(t *testing.T) {
	protect := githubtest.RulesetSummaryBody{ID: 42, Name: "protect"}
	release := githubtest.RulesetSummaryBody{ID: 43, Name: "release"}
	updated := protectRulesetBody(42, "protect", setting.RulesetEnforcementActive)
	created := protectRulesetBody(43, "release", setting.RulesetEnforcementActive)
	baseURL, server := newSequenceServer(t,
		okRepository(1, false, false), okRulesets(protect), okRuleset(protectRulesetBody(42, "protect", setting.RulesetEnforcementDisabled)),
		okRuleset(updated),
		okRepository(1, false, false), okRulesets(protect), okRuleset(updated),
		okRepository(1, false, false), okRulesets(protect),
		createdRuleset(created),
		okRepository(1, false, false), okRulesets(protect, release), okRuleset(created),
	)
	calls := 0
	approve := func(context.Context) error {
		calls++
		return nil
	}
	var out bytes.Buffer
	p := newPlan(t, rulesetValueMismatch(t, "protect", 42), rulesetMismatch(t, "release", setting.Absent()))

	err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve, After: elapsedAtOnce}, newClient(baseURL), p)

	if err != nil {
		t.Fatalf("applyPlan() error = %v", err)
	}
	if calls != 1 {
		t.Errorf("approve calls = %d, want 1", calls)
	}
	wantRequests := []string{
		"GET /repos/owner/repo", "GET /repos/owner/repo/rulesets", "GET /repos/owner/repo/rulesets/42",
		"PUT /repos/owner/repo/rulesets/42",
		"GET /repos/owner/repo", "GET /repos/owner/repo/rulesets", "GET /repos/owner/repo/rulesets/42",
		"GET /repos/owner/repo", "GET /repos/owner/repo/rulesets",
		"POST /repos/owner/repo/rulesets",
		"GET /repos/owner/repo", "GET /repos/owner/repo/rulesets", "GET /repos/owner/repo/rulesets/43",
	}
	if !slices.Equal(server.RequestLines(), wantRequests) {
		t.Errorf("requests = %v, want %v", server.RequestLines(), wantRequests)
	}
	if !strings.Contains(out.String(), "Apply complete.") {
		t.Errorf("got Out %q, want it to contain %q", out.String(), "Apply complete.")
	}
}
