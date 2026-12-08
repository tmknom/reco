package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestResult_SettingOfUnreadArea は、観測の範囲の外の領域の設定を、既定値で補わずに止まることを確かめる。
//
//trace:checks FR-004
func TestResult_SettingOfUnreadArea(t *testing.T) {
	t.Run("a setting of an area outside the scope stops", func(t *testing.T) {
		observed := resultOf(ScopeOf(nil), func(*ResultBuilder) {})
		assertPanics(t, func() { observed.Setting(setting.RepositorySettingUnit(setting.DependabotAlerts)) })
	})
	t.Run("a general setting of the zero value stops", func(t *testing.T) {
		assertPanics(t, func() { Result{}.Setting(setting.RepositorySettingUnit(setting.HasWiki)) })
	})
}

// TestResult_Lists は、読んでいない一覧を、一つもないことと取り違えずに止まり、読んで空だった一覧は空で返すことを確かめる。
//
//trace:checks FR-004
func TestResult_Lists(t *testing.T) {
	unread := resultOf(ScopeOf(nil), func(*ResultBuilder) {})
	read := resultOf(ScopeOf(nil).WithAreas(setting.AreaRepositoryVariables, setting.AreaEnvironments, setting.AreaRulesets), func(b *ResultBuilder) {
		b.SetRepositoryVariables(Variables{})
		b.SetEnvironments(Environments{})
		b.SetRulesets(Rulesets{Existing: Observed[[]Ruleset](nil)})
	})
	cases := []struct {
		name string
		list func(Result) int
	}{
		{name: "repository variables", list: func(r Result) int { return len(r.RepositoryVariables().Existing) }},
		{name: "environments", list: func(r Result) int { return len(r.Environments().Existing) }},
		{name: "rulesets", list: func(r Result) int {
			existing, _ := r.Rulesets().Existing.Value()
			return len(existing)
		}},
	}
	for _, tc := range cases {
		t.Run("unread "+tc.name+" stop", func(t *testing.T) {
			assertPanics(t, func() { tc.list(unread) })
		})
		t.Run("read empty "+tc.name+" are empty", func(t *testing.T) {
			if got := tc.list(read); got != 0 {
				t.Errorf("len = %d, want 0", got)
			}
		})
	}
}

// TestResult_MaximumAllowed は、設定できる値の範囲を受け取らなかった管理の単位 (範囲の外の領域の設定) の上限を、0 で補わずに止まることを確かめる。
//
//trace:checks FR-004
func TestResult_MaximumAllowed(t *testing.T) {
	observed := resultOf(ScopeOf(nil), func(*ResultBuilder) {})
	assertPanics(t, func() { observed.MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)) })
}

// TestResult_RepositoryID は、組み立てに渡した Repository ID を返し、何も読んでいないゼロ値では止まることを確かめる。
//
//trace:checks FR-004
func TestResult_RepositoryID(t *testing.T) {
	t.Run("the given repository ID is returned", func(t *testing.T) {
		b := NewResultBuilder(repository.ID(42), ScopeOf(nil))
		setSettingsOf(b, setting.AreaGeneral)
		if got := b.Build().RepositoryID(); got != 42 {
			t.Errorf("RepositoryID() = %d, want 42", got)
		}
	})
	t.Run("the zero value stops", func(t *testing.T) {
		assertPanics(t, func() { Result{}.RepositoryID() })
	})
}

// TestResult_Covers は、観測結果が、組み立てた範囲に General を加えた範囲を覆うことを確かめる。General は範囲によらず読むため。
//
//trace:checks FR-004
func TestResult_Covers(t *testing.T) {
	dependabot := ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.DependabotAlerts)})
	observed := resultOf(dependabot, func(*ResultBuilder) {})
	if !observed.Covers(dependabot.WithAreas(setting.AreaGeneral)) {
		t.Error("Covers() = false, want true for the scope with general")
	}
	if observed.Covers(dependabot.WithAreas(setting.AreaRulesets)) {
		t.Error("Covers() = true, want false for a scope with an unread area")
	}
}

// 別の Environment の方式を返す誤りと、宣言の名前を綴りのまま比べる誤りを検出するため、
// 方式の異なる二つを並べ、ASCII の大小が違う宣言の名前で引く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentDeploymentBranchPolicy(t *testing.T) {
	patterns := []setting.DeploymentPattern{{Type: setting.DeploymentPatternBranch, Name: "main"}, {Type: setting.DeploymentPatternTag, Name: "v*"}}
	selected := setting.SelectedDeploymentBranchPolicy(patterns)
	observed := environmentsResult(
		Environment{ID: 1, Name: "staging", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
		Environment{ID: 2, Name: "Production", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), Protection: unprotectedEnvironment()}.
			WithDeploymentPatterns(Observed(DeploymentPatterns{Existing: patterns})),
	)
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case returns that environment's policy with its patterns",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "production")),
			want: Observed(setting.DeploymentBranchPolicyValue(selected)),
		},
		{
			name: "absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

// 別の Environment の担当者を返す誤りと、宣言の名前を綴りのまま比べる誤りを検出するため、
// 担当者の異なる二つを並べ、ASCII の大小が違う宣言の名前で引く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentReviewerSet(t *testing.T) {
	reviewers := []setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}}
	observed := environmentsResult(
		Environment{ID: 1, Name: "staging", Protection: EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))}},
		Environment{ID: 2, Name: "Production", Protection: EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOf(reviewers))}},
	)
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case returns that environment's reviewers",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "production")),
			want: Observed(setting.ReviewerSetValue(setting.ReviewerSetOf(reviewers))),
		},
		{
			name: "absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

// 一つの Key をほかの設定へ届ける取り違えを検出するため、自己承認の禁止、待機時間、管理者による迂回の値が互いに異なる二つの Environment を並べ、
// ASCII の大小が違う宣言の名前で引く。
//
//trace:checks FR-004
func TestResult_SettingOfPreventSelfReviewWaitTimerAndAdminBypass(t *testing.T) {
	observed := environmentsResult(
		Environment{ID: 1, Name: "staging", Protection: EnvironmentProtection{WaitTimer: Observed(5), ReviewerSet: Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: Observed(false), AdminBypass: true}},
		Environment{ID: 2, Name: "Production", Protection: EnvironmentProtection{
			WaitTimer: Observed(30), ReviewerSet: Observed(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), PreventSelfReview: Observed(true), AdminBypass: false,
		}},
	)
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "prevent_self_review of a declared name differing in ASCII case returns that environment's value",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "production")),
			want: Observed(setting.BoolValue(true)),
		},
		{
			name: "prevent_self_review of an absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
		{
			name: "wait_timer of a declared name differing in ASCII case returns that environment's minutes",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "production")),
			want: Observed(setting.WaitTimerValue(30)),
		},
		{
			name: "wait_timer of an absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
		{
			name: "can_admins_bypass of a declared name differing in ASCII case returns that environment's value",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, mustEnvironmentName(t, "production")),
			want: Observed(setting.BoolValue(false)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfRepositoryVariable(t *testing.T) {
	observed := resultOf(ScopeOf(nil).WithAreas(setting.AreaRepositoryVariables), func(b *ResultBuilder) {
		b.SetRepositoryVariables(Variables{Existing: []Variable{{Name: "GO_VERSION", Value: "1.27"}}})
	})
	unit := setting.RepositoryVariableUnit(mustVariableName(t, "GO_VERSION"))
	if got, want := observed.Setting(unit), Observed(setting.VariableValue("1.27")); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%v) = %+v, want %+v", unit.String(), got, want)
	}
}

// 同じ名前の Repository Variable を引く誤りと、Environment の名前を使わずに最初の Environment を引く誤りを検出するため、
// 同じ名前で値の異なる変数を、Repository と二つの Environment に置く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentVariable(t *testing.T) {
	observed := resultOf(ScopeOf(nil).WithAreas(setting.AreaRepositoryVariables, setting.AreaEnvironmentVariables), func(b *ResultBuilder) {
		b.SetRepositoryVariables(Variables{Existing: []Variable{{Name: "REGION", Value: "repository"}}})
		b.SetEnvironments(Environments{Existing: []Environment{
			Environment{ID: 1, Name: "staging"}.WithVariables(Variables{Existing: []Variable{{Name: "REGION", Value: "staging"}}}),
			Environment{ID: 2, Name: "production"}.WithVariables(Variables{Existing: []Variable{{Name: "REGION", Value: "production"}}}),
		}})
	})
	unit := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "production"), mustVariableName(t, "REGION"))
	if got, want := observed.Setting(unit), Observed(setting.VariableValue("production")); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%v) = %+v, want %+v", unit.String(), got, want)
	}
}

// Environment の名前を使わずに最初の Environment を引く誤りを検出するため、別の名前の Environment を先に置く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentResource(t *testing.T) {
	observed := environmentsResult(Environment{ID: 1, Name: "staging"}, Environment{ID: 2, Name: "Production"})
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case observes the environment as present",
			unit: setting.EnvironmentUnit(mustEnvironmentName(t, "production")),
			want: Observed(setting.Present()),
		},
		{
			name: "unlisted name observes the environment as absent",
			unit: setting.EnvironmentUnit(mustEnvironmentName(t, "qa")),
			want: Observed(setting.Absent()),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

// Ruleset の名前を使わずに最初の Ruleset を引く誤りを検出するため、別の名前の Ruleset を先に置く。
//
//trace:checks FR-004
func TestResult_SettingOfRulesetResource(t *testing.T) {
	observed := resultOf(ScopeOf(nil).WithAreas(setting.AreaRulesets), func(b *ResultBuilder) {
		b.SetRulesets(Rulesets{Existing: Observed([]Ruleset{
			InterpretedRuleset(1, "release", setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementDisabled}),
			InterpretedRuleset(2, "Protect", interpretedRulesetValue()),
		})})
	})
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case observes the value of the ruleset",
			unit: setting.RulesetUnit(mustRulesetName(t, "protect")),
			want: Observed(setting.RulesetValue(interpretedRulesetValue())),
		},
		{
			name: "unlisted name observes the ruleset as absent",
			unit: setting.RulesetUnit(mustRulesetName(t, "tags")),
			want: Observed(setting.Absent()),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

func TestResult_SettingOfUnknownSettingPanics(t *testing.T) {
	observed := resultOf(EntireScope(), func(b *ResultBuilder) {
		b.SetMaximumAllowed(setting.RetentionDays, 400)
		b.SetRepositoryVariables(Variables{})
		b.SetEnvironments(Environments{})
		b.SetRulesets(Rulesets{Existing: Observed[[]Ruleset](nil)})
	})
	assertPanics(t, func() { observed.Setting(setting.RepositorySettingUnit("general.unknown")) })
}

func TestResult_NamedBranchExists(t *testing.T) {
	for _, exists := range []bool{false, true} {
		observed := resultOf(ScopeOf(nil).WithBranch("develop"), func(b *ResultBuilder) { b.SetNamedBranch("develop", exists) })
		if got := observed.NamedBranchExists("develop"); got != exists {
			t.Errorf("NamedBranchExists(%q) = %v, want %v", "develop", got, exists)
		}
	}
}

func TestResult_NamedBranchExistsOfUnreadBranchPanics(t *testing.T) {
	cases := []struct {
		name     string
		observed Result
	}{
		{name: "no branch read", observed: resultOf(ScopeOf(nil), func(*ResultBuilder) {})},
		{name: "another branch read", observed: resultOf(ScopeOf(nil).WithBranch("Develop"), func(b *ResultBuilder) { b.SetNamedBranch("Develop", true) })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertPanics(t, func() { tc.observed.NamedBranchExists("develop") })
		})
	}
}

// environmentsResult は、Environments の領域を読み、Environment の一覧が existing だった観測結果を返す。
func environmentsResult(existing ...Environment) Result {
	return resultOf(ScopeOf(nil).WithAreas(setting.AreaEnvironments), func(b *ResultBuilder) {
		b.SetEnvironments(Environments{Existing: existing})
	})
}
