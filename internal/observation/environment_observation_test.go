package observation

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004
func TestEnvironmentObservation(t *testing.T) {
	declared := mustEnvironmentName(t, "production")
	existing := Environments{Existing: []Environment{Environment{
		ID:                         7,
		Name:                       "production",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
		Protection:                 unprotectedEnvironment(),
	}.WithDeploymentPatterns(Observed(DeploymentPatterns{})).WithVariables(Variables{Existing: []Variable{{Name: "REGION", Value: "eu"}}})}}.Lookup(declared)
	absent := Environments{}.Lookup(declared)
	unavailable := Environments{Existing: []Environment{{Name: "café"}}}.Lookup(declared)

	t.Run("existence is present, absent, or unavailable with the same reason", func(t *testing.T) {
		cases := []struct {
			observation EnvironmentObservation
			want        SettingObservation[setting.Value]
		}{
			{observation: existing, want: Observed(setting.Present())},
			{observation: absent, want: Observed(setting.Absent())},
			{observation: unavailable, want: Unavailable[setting.Value](UnverifiableExistenceUnknown)},
		}
		for _, tc := range cases {
			if got := tc.observation.SettingObservation(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("SettingObservation() = %+v, want %+v", got, tc.want)
			}
		}
	})

	t.Run("SettingObservation panics on the zero value", func(t *testing.T) {
		assertPanics(t, func() { EnvironmentObservation{}.SettingObservation() })
	})

	t.Run("Setting panics on the zero value", func(t *testing.T) {
		assertPanics(t, func() { EnvironmentObservation{}.Setting(setting.EnvironmentWaitTimer) })
	})

	t.Run("existing environment observes its deployment branch policy", func(t *testing.T) {
		v, ok := existing.Setting(setting.EnvironmentDeploymentBranchPolicy).Value()
		if !ok {
			t.Fatal("Setting(setting.EnvironmentDeploymentBranchPolicy).Value() ok = false, want true")
		}
		want := setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy(nil))
		if !v.Equal(want) {
			t.Errorf("value = %v, want %v", v, want)
		}
	})

	t.Run("existing environment with unavailable deployment patterns makes its deployment branch policy unavailable with the same reason", func(t *testing.T) {
		observation := Environments{Existing: []Environment{Environment{
			ID: 7, Name: "production", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), Protection: unprotectedEnvironment(),
		}.WithDeploymentPatterns(Unavailable[DeploymentPatterns](UnverifiableUnknownValue))}}.Lookup(declared)
		if got, want := observation.Setting(setting.EnvironmentDeploymentBranchPolicy), Unavailable[setting.Value](UnverifiableUnknownValue); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentDeploymentBranchPolicy) = %+v, want %+v", got, want)
		}
	})

	t.Run("absent environment makes its setting unavailable as absent", func(t *testing.T) {
		o := absent.Setting(setting.EnvironmentDeploymentBranchPolicy)
		if _, ok := o.Value(); ok {
			t.Fatal("Value() ok = true, want false")
		}
		if got := o.UnavailableReason(); got != ParentExistence(setting.EnvironmentResource) {
			t.Errorf("UnavailableReason() = %v, want %v", got, ParentExistence(setting.EnvironmentResource))
		}
	})

	t.Run("unavailable environment makes its setting unavailable with the same reason", func(t *testing.T) {
		o := unavailable.Setting(setting.EnvironmentDeploymentBranchPolicy)
		if _, ok := o.Value(); ok {
			t.Fatal("Value() ok = true, want false")
		}
		if got := o.UnavailableReason(); got != UnverifiableExistenceUnknown {
			t.Errorf("UnavailableReason() = %v, want %v", got, UnverifiableExistenceUnknown)
		}
	})

	t.Run("existing environment observes its deployment branch policy mode even with unavailable deployment patterns", func(t *testing.T) {
		observation := Environments{Existing: []Environment{Environment{
			ID: 7, Name: "production", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), Protection: unprotectedEnvironment(),
		}.WithDeploymentPatterns(Unavailable[DeploymentPatterns](UnverifiableUnknownValue))}}.Lookup(declared)
		if got, want := observation.DeploymentBranchPolicyMode(), Observed(setting.DeploymentBranchPolicySelected); !reflect.DeepEqual(got, want) {
			t.Errorf("DeploymentBranchPolicyMode() = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment whose deployment branch policy mode was not returned keeps the reason", func(t *testing.T) {
		observation := Environments{Existing: []Environment{{
			ID: 7, Name: "production", DeploymentBranchPolicyMode: Unavailable[setting.DeploymentBranchPolicyMode](UnverifiableNotReturned), Protection: unprotectedEnvironment(),
		}}}.Lookup(declared)
		if got, want := observation.DeploymentBranchPolicyMode(), Unavailable[setting.DeploymentBranchPolicyMode](UnverifiableNotReturned); !reflect.DeepEqual(got, want) {
			t.Errorf("DeploymentBranchPolicyMode() = %+v, want %+v", got, want)
		}
	})

	t.Run("absent environment makes its deployment branch policy mode unavailable as absent", func(t *testing.T) {
		if got, want := absent.DeploymentBranchPolicyMode(), Unavailable[setting.DeploymentBranchPolicyMode](ParentExistence(setting.EnvironmentResource)); !reflect.DeepEqual(got, want) {
			t.Errorf("DeploymentBranchPolicyMode() = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment observes its reviewer set with the same observation", func(t *testing.T) {
		reviewers := setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}, {Type: setting.ReviewerTeam, ID: 2}})
		withReviewerSet := func(reviewerSet SettingObservation[setting.ReviewerSet]) EnvironmentObservation {
			return Environments{Existing: []Environment{{
				ID: 7, Name: "production", Protection: EnvironmentProtection{ReviewerSet: reviewerSet, WaitTimer: Observed(30), PreventSelfReview: Observed(true)},
			}}}.Lookup(declared)
		}
		cases := []struct {
			name        string
			observation EnvironmentObservation
			want        SettingObservation[setting.Value]
		}{
			{name: "observed reviewers are the value", observation: withReviewerSet(Observed(reviewers)), want: Observed(setting.ReviewerSetValue(reviewers))},
			{
				name:        "unavailable reviewers are unavailable with the same reason",
				observation: withReviewerSet(Unavailable[setting.ReviewerSet](UnverifiableUnknownValue)),
				want:        Unavailable[setting.Value](UnverifiableUnknownValue),
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if got := tc.observation.Setting(setting.EnvironmentReviewerSet); !reflect.DeepEqual(got, tc.want) {
					t.Errorf("Setting(setting.EnvironmentReviewerSet) = %+v, want %+v", got, tc.want)
				}
				// 担当者の集合だけが観測不能になり、同じ保護設定のほかの項目は観測値を持つ
				if got, want := tc.observation.Setting(setting.EnvironmentPreventSelfReview), Observed(setting.BoolValue(true)); !reflect.DeepEqual(got, want) {
					t.Errorf("Setting(setting.EnvironmentPreventSelfReview) = %+v, want %+v", got, want)
				}
				if got, want := tc.observation.Setting(setting.EnvironmentWaitTimer), Observed(setting.WaitTimerValue(30)); !reflect.DeepEqual(got, want) {
					t.Errorf("Setting(setting.EnvironmentWaitTimer) = %+v, want %+v", got, want)
				}
			})
		}
	})

	t.Run("absent environment makes its reviewer set unavailable as absent", func(t *testing.T) {
		got, want := absent.Setting(setting.EnvironmentReviewerSet), Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentReviewerSet) = %+v, want %+v", got, want)
		}
	})

	t.Run("unavailable environment makes its reviewer set unavailable with the same reason", func(t *testing.T) {
		got, want := unavailable.Setting(setting.EnvironmentReviewerSet), Unavailable[setting.Value](UnverifiableExistenceUnknown)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentReviewerSet) = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment observes its prevent_self_review", func(t *testing.T) {
		withProtection := func(protection EnvironmentProtection) EnvironmentObservation {
			return Environments{Existing: []Environment{{ID: 7, Name: "production", Protection: protection}}}.Lookup(declared)
		}
		cases := []struct {
			name        string
			observation EnvironmentObservation
			want        bool
		}{
			{name: "false is false", observation: withProtection(unprotectedEnvironment()), want: false},
			{name: "true is true", observation: withProtection(EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{})), PreventSelfReview: Observed(true), WaitTimer: Observed(0)}), want: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if got, want := tc.observation.Setting(setting.EnvironmentPreventSelfReview), Observed(setting.BoolValue(tc.want)); !reflect.DeepEqual(got, want) {
					t.Errorf("Setting(setting.EnvironmentPreventSelfReview) = %+v, want %+v", got, want)
				}
			})
		}
	})

	t.Run("absent environment makes its prevent_self_review unavailable as absent", func(t *testing.T) {
		got, want := absent.Setting(setting.EnvironmentPreventSelfReview), Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentPreventSelfReview) = %+v, want %+v", got, want)
		}
	})

	t.Run("unavailable environment makes its prevent_self_review unavailable with the same reason", func(t *testing.T) {
		got, want := unavailable.Setting(setting.EnvironmentPreventSelfReview), Unavailable[setting.Value](UnverifiableExistenceUnknown)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentPreventSelfReview) = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment observes its wait_timer in minutes", func(t *testing.T) {
		observation := Environments{Existing: []Environment{{ID: 7, Name: "production", Protection: EnvironmentProtection{WaitTimer: Observed(30), ReviewerSet: Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: Observed(false)}}}}.Lookup(declared)
		if got, want := observation.Setting(setting.EnvironmentWaitTimer), Observed(setting.WaitTimerValue(30)); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentWaitTimer) = %+v, want %+v", got, want)
		}
	})

	t.Run("absent environment makes its wait_timer unavailable as absent", func(t *testing.T) {
		got, want := absent.Setting(setting.EnvironmentWaitTimer), Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentWaitTimer) = %+v, want %+v", got, want)
		}
	})

	t.Run("unavailable environment makes its wait_timer unavailable with the same reason", func(t *testing.T) {
		got, want := unavailable.Setting(setting.EnvironmentWaitTimer), Unavailable[setting.Value](UnverifiableExistenceUnknown)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentWaitTimer) = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment observes its can_admins_bypass, not another protection item", func(t *testing.T) {
		observation := Environments{Existing: []Environment{{ID: 7, Name: "production", Protection: EnvironmentProtection{WaitTimer: Observed(0), ReviewerSet: Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: Observed(false), AdminBypass: true}}}}.Lookup(declared)
		if got, want := observation.Setting(setting.EnvironmentAdminBypass), Observed(setting.BoolValue(true)); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentAdminBypass) = %+v, want %+v", got, want)
		}
	})

	t.Run("absent environment makes its can_admins_bypass unavailable as absent", func(t *testing.T) {
		got, want := absent.Setting(setting.EnvironmentAdminBypass), Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(setting.EnvironmentAdminBypass) = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment observes a listed variable's value and an unlisted one as absent", func(t *testing.T) {
		if got, want := existing.Variable(mustVariableName(t, "REGION")), Observed(setting.VariableValue("eu")); !reflect.DeepEqual(got, want) {
			t.Errorf("Variable(REGION) = %+v, want %+v", got, want)
		}
		if got, want := existing.Variable(mustVariableName(t, "STAGE")), Observed(setting.Absent()); !reflect.DeepEqual(got, want) {
			t.Errorf("Variable(STAGE) = %+v, want %+v", got, want)
		}
	})

	t.Run("absent environment makes its variable unavailable as absent", func(t *testing.T) {
		got, want := absent.Variable(mustVariableName(t, "REGION")), Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Variable(REGION) = %+v, want %+v", got, want)
		}
	})

	t.Run("unavailable environment makes its variable unavailable with the same reason", func(t *testing.T) {
		got, want := unavailable.Variable(mustVariableName(t, "REGION")), Unavailable[setting.Value](UnverifiableExistenceUnknown)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Variable(REGION) = %+v, want %+v", got, want)
		}
	})

	t.Run("existing environment whose variables were not read panics naming the environment", func(t *testing.T) {
		unread := Environments{Existing: []Environment{{ID: 7, Name: "production", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll)}}}.Lookup(declared)
		defer func() {
			// 範囲の導き方の漏れを、nil 参照ではなくどの Environment で起きたかが分かる形で止めることを確かめる
			if msg, ok := recover().(string); !ok || !strings.Contains(msg, `"production"`) {
				t.Errorf("recovered %v, want a message naming the environment", msg)
			}
		}()
		unread.Variable(mustVariableName(t, "REGION"))
	})

	t.Run("UnavailableReason panics when the environment exists", func(t *testing.T) {
		assertPanics(t, func() { existing.UnavailableReason() })
	})

	t.Run("UnavailableReason panics when the environment is absent", func(t *testing.T) {
		assertPanics(t, func() { absent.UnavailableReason() })
	})

	t.Run("UnavailableReason panics on the zero value", func(t *testing.T) {
		assertPanics(t, func() { EnvironmentObservation{}.UnavailableReason() })
	})
}
