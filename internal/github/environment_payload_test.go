package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// environmentJSON は一覧の要素を作る。fields の値で既定の項目を置き換え、値が空文字列の項目は含めない。
func environmentJSON(fields map[string]string) string {
	values := map[string]string{
		"id":                       "161088068",
		"name":                     `"production"`,
		"can_admins_bypass":        "false",
		"protection_rules":         "[]",
		"deployment_branch_policy": "null",
	}
	maps.Copy(values, fields)
	var parts []string
	for _, k := range []string{"id", "name", "can_admins_bypass", "protection_rules", "deployment_branch_policy"} {
		if values[k] != "" {
			parts = append(parts, `"`+k+`": `+values[k])
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

//trace:checks FR-004 QR-002
func TestDecodeEnvironment(t *testing.T) {
	// actualShape は、reco が読まない項目 (node_id、url、reviewer の slug など) と branch_policy の保護ルールを含む、実際の応答の形。
	const actualShape = `{
		"id": 161088068,
		"node_id": "EN_kwDOAAAAAc4JiGZE",
		"name": "Prod/Eu",
		"url": "https://api.github.com/repos/owner/repo/environments/Prod%2FEu",
		"html_url": "https://github.com/owner/repo/deployments/activity_log?environments_filter=Prod%2FEu",
		"created_at": "2026-01-01T00:00:00Z",
		"updated_at": "2026-01-02T00:00:00Z",
		"can_admins_bypass": true,
		"protection_rules": [
			{"id": 1, "node_id": "GA_1", "type": "wait_timer", "wait_timer": 30},
			{"id": 2, "node_id": "GA_2", "type": "required_reviewers", "prevent_self_review": true, "reviewers": [
				{"type": "User", "reviewer": {"login": "octocat", "id": 583231, "type": "User", "node_id": "U_1"}},
				{"type": "Team", "reviewer": {"id": 42, "slug": "core", "name": "Core"}}
			]},
			{"id": 3, "node_id": "GA_3", "type": "branch_policy"}
		],
		"deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}
	}`

	successes := []struct {
		name string
		body string
		want observation.Environment
	}{
		{
			name: "null policy and no rules is all without protection",
			body: environmentJSON(nil),
			want: observation.Environment{ID: 161088068, Name: "production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
		},
		{
			name: "actual shape with unread fields is read",
			body: actualShape,
			want: observation.Environment{
				ID:                         161088068,
				Name:                       "Prod/Eu",
				DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected),
				Protection: observation.EnvironmentProtection{
					WaitTimer: observation.Observed(30),
					ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{
						Reviewers: []setting.Reviewer{{Type: setting.ReviewerUser, ID: 583231}, {Type: setting.ReviewerTeam, ID: 42}},
						Logins:    map[setting.Reviewer]string{{Type: setting.ReviewerUser, ID: 583231}: "octocat"},
					})),
					PreventSelfReview: observation.Observed(true),
					AdminBypass:       true,
				},
			},
		},
		{
			name: "rules of unknown types are kept as uninterpreted protection rules",
			body: environmentJSON(map[string]string{"protection_rules": `[{"type": "custom_rule"}, {"type": "wait_timer", "wait_timer": 5}]`}),
			want: observation.Environment{
				ID:                           161088068,
				Name:                         "production",
				DeploymentBranchPolicyMode:   observation.Observed(setting.DeploymentBranchPolicyAll),
				Protection:                   observation.EnvironmentProtection{WaitTimer: observation.Observed(5), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false)},
				UninterpretedProtectionRules: []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom_rule"}},
			},
		},
		{
			// 方式が分からないだけで、保護設定は読む。欠落を all と読むと、方式の変更を誤って示すため
			name: "missing deployment_branch_policy makes only the mode not returned",
			body: environmentJSON(map[string]string{"deployment_branch_policy": "", "protection_rules": `[{"type": "wait_timer", "wait_timer": 5}]`}),
			want: observation.Environment{
				ID:                         161088068,
				Name:                       "production",
				DeploymentBranchPolicyMode: observation.Unavailable[setting.DeploymentBranchPolicyMode](observation.UnverifiableNotReturned),
				Protection:                 observation.EnvironmentProtection{WaitTimer: observation.Observed(5), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false)},
			},
		},
		{
			// 欠落を [] と読むと、空集合、false、0 の観測値になり、失われる値を少なく示すため
			name: "missing protection_rules makes the three protection settings not returned and keeps the admin bypass and the mode",
			body: environmentJSON(map[string]string{"protection_rules": "", "can_admins_bypass": "true", "deployment_branch_policy": `{"protected_branches": true, "custom_branch_policies": false}`}),
			want: observation.Environment{
				ID:                         161088068,
				Name:                       "production",
				DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyProtectedBranches),
				Protection: observation.EnvironmentProtection{
					WaitTimer:         observation.Unavailable[int](observation.UnverifiableNotReturned),
					ReviewerSet:       observation.Unavailable[setting.ReviewerSet](observation.UnverifiableNotReturned),
					PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned),
					AdminBypass:       true,
				},
			},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeEnvironment(json.RawMessage(tc.body))
			if err != nil {
				t.Fatalf("decodeEnvironment() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeEnvironment() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name     string
		body     string
		contains []string
	}{
		{name: "missing id is unexpected response", body: environmentJSON(map[string]string{"id": ""}), contains: []string{"missing fields", "id"}},
		{name: "null id is unexpected response", body: environmentJSON(map[string]string{"id": "null"}), contains: []string{"unsupported value: id"}},
		{name: "missing name is unexpected response", body: environmentJSON(map[string]string{"name": ""}), contains: []string{"missing fields", "name"}},
		{name: "null name is unexpected response", body: environmentJSON(map[string]string{"name": "null"}), contains: []string{"unsupported value: name"}},
		{name: "missing can_admins_bypass is unexpected response", body: environmentJSON(map[string]string{"can_admins_bypass": ""}), contains: []string{"missing fields", "can_admins_bypass"}},
		{name: "null can_admins_bypass is unexpected response", body: environmentJSON(map[string]string{"can_admins_bypass": "null"}), contains: []string{"unsupported value: can_admins_bypass"}},
		// null は省略ではないため、欠落と違い観測不能にしない
		{name: "null protection_rules is unexpected response", body: environmentJSON(map[string]string{"protection_rules": "null"}), contains: []string{"unsupported value: protection_rules"}},
		{name: "non-array protection_rules is unexpected response", body: environmentJSON(map[string]string{"protection_rules": "{}"}), contains: []string{"protection_rules"}},
		{name: "non-object deployment_branch_policy is unexpected response", body: environmentJSON(map[string]string{"deployment_branch_policy": `"all"`}), contains: []string{"deployment_branch_policy"}},
		{name: "empty object names every required missing field", body: `{}`, contains: []string{"id", "name", "can_admins_bypass"}},
		{name: "null element names every required field as an unsupported value", body: `null`, contains: []string{"unsupported value: id, name, can_admins_bypass"}},
		{name: "empty name is unexpected response", body: environmentJSON(map[string]string{"name": `""`}), contains: []string{"unsupported value", "name"}},
		{name: "string id is unexpected response", body: environmentJSON(map[string]string{"id": `"1"`})},
		{name: "unsupported policy is unexpected response", body: environmentJSON(map[string]string{"deployment_branch_policy": `{"protected_branches": true, "custom_branch_policies": true}`}), contains: []string{"unsupported value", "deployment_branch_policy"}},
		{name: "invalid protection rule is unexpected response", body: environmentJSON(map[string]string{"protection_rules": `[{"type": "wait_timer", "wait_timer": null}]`}), contains: []string{"wait_timer"}},
		{name: "non-JSON element is unexpected response", body: `<html>`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeEnvironment(json.RawMessage(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeEnvironment() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.contains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeEnvironment() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeDeploymentBranchPolicyMode(t *testing.T) {
	successes := []struct {
		name string
		raw  json.RawMessage
		want observation.SettingObservation[setting.DeploymentBranchPolicyMode]
	}{
		{name: "absent is not returned", raw: nil, want: observation.Unavailable[setting.DeploymentBranchPolicyMode](observation.UnverifiableNotReturned)},
		{name: "null is all", raw: json.RawMessage(`null`), want: observation.Observed(setting.DeploymentBranchPolicyAll)},
		{name: "protected_branches true and custom_branch_policies false is protected_branches", raw: json.RawMessage(`{"protected_branches": true, "custom_branch_policies": false}`), want: observation.Observed(setting.DeploymentBranchPolicyProtectedBranches)},
		{name: "protected_branches false and custom_branch_policies true is selected", raw: json.RawMessage(`{"protected_branches": false, "custom_branch_policies": true}`), want: observation.Observed(setting.DeploymentBranchPolicySelected)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDeploymentBranchPolicyMode(tc.raw)
			if err != nil {
				t.Fatalf("decodeDeploymentBranchPolicyMode() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("decodeDeploymentBranchPolicyMode() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name     string
		body     string
		contains []string
	}{
		{name: "both true is unexpected response", body: `{"protected_branches": true, "custom_branch_policies": true}`, contains: []string{"unsupported value", "deployment_branch_policy"}},
		{name: "both false is unexpected response", body: `{"protected_branches": false, "custom_branch_policies": false}`, contains: []string{"unsupported value", "deployment_branch_policy"}},
		{name: "missing protected_branches is unexpected response", body: `{"custom_branch_policies": true}`, contains: []string{"missing fields", "protected_branches"}},
		{name: "null protected_branches is unexpected response", body: `{"protected_branches": null, "custom_branch_policies": true}`, contains: []string{"unsupported value: deployment_branch_policy.protected_branches"}},
		{name: "missing custom_branch_policies is unexpected response", body: `{"protected_branches": true}`, contains: []string{"missing fields", "custom_branch_policies"}},
		{name: "null custom_branch_policies is unexpected response", body: `{"protected_branches": true, "custom_branch_policies": null}`, contains: []string{"unsupported value: deployment_branch_policy.custom_branch_policies"}},
		{name: "empty object is unexpected response", body: `{}`, contains: []string{"protected_branches", "custom_branch_policies"}},
		{name: "number is unexpected response", body: `1`},
		{name: "string is unexpected response", body: `"all"`},
		{name: "array is unexpected response", body: `[]`},
		{name: "absent key is unexpected response", body: ``},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeDeploymentBranchPolicyMode(json.RawMessage(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeDeploymentBranchPolicyMode() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.contains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeDeploymentBranchPolicyMode() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeEnvironmentProtection(t *testing.T) {
	const waitTimerRule = `{"type": "wait_timer", "wait_timer": 30}`
	const reviewersRule = `{"type": "required_reviewers", "prevent_self_review": true, "reviewers": [{"type": "User", "reviewer": {"id": 1}}, {"type": "Team", "reviewer": {"id": 2}}]}`
	toRules := func(rules ...string) json.RawMessage {
		return json.RawMessage("[" + strings.Join(rules, ",") + "]")
	}

	user1 := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}
	user2 := setting.Reviewer{Type: setting.ReviewerUser, ID: 2}
	team2 := setting.Reviewer{Type: setting.ReviewerTeam, ID: 2}
	// unprotected は、保護ルールがないときの保護設定。担当者の集合は空集合、自己承認の禁止は偽、待機時間は 0 の観測値。
	unprotected := unprotectedEnvironment()
	// withRule は、自己承認の禁止 preventSelfReview と、担当者 reviewers と login logins を持つ required_reviewers の保護ルールだけを持つ保護設定。
	withRule := func(preventSelfReview bool, reviewers []setting.Reviewer, logins map[setting.Reviewer]string) observation.EnvironmentProtection {
		return observation.EnvironmentProtection{
			WaitTimer:         observation.Observed(0),
			ReviewerSet:       observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: reviewers, Logins: logins})),
			PreventSelfReview: observation.Observed(preventSelfReview),
		}
	}
	// withWaitTimer は、p の待機時間を minutes 分にした保護設定。
	withWaitTimer := func(p observation.EnvironmentProtection, minutes int) observation.EnvironmentProtection {
		p.WaitTimer = observation.Observed(minutes)
		return p
	}
	// withReviewerSet は、p の担当者の集合を o にした保護設定。
	withReviewerSet := func(p observation.EnvironmentProtection, o observation.SettingObservation[setting.ReviewerSet]) observation.EnvironmentProtection {
		p.ReviewerSet = o
		return p
	}
	notReturnedReviewers := observation.Unavailable[setting.ReviewerSet](observation.UnverifiableNotReturned)
	unknownReviewers := observation.Unavailable[setting.ReviewerSet](observation.UnverifiableUnknownValue)
	// requiredReviewers は、自己承認の禁止を真にした、担当者の要素 elements を持つ required_reviewers の保護ルール。
	requiredReviewers := func(elements string) string {
		return `{"type": "required_reviewers", "prevent_self_review": true, "reviewers": [` + elements + `]}`
	}
	// unknownRule は、type のほかのフィールドを持たない、reco が種類を知らない保護ルール。
	unknownRule := func(ruleType string) string { return fmt.Sprintf(`{"type": %q}`, ruleType) }
	uninterpreted := func(ruleTypes ...string) []observation.UninterpretedPart {
		parts := make([]observation.UninterpretedPart, len(ruleTypes))
		for i, ruleType := range ruleTypes {
			parts[i] = observation.UninterpretedPart{Kind: observation.UninterpretedProtectionRuleType, Name: ruleType}
		}
		return parts
	}
	successes := []struct {
		name            string
		rules           []string
		canAdminsBypass bool
		want            observation.EnvironmentProtection
		// wantUninterpreted は、解釈しなかった保護ルール。nil は一つもないこと。
		wantUninterpreted []observation.UninterpretedPart
	}{
		{name: "no rules is an empty reviewer set without prevent_self_review", rules: nil, want: unprotected},
		{
			name: "can_admins_bypass is carried over", rules: nil, canAdminsBypass: true,
			want: observation.EnvironmentProtection{WaitTimer: observation.Observed(0), ReviewerSet: unprotected.ReviewerSet, PreventSelfReview: observation.Observed(false), AdminBypass: true},
		},
		{name: "wait_timer rule is the wait timer", rules: []string{waitTimerRule}, want: withWaitTimer(unprotected, 30)},
		{name: "wait_timer 0 is a wait timer of 0", rules: []string{`{"type": "wait_timer", "wait_timer": 0}`}, want: unprotected},
		{name: "required_reviewers rule keeps the reviewers in order", rules: []string{reviewersRule}, want: withRule(true, []setting.Reviewer{user1, team2}, nil)},
		{
			name:  "empty reviewers is a rule without reviewers, not no rule",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": []}`},
			want:  withRule(false, []setting.Reviewer{}, nil),
		},
		{
			// GitHub はこの保護ルールに真を残し、担当者を戻すと真のまま戻すため、偽とみなさない
			name:  "a rule without reviewers keeps its prevent_self_review",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": true, "reviewers": []}`},
			want:  withRule(true, []setting.Reviewer{}, nil),
		},
		{name: "both rules are read", rules: []string{reviewersRule, waitTimerRule}, want: withWaitTimer(withRule(true, []setting.Reviewer{user1, team2}, nil), 30)},
		{
			name:  "user login is kept for display",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": [{"type": "User", "reviewer": {"id": 1, "login": "octo-cat_1"}}]}`},
			want:  withRule(false, []setting.Reviewer{user1}, map[setting.Reviewer]string{user1: "octo-cat_1"}),
		},
		{
			name:  "team login is not kept",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": [{"type": "Team", "reviewer": {"id": 2, "login": "core"}}]}`},
			want:  withRule(false, []setting.Reviewer{team2}, nil),
		},
		{
			name:  "missing and null logins are not failures and not kept",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": [{"type": "User", "reviewer": {"id": 1}}, {"type": "User", "reviewer": {"id": 2, "login": null}}]}`},
			want:  withRule(false, []setting.Reviewer{user1, user2}, nil),
		},
		{
			name:  "login with a line break is not kept",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": [{"type": "User", "reviewer": {"id": 1, "login": "octo\ncat"}}]}`},
			want:  withRule(false, []setting.Reviewer{user1}, nil),
		},
		{
			// 知らない種類の担当者を除いた残りを担当者の集合にせず、同じ保護設定のほかの項目は観測値にする
			name: "a reviewer of an unknown type makes only the reviewer set unavailable as an unknown value",
			rules: []string{
				`{"type": "required_reviewers", "prevent_self_review": true, "reviewers": [{"type": "User", "reviewer": {"id": 1}}, {"type": "Bot", "reviewer": {"id": 9}}]}`,
				waitTimerRule,
			},
			want: observation.EnvironmentProtection{WaitTimer: observation.Observed(30), ReviewerSet: unknownReviewers, PreventSelfReview: observation.Observed(true)},
		},
		{
			name:  "a single reviewer of an unknown type makes the reviewer set unavailable rather than a rule without reviewers",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": [{"type": "Bot", "reviewer": {"id": 9}}]}`},
			want:  withReviewerSet(withRule(false, nil, nil), unknownReviewers),
		},
		{
			// reviewer の形は種類ごとに違い得るため、知らない種類の担当者には type のほかの項目を求めない
			name:  "a reviewer of an unknown type without reviewer id makes the reviewer set unavailable",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": false, "reviewers": [{"type": "App", "reviewer": {"app_id": 9}}, {"type": "Bot"}]}`},
			want:  withReviewerSet(withRule(false, nil, nil), unknownReviewers),
		},
		{
			// 待機時間を 0 と読むと、保護ルールのない Environment と区別できなくなるため
			name:  "wait_timer rule without wait_timer makes only the wait timer not returned",
			rules: []string{reviewersRule, `{"type": "wait_timer"}`},
			want: observation.EnvironmentProtection{
				WaitTimer:         observation.Unavailable[int](observation.UnverifiableNotReturned),
				ReviewerSet:       observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1, team2}})),
				PreventSelfReview: observation.Observed(true),
			},
		},
		{
			name:  "required_reviewers rule without reviewers makes only the reviewer set not returned",
			rules: []string{`{"type": "required_reviewers", "prevent_self_review": true}`, waitTimerRule},
			want:  withWaitTimer(withReviewerSet(withRule(true, nil, nil), notReturnedReviewers), 30),
		},
		{
			// 自己承認の禁止を false と読むと、削除や担当者を外す変更が失う true を示さないため
			name:  "required_reviewers rule without prevent_self_review makes only prevent_self_review not returned",
			rules: []string{`{"type": "required_reviewers", "reviewers": [{"type": "User", "reviewer": {"id": 1}}]}`},
			want: observation.EnvironmentProtection{
				WaitTimer:         observation.Observed(0),
				ReviewerSet:       observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1}})),
				PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned),
			},
		},
		{
			name:  "required_reviewers rule without either makes both not returned",
			rules: []string{`{"type": "required_reviewers"}`},
			want:  observation.EnvironmentProtection{WaitTimer: observation.Observed(0), ReviewerSet: notReturnedReviewers, PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned)},
		},
		{
			// reviewer の形は種類で決まるため、type のない要素の reviewer は id がなくても確かめない
			name:  "a reviewer without type makes the reviewer set not returned without checking its reviewer",
			rules: []string{requiredReviewers(`{"type": "User", "reviewer": {"id": 1}}, {"reviewer": {}}`)},
			want:  withReviewerSet(withRule(true, nil, nil), notReturnedReviewers),
		},
		{
			name:  "a reviewer of a known type without reviewer makes the reviewer set not returned",
			rules: []string{requiredReviewers(`{"type": "User"}`)},
			want:  withReviewerSet(withRule(true, nil, nil), notReturnedReviewers),
		},
		{
			// 知らない値は確かな事実のため、返らなかったことより優先する。要素の並びで理由を変えない
			name:  "a reviewer without reviewer before a reviewer of an unknown type makes the reviewer set an unknown value",
			rules: []string{requiredReviewers(`{"type": "User"}, {"type": "Bot"}`)},
			want:  withReviewerSet(withRule(true, nil, nil), unknownReviewers),
		},
		{
			name:  "a reviewer of an unknown type before a reviewer without reviewer makes the reviewer set an unknown value",
			rules: []string{requiredReviewers(`{"type": "Bot"}, {"type": "User"}`)},
			want:  withReviewerSet(withRule(true, nil, nil), unknownReviewers),
		},
		{name: "branch_policy rule is skipped and is not uninterpreted", rules: []string{`{"type": "branch_policy"}`}, want: unprotected},
		{
			// 保護設定の値は知らない種類の保護ルールの有無で変えない。存在の宣言をした Environment の照合を変えないため
			name:              "rule of a type reco does not know is uninterpreted and leaves the protection unchanged",
			rules:             []string{reviewersRule, `{"type": "custom_rule", "id": 9}`, waitTimerRule},
			want:              withWaitTimer(withRule(true, []setting.Reviewer{user1, team2}, nil), 30),
			wantUninterpreted: uninterpreted("custom_rule"),
		},
		{name: "rule of an unknown type needs no field other than type", rules: []string{unknownRule("custom_rule")}, want: unprotected, wantUninterpreted: uninterpreted("custom_rule")},
		{
			name:              "two rules of the same unknown type are one uninterpreted part",
			rules:             []string{unknownRule("custom_rule"), unknownRule("custom_rule")},
			want:              unprotected,
			wantUninterpreted: uninterpreted("custom_rule"),
		},
		{
			name:              "rules of different unknown types are kept in the response order",
			rules:             []string{unknownRule("zeta"), unknownRule("alpha"), unknownRule("zeta")},
			want:              unprotected,
			wantUninterpreted: uninterpreted("zeta", "alpha"),
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, gotUninterpreted, err := decodeEnvironmentProtection(toRules(tc.rules...), tc.canAdminsBypass)
			if err != nil {
				t.Fatalf("decodeEnvironmentProtection() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeEnvironmentProtection() = %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(gotUninterpreted, tc.wantUninterpreted) {
				t.Errorf("decodeEnvironmentProtection() uninterpreted = %+v, want %+v", gotUninterpreted, tc.wantUninterpreted)
			}
		})
	}

	t.Run("absent rules make the settings read from them not returned and keep admin bypass", func(t *testing.T) {
		got, gotUninterpreted, err := decodeEnvironmentProtection(nil, true)
		if err != nil {
			t.Fatalf("decodeEnvironmentProtection() error = %v", err)
		}
		want := observation.EnvironmentProtection{
			WaitTimer:         observation.Unavailable[int](observation.UnverifiableNotReturned),
			ReviewerSet:       observation.Unavailable[setting.ReviewerSet](observation.UnverifiableNotReturned),
			PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned),
			AdminBypass:       true,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("decodeEnvironmentProtection() = %+v, want %+v", got, want)
		}
		if gotUninterpreted != nil {
			t.Errorf("decodeEnvironmentProtection() uninterpreted = %+v, want nil", gotUninterpreted)
		}
	})

	// failures の body は、保護ルールを1つ置く。reviewersRule を基準に、条件を1つだけ変える。
	// notContains は、値を持つ項目がエラーに挙がらないことを確かめる。
	failures := []struct {
		name        string
		body        string
		contains    []string
		notContains []string
	}{
		// null と型の違う値は省略ではないため、欠落と違い観測不能にしない
		{name: "wait_timer rule with null wait_timer is unexpected response", body: `{"type": "wait_timer", "wait_timer": null}`, contains: []string{"unsupported value: protection_rules.wait_timer"}},
		{name: "wait_timer rule with a string wait_timer is unexpected response", body: `{"type": "wait_timer", "wait_timer": "30"}`, contains: []string{"protection_rules.wait_timer"}},
		{name: "required_reviewers rule with null reviewers names only reviewers", body: `{"type": "required_reviewers", "prevent_self_review": true, "reviewers": null}`, contains: []string{"unsupported value: protection_rules.reviewers"}, notContains: []string{"prevent_self_review"}},
		{name: "required_reviewers rule with non-array reviewers is unexpected response", body: `{"type": "required_reviewers", "prevent_self_review": true, "reviewers": {}}`, contains: []string{"protection_rules.reviewers"}},
		{name: "required_reviewers rule with null prevent_self_review names only prevent_self_review", body: `{"type": "required_reviewers", "prevent_self_review": null, "reviewers": []}`, contains: []string{"unsupported value: protection_rules.prevent_self_review"}, notContains: []string{"protection_rules.reviewers"}},
		{name: "required_reviewers rule with a string prevent_self_review is unexpected response", body: `{"type": "required_reviewers", "prevent_self_review": "true", "reviewers": []}`, contains: []string{"protection_rules.prevent_self_review"}},
		// 全要素を取得契約と照らしてから観測不能にするため、観測不能にする要素のあとの契約外の要素も失敗にする
		{
			name:     "reviewer without reviewer id after a reviewer of an unknown type is unexpected response",
			body:     requiredReviewers(`{"type": "Bot", "reviewer": {"id": 1}}, {"type": "User", "reviewer": {}}`),
			contains: []string{"missing fields", "protection_rules.reviewers.reviewer.id"},
		},
		{
			name:     "reviewer without reviewer id after a reviewer without reviewer is unexpected response",
			body:     requiredReviewers(`{"type": "User"}, {"type": "User", "reviewer": {}}`),
			contains: []string{"missing fields", "protection_rules.reviewers.reviewer.id"},
		},
		{
			name:        "null reviewer element after a reviewer of an unknown type is an unsupported value",
			body:        requiredReviewers(`{"type": "Bot", "reviewer": {"id": 1}}, null`),
			contains:    []string{"unsupported value", "protection_rules.reviewers"},
			notContains: []string{"reviewers.type"},
		},
		{name: "reviewer with null type names only type", body: requiredReviewers(`{"type": null, "reviewer": {"id": 1}}`), contains: []string{"unsupported value: protection_rules.reviewers.type"}, notContains: []string{"reviewer.id"}},
		{name: "reviewer with a numeric type is unexpected response", body: requiredReviewers(`{"type": 1, "reviewer": {"id": 1}}`), contains: []string{"protection_rules.reviewers.type"}},
		{name: "reviewer with null reviewer names only reviewer", body: requiredReviewers(`{"type": "User", "reviewer": null}`), contains: []string{"unsupported value: protection_rules.reviewers.reviewer"}, notContains: []string{"reviewers.type"}},
		{name: "reviewer without reviewer id names only reviewer id", body: requiredReviewers(`{"type": "User", "reviewer": {"login": "a"}}`), contains: []string{"missing fields", "protection_rules.reviewers.reviewer.id"}, notContains: []string{"reviewers.type"}},
		{name: "reviewer with null reviewer id names only reviewer id", body: requiredReviewers(`{"type": "User", "reviewer": {"id": null}}`), contains: []string{"unsupported value: protection_rules.reviewers.reviewer.id"}, notContains: []string{"reviewers.type"}},
		{name: "null reviewer element is an unsupported value", body: requiredReviewers(`null`), contains: []string{"unsupported value", "protection_rules.reviewers"}, notContains: []string{"missing fields"}},
		{name: "rule without type is unexpected response", body: `{"wait_timer": 30}`, contains: []string{"missing fields", "protection_rules.type"}},
		{name: "rule with null type is unexpected response", body: `{"type": null, "wait_timer": 30}`, contains: []string{"unsupported value: protection_rules.type"}},
		{name: "null rule is unexpected response", body: `null`, contains: []string{"unsupported value: protection_rules.type"}},
		{name: "non-object rule is unexpected response", body: `1`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := decodeEnvironmentProtection(toRules(waitTimerRule, tc.body), false)
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeEnvironmentProtection() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.contains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeEnvironmentProtection() error = %q, want it to contain %q", err, s)
				}
			}
			for _, s := range tc.notContains {
				if strings.Contains(err.Error(), s) {
					t.Errorf("decodeEnvironmentProtection() error = %q, must not contain %q", err, s)
				}
			}
		})
	}

	duplicates := []struct {
		name     string
		rule     string
		contains []string
	}{
		{name: "two wait_timer rules are unexpected response", rule: waitTimerRule, contains: []string{"duplicate", "wait_timer"}},
		{name: "two wait_timer rules without wait_timer are unexpected response", rule: `{"type": "wait_timer"}`, contains: []string{"duplicate", "wait_timer"}},
		{name: "two required_reviewers rules without reviewers are unexpected response", rule: `{"type": "required_reviewers"}`, contains: []string{"duplicate", "required_reviewers"}},
		{name: "two required_reviewers rules are unexpected response", rule: reviewersRule, contains: []string{"duplicate", "required_reviewers"}},
	}
	for _, tc := range duplicates {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := decodeEnvironmentProtection(toRules(tc.rule, tc.rule), false)
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeEnvironmentProtection() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.contains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeEnvironmentProtection() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeDeploymentPattern(t *testing.T) {
	successes := []struct {
		name string
		body string
		want observation.SettingObservation[deploymentPatternWithID]
	}{
		{
			name: "branch pattern is read with its id",
			body: `{"id": 11, "node_id": "x", "name": "release/*", "type": "branch"}`,
			want: observation.Observed(deploymentPatternWithID{pattern: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "release/*"}, id: 11}),
		},
		{
			name: "tag pattern is read with its id",
			body: `{"id": 12, "name": "v*", "type": "tag"}`,
			want: observation.Observed(deploymentPatternWithID{pattern: setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "v*"}, id: 12}),
		},
		{
			name: "empty name is kept as it is",
			body: `{"id": 13, "name": "", "type": "branch"}`,
			want: observation.Observed(deploymentPatternWithID{pattern: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch}, id: 13}),
		},
		// GitHub が列挙に値を足しても失敗にせず、知らない値にする
		{name: "unknown type is an unknown value", body: `{"id": 14, "name": "a", "type": "commit"}`, want: observation.Unavailable[deploymentPatternWithID](observation.UnverifiableUnknownValue)},
		// id は取り除く要求の宛先に要るため、値に含めなくても欠ければ読めない
		{name: "missing id is not returned", body: `{"name": "a", "type": "branch"}`, want: observation.Unavailable[deploymentPatternWithID](observation.UnverifiableNotReturned)},
		// 欠けた name を空文字列のパターンにしない
		{name: "missing name is not returned", body: `{"id": 1, "type": "branch"}`, want: observation.Unavailable[deploymentPatternWithID](observation.UnverifiableNotReturned)},
		{name: "missing type is not returned", body: `{"id": 1, "name": "a"}`, want: observation.Unavailable[deploymentPatternWithID](observation.UnverifiableNotReturned)},
		// 知らない値は確かな事実のため、返らなかったことより優先する
		{name: "unknown type without id is an unknown value", body: `{"name": "a", "type": "commit"}`, want: observation.Unavailable[deploymentPatternWithID](observation.UnverifiableUnknownValue)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDeploymentPattern(json.RawMessage(tc.body))
			if err != nil {
				t.Fatalf("decodeDeploymentPattern() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeDeploymentPattern() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// null と型の違う値は省略ではないため、欠落と違い観測不能にしない
	failures := []struct {
		name     string
		body     string
		contains []string
	}{
		{name: "null id is unexpected response", body: `{"id": null, "name": "a", "type": "branch"}`, contains: []string{"unsupported value: id"}},
		{name: "string id is unexpected response", body: `{"id": "1", "name": "a", "type": "branch"}`, contains: []string{"id"}},
		{name: "null name is unexpected response", body: `{"id": 1, "name": null, "type": "branch"}`, contains: []string{"unsupported value: name"}},
		{name: "numeric name is unexpected response", body: `{"id": 1, "name": 1, "type": "branch"}`, contains: []string{"name"}},
		{name: "null type is unexpected response", body: `{"id": 1, "name": "a", "type": null}`, contains: []string{"unsupported value: type"}},
		{name: "null type without id is unexpected response", body: `{"name": "a", "type": null}`, contains: []string{"unsupported value: type"}},
		{name: "null id with an unknown type is unexpected response", body: `{"id": null, "name": "a", "type": "commit"}`, contains: []string{"unsupported value: id"}},
		{name: "null element is unexpected response", body: `null`, contains: []string{"unsupported value"}},
		{name: "non-JSON element is unexpected response", body: `<html>`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeDeploymentPattern(json.RawMessage(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeDeploymentPattern() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.contains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeDeploymentPattern() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeDeploymentPatterns(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	versionTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "v*"}
	toItems := func(items ...string) []json.RawMessage {
		raws := make([]json.RawMessage, len(items))
		for i, item := range items {
			raws[i] = json.RawMessage(item)
		}
		return raws
	}
	successes := []struct {
		name  string
		items []json.RawMessage
		want  observation.SettingObservation[observation.DeploymentPatterns]
	}{
		{
			name:  "patterns are kept in the list order with their ids",
			items: toItems(`{"id": 2, "name": "v*", "type": "tag"}`, `{"id": 1, "name": "main", "type": "branch"}`),
			want: observation.Observed(observation.DeploymentPatterns{
				Existing: []setting.DeploymentPattern{versionTag, mainBranch},
				IDs:      map[setting.DeploymentPattern]observation.DeploymentPatternID{versionTag: 2, mainBranch: 1},
			}),
		},
		{
			name:  "empty list is an empty set of patterns",
			items: toItems(),
			want:  observation.Observed(observation.DeploymentPatterns{Existing: []setting.DeploymentPattern{}, IDs: map[setting.DeploymentPattern]observation.DeploymentPatternID{}}),
		},
		{
			// 知らない種類の個別パターンを除いた残りを観測値にすると、照合と変更前提がその個別パターンを見落とすため
			name:  "a pattern of an unknown type makes the patterns unavailable as an unknown value",
			items: toItems(`{"id": 1, "name": "main", "type": "branch"}`, `{"id": 3, "name": "abc", "type": "commit"}`),
			want:  observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableUnknownValue),
		},
		{
			// 欠けた要素を除いた残りを観測値にすると、照合と変更前提がその個別パターンを見落とすため
			name:  "a pattern without a field makes the patterns not returned",
			items: toItems(`{"id": 1, "name": "main", "type": "branch"}`, `{"id": 3, "type": "tag"}`),
			want:  observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableNotReturned),
		},
		{
			// 知らない値は確かな事実のため、返らなかったことより優先する。要素の並びで理由を変えない
			name:  "a pattern without a field before a pattern of an unknown type makes the patterns an unknown value",
			items: toItems(`{"id": 3, "type": "tag"}`, `{"id": 4, "name": "abc", "type": "commit"}`),
			want:  observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableUnknownValue),
		},
		{
			name:  "a pattern of an unknown type before a pattern without a field makes the patterns an unknown value",
			items: toItems(`{"id": 4, "name": "abc", "type": "commit"}`, `{"id": 3, "type": "tag"}`),
			want:  observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableUnknownValue),
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDeploymentPatterns(tc.items)
			if err != nil {
				t.Fatalf("decodeDeploymentPatterns() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeDeploymentPatterns() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name     string
		items    []json.RawMessage
		contains string
	}{
		{
			// 全要素を取得契約と照らしてから観測不能にする
			name:     "a pattern with null id after a pattern of an unknown type is unexpected response",
			items:    toItems(`{"id": 3, "name": "abc", "type": "commit"}`, `{"id": null, "name": "main", "type": "branch"}`),
			contains: "unsupported value: id",
		},
		{
			name:     "a pattern with null name after a pattern without a field is unexpected response",
			items:    toItems(`{"id": 3, "type": "tag"}`, `{"id": 1, "name": null, "type": "branch"}`),
			contains: "unsupported value: name",
		},
		{
			name:     "two patterns of the same type and name are unexpected response",
			items:    toItems(`{"id": 1, "name": "main", "type": "branch"}`, `{"id": 2, "name": "main", "type": "branch"}`),
			contains: "duplicate deployment pattern",
		},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeDeploymentPatterns(tc.items)
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeDeploymentPatterns() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.contains) {
				t.Errorf("decodeDeploymentPatterns() error = %q, want it to contain %q", err, tc.contains)
			}
		})
	}
}

//trace:checks FR-004
func TestIsLogin(t *testing.T) {
	cases := []struct {
		login string
		want  bool
	}{
		{login: "octocat", want: true},
		{login: "Octo-Cat_9", want: true},
		{login: "", want: false},
		{login: "octo\ncat", want: false},
		{login: "octo\rcat", want: false},
		{login: "octocät", want: false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%q", tc.login), func(t *testing.T) {
			if got := isLogin(tc.login); got != tc.want {
				t.Errorf("isLogin(%q) = %v, want %v", tc.login, got, tc.want)
			}
		})
	}
}
