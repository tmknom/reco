package observationview

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// 解釈しなかったものの種類ごとに、種類と、引用符で囲んでエスケープした名前の一行を確かめる。
//
//trace:checks FR-004 QR-002
func TestUninterpretedPartText(t *testing.T) {
	cases := []struct {
		part observation.UninterpretedPart
		want string
	}{
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedTarget, Name: "push"}, want: `target: "push"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedEnforcement, Name: "enforced\n"}, want: `enforcement: "enforced\n"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedConditionsKey, Name: "ref_name.extra"}, want: `conditions key: "ref_name.extra"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedBypassActorType, Name: "Team"}, want: `bypass actor type: "Team"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedBypassMode, Name: "never"}, want: `bypass mode: "never"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedBypassActorKey, Name: "note"}, want: `bypass actor key: "note"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedRuleType, Name: "tag_name_pattern"}, want: `rule type: "tag_name_pattern"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedRuleKey, Rule: setting.RulesetRuleDeletion, Name: "extra"}, want: `deletion key: "extra"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedRuleParameter, Rule: setting.RulesetRulePullRequest, Name: "required_reviewers"}, want: `pull_request parameter: "required_reviewers"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedProtectionRuleType, Name: "custom_rule"}, want: `protection rule type: "custom_rule"`},
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedFieldNotReturned, Name: "rules"}, want: `field not returned: "rules"`},
		// GitHub が返した任意の名前を、行の区切りや表示の向きを変えずに一行に収める
		{part: observation.UninterpretedPart{Kind: observation.UninterpretedRuleType, Name: "x\n\"y\"\u202e"}, want: `rule type: "x\n\"y\"\u202e"`},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := UninterpretedPartText(tc.part); got != tc.want {
				t.Errorf("UninterpretedPartText() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("an undefined kind panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UninterpretedPartText() did not panic")
			}
		}()
		_ = UninterpretedPartText(observation.UninterpretedPart{Kind: observation.UninterpretedKind(99), Name: "x"})
	})
}
