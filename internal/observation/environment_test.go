package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestEnvironments_Lookup は、Environment の一覧から引いた観測結果を、状態ごとに公開の読み方で読めることを確かめる。
// 名前の突き合わせの規則は TestLookupResource が確かめる。
//
//trace:checks FR-004
func TestEnvironments_Lookup(t *testing.T) {
	declared := mustEnvironmentName(t, "Production")

	tests := []struct {
		name       string
		existing   []Environment
		wantID     EnvironmentID
		wantName   string
		wantAbsent bool
		wantReason UnavailableReason
	}{
		{
			name:     "same name with different case exists with observed spelling and ID",
			existing: []Environment{{ID: 1, Name: "other"}, {ID: 2, Name: "PRODUCTION"}},
			wantID:   2,
			wantName: "PRODUCTION",
		},
		{
			name:       "only comparable different names is absent",
			existing:   []Environment{{ID: 1, Name: "staging"}, {ID: 2, Name: "prod"}},
			wantAbsent: true,
		},
		{
			name:       "only undetermined name is unavailable",
			existing:   []Environment{{ID: 1, Name: "café"}},
			wantReason: UnverifiableExistenceUnknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Environments{Existing: tt.existing}.Lookup(declared)
			switch {
			case tt.wantAbsent:
				if !got.Absent() {
					t.Errorf("Absent() = false, want true")
				}
				if _, ok := got.Existing(); ok {
					t.Errorf("Existing() ok = true, want false")
				}
			case tt.wantReason != nil:
				if got.Absent() {
					t.Errorf("Absent() = true, want false")
				}
				if _, ok := got.Existing(); ok {
					t.Errorf("Existing() ok = true, want false")
				}
				if reason := got.UnavailableReason(); reason != tt.wantReason {
					t.Errorf("UnavailableReason() = %v, want %v", reason, tt.wantReason)
				}
			default:
				env, ok := got.Existing()
				if !ok {
					t.Fatalf("Existing() ok = false, want true")
				}
				if env.ID != tt.wantID || env.Name != tt.wantName {
					t.Errorf("Existing() = (%d, %q), want (%d, %q)", env.ID, env.Name, tt.wantID, tt.wantName)
				}
				if got.Absent() {
					t.Errorf("Absent() = true, want false")
				}
			}
		})
	}
}

//trace:checks FR-004
func TestEnvironment_DeploymentBranchPolicy(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	versionTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "v*"}

	readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{versionTag, mainBranch}})
	unknownPatterns := Unavailable[DeploymentPatterns](UnverifiableUnknownValue)
	tests := []struct {
		name        string
		environment Environment
		want        SettingObservation[setting.DeploymentBranchPolicy]
	}{
		{
			name:        "mode other than selected has the mode only",
			environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyProtectedBranches)},
			want:        Observed(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)),
		},
		{
			name:        "selected with read patterns has the patterns in the read order",
			environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.WithDeploymentPatterns(readPatterns),
			want:        Observed(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{versionTag, mainBranch})),
		},
		{
			name:        "selected with unavailable patterns is unavailable with the same reason",
			environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.WithDeploymentPatterns(unknownPatterns),
			want:        Unavailable[setting.DeploymentBranchPolicy](UnverifiableUnknownValue),
		},
		{
			// 方式が返らなければ個別パターンは読まないため、nil でも止まらない
			name:        "not returned mode is not returned without reading patterns",
			environment: Environment{Name: "unknown-mode", DeploymentBranchPolicyMode: Unavailable[setting.DeploymentBranchPolicyMode](UnverifiableNotReturned)},
			want:        Unavailable[setting.DeploymentBranchPolicy](UnverifiableNotReturned),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.environment.DeploymentBranchPolicy(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("DeploymentBranchPolicy() = %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("selected without read patterns panics instead of reading an empty set", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("DeploymentBranchPolicy() did not panic")
			}
		}()
		Environment{Name: "unread", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.DeploymentBranchPolicy()
	})
}

//trace:checks FR-004
func TestEnvironment_Settings(t *testing.T) {
	reviewers := setting.ReviewerSetOf(nil)
	// 真偽値の二つの設定は違う値にし、キーと観測結果の組を取り違えたら一致しないようにする
	environment := Environment{
		Name:                       "production",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll),
		Protection:                 EnvironmentProtection{ReviewerSet: Observed(reviewers), PreventSelfReview: Observed(true), WaitTimer: Observed(30), AdminBypass: false},
	}
	type read struct {
		environment string
		key         setting.Key
		observation SettingObservation[setting.Value]
	}
	want := []read{
		{environment: "production", key: setting.EnvironmentDeploymentBranchPolicy, observation: Observed(setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)))},
		{environment: "production", key: setting.EnvironmentReviewerSet, observation: Observed(setting.ReviewerSetValue(reviewers))},
		{environment: "production", key: setting.EnvironmentPreventSelfReview, observation: Observed(setting.BoolValue(true))},
		{environment: "production", key: setting.EnvironmentWaitTimer, observation: Observed(setting.WaitTimerValue(30))},
		{environment: "production", key: setting.EnvironmentAdminBypass, observation: Observed(setting.BoolValue(false))},
	}
	// 使う側が読む読み取りメソッドを通して比べる
	var got []read
	for _, s := range environment.Settings() {
		got = append(got, read{environment: s.EnvironmentName(), key: s.Key(), observation: s.Observation()})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Settings() = %+v, want %+v", got, want)
	}
}

//trace:checks FR-004
func TestEnvironment_Setting(t *testing.T) {
	reviewers := setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})
	// 真偽値の二つの設定は違う値にし、取り違えたら一致しないようにする
	observed := Environment{
		Name:                       "production",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyProtectedBranches),
		Protection:                 EnvironmentProtection{ReviewerSet: Observed(reviewers), PreventSelfReview: Observed(true), WaitTimer: Observed(30), AdminBypass: false},
	}
	unknownPatterns := Unavailable[DeploymentPatterns](UnverifiableUnknownValue)
	unavailable := Environment{
		Name:                       "staging",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
		Protection: EnvironmentProtection{
			ReviewerSet:       Unavailable[setting.ReviewerSet](UnverifiableNotReturned),
			PreventSelfReview: Unavailable[bool](UnverifiableNotReturned),
			WaitTimer:         Unavailable[int](UnverifiableNotReturned),
			AdminBypass:       true,
		},
	}.WithDeploymentPatterns(unknownPatterns)
	cases := []struct {
		name        string
		environment Environment
		key         setting.Key
		want        SettingObservation[setting.Value]
	}{
		{
			name: "deployment_branch_policy is its deployment branch policy", environment: observed, key: setting.EnvironmentDeploymentBranchPolicy,
			want: Observed(setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))),
		},
		{
			name: "unavailable deployment patterns make deployment_branch_policy unavailable with the same reason", environment: unavailable, key: setting.EnvironmentDeploymentBranchPolicy,
			want: Unavailable[setting.Value](UnverifiableUnknownValue),
		},
		{name: "reviewers is its reviewer set", environment: observed, key: setting.EnvironmentReviewerSet, want: Observed(setting.ReviewerSetValue(reviewers))},
		{
			name: "unavailable reviewers are unavailable with the same reason", environment: unavailable, key: setting.EnvironmentReviewerSet,
			want: Unavailable[setting.Value](UnverifiableNotReturned),
		},
		{name: "prevent_self_review is its prevent_self_review", environment: observed, key: setting.EnvironmentPreventSelfReview, want: Observed(setting.BoolValue(true))},
		{
			name: "not returned prevent_self_review is unavailable with the same reason", environment: unavailable, key: setting.EnvironmentPreventSelfReview,
			want: Unavailable[setting.Value](UnverifiableNotReturned),
		},
		{name: "wait_timer is its wait timer in minutes", environment: observed, key: setting.EnvironmentWaitTimer, want: Observed(setting.WaitTimerValue(30))},
		{
			name: "not returned wait_timer is unavailable with the same reason", environment: unavailable, key: setting.EnvironmentWaitTimer,
			want: Unavailable[setting.Value](UnverifiableNotReturned),
		},
		{name: "can_admins_bypass is its admin bypass", environment: observed, key: setting.EnvironmentAdminBypass, want: Observed(setting.BoolValue(false))},
		{name: "can_admins_bypass of another environment is its own admin bypass", environment: unavailable, key: setting.EnvironmentAdminBypass, want: Observed(setting.BoolValue(true))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.environment.Setting(tc.key); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%s) = %+v, want %+v", tc.key, got, tc.want)
			}
		})
	}

	for _, key := range []setting.Key{setting.HasWiki, setting.EnvironmentResource, setting.EnvironmentVariable, setting.Key("environments.unknown")} {
		t.Run(string(key)+" is not a setting in an environment and panics", func(t *testing.T) {
			assertPanics(t, func() { observed.Setting(key) })
		})
	}
}

//trace:checks FR-004
func TestEnvironment_DeploymentPatternID(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	mainTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "main"}
	readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}, IDs: map[setting.DeploymentPattern]DeploymentPatternID{mainBranch: 10}})
	read := Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.WithDeploymentPatterns(readPatterns)
	unknown := Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.WithDeploymentPatterns(Unavailable[DeploymentPatterns](UnverifiableUnknownValue))

	tests := []struct {
		name        string
		environment Environment
		pattern     setting.DeploymentPattern
		wantID      DeploymentPatternID
		wantOK      bool
	}{
		{name: "read pattern has its ID", environment: read, pattern: mainBranch, wantID: 10, wantOK: true},
		{name: "pattern not in the read patterns has no ID", environment: read, pattern: mainTag},
		{name: "mode other than selected has no ID", environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll)}, pattern: mainBranch},
		{name: "unavailable patterns have no ID", environment: unknown, pattern: mainBranch},
		// 方式が返らなければ個別パターンは読んでいないため、止まらずに ID を持たない
		{name: "not returned mode has no ID", environment: Environment{DeploymentBranchPolicyMode: Unavailable[setting.DeploymentBranchPolicyMode](UnverifiableNotReturned)}, pattern: mainBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := tt.environment.DeploymentPatternID(tt.pattern)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("DeploymentPatternID() = (%d, %v), want (%d, %v)", id, ok, tt.wantID, tt.wantOK)
			}
		})
	}

	t.Run("selected without read patterns panics instead of having no ID", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("DeploymentPatternID() did not panic")
			}
		}()
		Environment{Name: "unread", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.DeploymentPatternID(mainBranch)
	})
}

// TestEnvironment_DeletedValue は、削除で失われる値の全体を、示せるときだけ値にし、示せないときは知らない種類の保護ルールがあればそれだけを返すことを確かめる。
//
//trace:checks FR-004 INV-001
func TestEnvironment_DeletedValue(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	reviewers := setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{octocat}, Logins: map[setting.Reviewer]string{octocat: "octocat"}})
	readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}})
	unknownPatterns := Unavailable[DeploymentPatterns](UnverifiableUnknownValue)
	customRule := []UninterpretedPart{{Kind: UninterpretedProtectionRuleType, Name: "custom_rule"}}
	// protected は、5項目のどれもゼロ値でない、方式が selected の Environment。unreadPatterns は、その個別パターンを読んでいない Environment。
	unreadPatterns := Environment{
		ID: 1, Name: "legacy",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
		Protection:                 EnvironmentProtection{WaitTimer: Observed(30), ReviewerSet: Observed(reviewers), PreventSelfReview: Observed(true), AdminBypass: true},
	}
	protected := unreadPatterns.WithDeploymentPatterns(readPatterns)
	with := func(change func(*Environment)) Environment {
		e := protected
		change(&e)
		return e
	}

	// wantReason は示せないときの理由。示せるときはゼロ値で、理由を読むと止まることを確かめる。
	tests := []struct {
		name        string
		environment Environment
		wantValue   *setting.EnvironmentDeletedValue
		wantRules   []UninterpretedPart
		wantReason  UnavailableReason
	}{
		{
			name:        "an interpreted environment has all five items with the patterns and the reviewer logins without protection rules",
			environment: protected,
			wantValue: &setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{mainBranch}),
				ReviewerSet:            reviewers,
				PreventSelfReview:      true,
				WaitTimer:              30,
				AdminBypass:            true,
			},
		},
		{
			name:        "an environment without protection rules has the default items",
			environment: Environment{ID: 2, Name: "open", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
			wantValue: &setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll),
				ReviewerSet:            setting.ReviewerSetOfRule(nil),
			},
		},
		{
			name:        "a protection rule of an unknown type has no value and returns the protection rule",
			environment: with(func(e *Environment) { e.UninterpretedProtectionRules = customRule }),
			wantRules:   customRule,
			wantReason:  UnverifiableUninterpretedParts,
		},
		{
			name: "an unknown reviewer set has neither a value nor protection rules instead of an empty set",
			environment: with(func(e *Environment) {
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnverifiableUnknownValue)
			}),
			wantReason: UnverifiableUnknownValue,
		},
		{
			name:        "unknown deployment patterns have neither a value nor protection rules instead of the mode only",
			environment: with(func(e *Environment) { *e = e.WithDeploymentPatterns(unknownPatterns) }),
			wantReason:  UnverifiableUnknownValue,
		},
		{
			name: "a not returned mode has the reason of the deployment branch policy",
			environment: with(func(e *Environment) {
				*e = unreadPatterns
				e.DeploymentBranchPolicyMode = Unavailable[setting.DeploymentBranchPolicyMode](UnverifiableNotReturned)
			}),
			wantReason: UnverifiableNotReturned,
		},
		{
			name: "a not returned reviewer set has its reason",
			environment: with(func(e *Environment) {
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnverifiableNotReturned)
			}),
			wantReason: UnverifiableNotReturned,
		},
		{
			// 自己承認の禁止を false で埋めると、失われる true を示さないため
			name:        "a not returned prevent_self_review has no value and its reason",
			environment: with(func(e *Environment) { e.Protection.PreventSelfReview = Unavailable[bool](UnverifiableNotReturned) }),
			wantReason:  UnverifiableNotReturned,
		},
		{
			name:        "a not returned wait timer has no value and its reason",
			environment: with(func(e *Environment) { e.Protection.WaitTimer = Unavailable[int](UnverifiableNotReturned) }),
			wantReason:  UnverifiableNotReturned,
		},
		{
			// 失われる値の並び（デプロイ元制限、担当者の集合、自己承認の禁止、待機時間）で最初の観測不能の理由にする
			name: "unknown deployment patterns come before a not returned reviewer set",
			environment: with(func(e *Environment) {
				*e = e.WithDeploymentPatterns(unknownPatterns)
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnverifiableNotReturned)
			}),
			wantReason: UnverifiableUnknownValue,
		},
		{
			name: "an unknown reviewer set comes before a not returned prevent_self_review and wait timer",
			environment: with(func(e *Environment) {
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnverifiableUnknownValue)
				e.Protection.PreventSelfReview = Unavailable[bool](UnverifiableNotReturned)
				e.Protection.WaitTimer = Unavailable[int](UnverifiableNotReturned)
			}),
			wantReason: UnverifiableUnknownValue,
		},
		{
			name: "a protection rule of an unknown type is returned together with an unknown value",
			environment: with(func(e *Environment) {
				e.UninterpretedProtectionRules = customRule
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnverifiableUnknownValue)
				*e = e.WithDeploymentPatterns(unknownPatterns)
			}),
			wantRules:  customRule,
			wantReason: UnverifiableUninterpretedParts,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.environment.DeletedValue()
			value, ok := got.Value()
			if ok != (tt.wantValue != nil) || (ok && !reflect.DeepEqual(value, *tt.wantValue)) {
				t.Errorf("DeletedValue().Value() = (%+v, %v), want %+v", value, ok, tt.wantValue)
			}
			if rules := got.UninterpretedProtectionRules(); !reflect.DeepEqual(rules, tt.wantRules) {
				t.Errorf("DeletedValue().UninterpretedProtectionRules() = %+v, want %+v", rules, tt.wantRules)
			}
			if tt.wantReason == nil {
				return
			}
			if reason := got.UnavailableReason(); reason != tt.wantReason {
				t.Errorf("DeletedValue().UnavailableReason() = %v, want %v", reason, tt.wantReason)
			}
		})
	}

	t.Run("selected without read patterns panics instead of reading the mode only", func(t *testing.T) {
		assertPanics(t, func() { unreadPatterns.DeletedValue() })
	})
}

// TestEnvironment_WithDeploymentPatterns は、方式を selected と観測した Environment だけが個別パターンを持てることを確かめる。
// ほかの方式の Environment に個別パターンを持たせると、方式と個別パターンが食い違った観測結果になるため止まる。
//
//trace:checks FR-004
func TestEnvironment_WithDeploymentPatterns(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	patterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}})

	t.Run("a selected environment has the patterns in its deployment branch policy", func(t *testing.T) {
		got := Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.WithDeploymentPatterns(patterns).DeploymentBranchPolicy()
		if want := Observed(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{mainBranch})); !reflect.DeepEqual(got, want) {
			t.Errorf("DeploymentBranchPolicy() = %+v, want %+v", got, want)
		}
	})
	stopping := []struct {
		name string
		mode SettingObservation[setting.DeploymentBranchPolicyMode]
	}{
		{name: "a mode other than selected stops", mode: Observed(setting.DeploymentBranchPolicyProtectedBranches)},
		{name: "an unavailable mode stops", mode: Unavailable[setting.DeploymentBranchPolicyMode](UnverifiableNotReturned)},
	}
	for _, tc := range stopping {
		t.Run(tc.name, func(t *testing.T) {
			assertPanics(t, func() {
				Environment{Name: "production", DeploymentBranchPolicyMode: tc.mode}.WithDeploymentPatterns(patterns)
			})
		})
	}
}

// TestEnvironment_Variables は、読んでいない変数の一覧を、一つもないことと取り違えずに止まることを確かめる。
//
//trace:checks FR-004
func TestEnvironment_Variables(t *testing.T) {
	t.Run("read empty variables are empty", func(t *testing.T) {
		if got := (Environment{Name: "production"}).WithVariables(Variables{}).Variables(); got.Existing != nil {
			t.Errorf("Variables() = %+v, want empty", got)
		}
	})
	t.Run("read variables are returned", func(t *testing.T) {
		variables := Variables{Existing: []Variable{{Name: "REGION", Value: "eu"}}}
		if got := (Environment{Name: "production"}).WithVariables(variables).Variables(); !reflect.DeepEqual(got, variables) {
			t.Errorf("Variables() = %+v, want %+v", got, variables)
		}
	})
	t.Run("unread variables stop", func(t *testing.T) {
		assertPanics(t, func() { Environment{Name: "production"}.Variables() })
	})
}

// TestEnvironment_Secrets は、読んでいない Secret の一覧を、一つもないことと取り違えずに止まることを確かめる。
//
//trace:checks FR-004 INV-001
func TestEnvironment_Secrets(t *testing.T) {
	t.Run("read empty secrets are empty", func(t *testing.T) {
		if got := (Environment{Name: "legacy"}).WithSecrets(EnvironmentSecrets{}).Secrets(); got.Existing != nil {
			t.Errorf("Secrets() = %+v, want empty", got)
		}
	})
	t.Run("read secrets are returned", func(t *testing.T) {
		secrets := EnvironmentSecrets{Existing: []EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-01T00:00:00Z"}}}
		if got := (Environment{Name: "legacy"}).WithSecrets(secrets).Secrets(); !reflect.DeepEqual(got, secrets) {
			t.Errorf("Secrets() = %+v, want %+v", got, secrets)
		}
	})
	t.Run("unread secrets stop", func(t *testing.T) {
		assertPanics(t, func() { Environment{Name: "legacy"}.Secrets() })
	})
}
