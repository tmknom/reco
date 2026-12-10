package configuration

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// 設定の定義の事実と入力検証は、同じ GitHub の挙動を二か所に書く。このファイルのテストは、事実ごとに対応する YAML の例を持たせ、
// 事実だけを足したり変えたりして入力検証と食い違う変更を、例の不足や不一致で失敗させる。
// 例は、事実が表す宣言の組を YAML で書き、その組の値が事実の求める状態の外にあることも事実から確かめる。

// factKey は、事実を識別する設定の組。
type factKey struct{ first, second setting.Key }

// retrievalExample は、取得条件の下位の設定と、求める状態を満たさない上位の宣言の組を持つ宣言の例。
type retrievalExample struct {
	body string
	// upperOutside は、例が宣言する上位の設定の値。取得条件の求める状態を満たさない。
	upperOutside setting.Value
	wantReason   string
}

// TestUpperStateRetrievalsAreEnforced は、上位の設定の状態の取得条件ごとに、下位の設定と、求める状態を満たさない上位の宣言の組を、入力検証が拒否することを確かめる。
// 求める状態を満たさない上位のまま下位を宣言すると、GitHub が値を返さず、宣言した値を確かめられないため。
func TestUpperStateRetrievalsAreEnforced(t *testing.T) {
	const selected = "        selected_actions:\n          github_owned_allowed: true\n          verified_allowed: false\n          patterns_allowed: [a/*]\n"
	notConfigured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)
	disabled := "    actions:\n      permissions:\n        enabled: false\n"
	notConfiguredSetup := "    security:\n      code_scanning_default_setup:\n        state: not-configured\n"
	const underNotConfigured = "state not-configured cannot be declared with languages, query_suite, or threat_model"
	examples := map[factKey]retrievalExample{
		{setting.AllowedActions, setting.ActionsEnabled}: {
			body: disabled + "        allowed_actions: all\n", upperOutside: setting.BoolValue(false),
			wantReason: "enabled false cannot be declared with allowed_actions",
		},
		{setting.SHAPinningRequired, setting.ActionsEnabled}: {
			body: disabled + "        sha_pinning_required: true\n", upperOutside: setting.BoolValue(false),
			wantReason: "enabled false cannot be declared with sha_pinning_required",
		},
		{setting.SelectedActions, setting.AllowedActions}: {
			body:         "    actions:\n      permissions:\n        allowed_actions: all\n" + selected,
			upperOutside: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll),
			wantReason:   `selected_actions is allowed only when allowed_actions is "selected"`,
		},
		{setting.DefaultSetupLanguages, setting.DefaultSetupState}: {
			body: notConfiguredSetup + "        languages: [go]\n", upperOutside: notConfigured, wantReason: underNotConfigured,
		},
		{setting.DefaultSetupQuerySuite, setting.DefaultSetupState}: {
			body: notConfiguredSetup + "        query_suite: default\n", upperOutside: notConfigured, wantReason: underNotConfigured,
		},
		{setting.DefaultSetupThreatModel, setting.DefaultSetupState}: {
			body: notConfiguredSetup + "        threat_model: remote\n", upperOutside: notConfigured, wantReason: underNotConfigured,
		},
	}
	used := map[factKey]bool{}
	for _, c := range settingdef.All().UpperStateRetrievals {
		key := factKey{c.Lower(), c.Upper()}
		t.Run(string(key.first), func(t *testing.T) {
			example, ok := examples[key]
			if !ok {
				t.Fatalf("no example for the retrieval condition of %s under %s; add a declaration that the validation rejects", key.first, key.second)
			}
			used[key] = true
			if c.Required().SatisfiedBy(example.upperOutside) {
				t.Errorf("example value %+v of %s satisfies the required state, want a value outside it", example.upperOutside, key.second)
			}
			got, err := parseConsistencyDeclaration(example.body)
			if err == nil {
				t.Fatalf("parse() = %+v, want an error containing %q", got, example.wantReason)
			}
			if !strings.Contains(err.Error(), example.wantReason) {
				t.Errorf("parse() error = %q, want it to contain %q", err, example.wantReason)
			}
		})
	}
	for key := range examples {
		if !used[key] {
			t.Errorf("example for %s under %s matches no retrieval condition; remove it or restore the fact", key.first, key.second)
		}
	}
}

// sideEffectExample は、値を変える副作用の起こす設定と受ける設定の組を持つ宣言の例。
type sideEffectExample struct {
	body string
	// causeOutside は、例が宣言する起こす設定の値。保たれる状態を満たさない。
	causeOutside setting.Value
	// affectedDeclared は、例が宣言する受ける設定の値。副作用のあとの値と違う。
	affectedDeclared setting.Value
	wantReason       string
}

// TestValueSideEffectsAreEnforced は、値を変える副作用 (設定の依存関係から導くものを含む) ごとに、保たれる状態を離れる起こす設定の宣言と、
// 副作用のあとの値と違う受ける設定の宣言の組を、入力検証が拒否することを確かめる。
// 組を許すと、GitHub が副作用で値を変え、宣言した値を実現できないため。どの副作用も、YAML の宣言の組として書ける。
func TestValueSideEffectsAreEnforced(t *testing.T) {
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	examples := map[factKey]sideEffectExample{
		{setting.ActionsEnabled, setting.DefaultSetupState}: {
			body:         "    actions:\n      permissions:\n        enabled: false\n    security:\n      code_scanning_default_setup:\n        state: configured\n",
			causeOutside: setting.BoolValue(false), affectedDeclared: configured,
			wantReason: "while actions.permissions.enabled is false",
		},
		{setting.DependabotAlerts, setting.DependabotSecurityUpdates}: {
			body:         "    security:\n      dependabot_alerts: false\n      dependabot_security_updates: true\n",
			causeOutside: setting.BoolValue(false), affectedDeclared: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesStateOf(true)),
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{setting.SecretScanningEnabled, setting.RepositoryPushProtection}: {
			body:         "    security:\n      secret_scanning: false\n      secret_scanning_push_protection: true\n",
			causeOutside: setting.BoolValue(false), affectedDeclared: setting.BoolValue(true),
			wantReason: "secret_scanning false cannot be declared with secret_scanning_push_protection true",
		},
		{setting.EnvironmentReviewerSet, setting.EnvironmentPreventSelfReview}: {
			body:         "    environments:\n      - name: staging\n        reviewers: []\n        prevent_self_review: true\n",
			causeOutside: setting.ReviewerSetValue(setting.ReviewerSet{}), affectedDeclared: setting.BoolValue(true),
			wantReason: "must not be true when reviewers is []",
		},
	}
	used := map[factKey]bool{}
	definitions := settingdef.All()
	for _, cause := range setting.Keys() {
		for _, e := range definitions.ValueSideEffectsCausedBy(cause) {
			key := factKey{e.Cause(), e.Affected()}
			t.Run(string(key.first)+"/"+string(key.second), func(t *testing.T) {
				example, ok := examples[key]
				if !ok {
					t.Fatalf("no example for the side effect of %s on %s; add a declaration that the validation rejects", key.first, key.second)
				}
				used[key] = true
				if e.Kept().SatisfiedBy(example.causeOutside) {
					t.Errorf("example value of %s satisfies the kept state, want a value outside it", key.first)
				}
				if e.After().Equal(example.affectedDeclared) {
					t.Errorf("example value of %s equals the value after the side effect, want a different value", key.second)
				}
				got, err := parseConsistencyDeclaration(example.body)
				if err == nil {
					t.Fatalf("parse() = %+v, want an error containing %q", got, example.wantReason)
				}
				if !strings.Contains(err.Error(), example.wantReason) {
					t.Errorf("parse() error = %q, want it to contain %q", err, example.wantReason)
				}
			})
		}
	}
	for key := range examples {
		if !used[key] {
			t.Errorf("example for %s on %s matches no side effect; remove it or restore the fact", key.first, key.second)
		}
	}
}

// combinationExample は、組み合わせの制約のメンバーをすべて false と宣言する例。
type combinationExample struct {
	body       string
	wantReason string
}

// TestCombinationConstraintsAreEnforced は、組み合わせの制約ごとに、すべてのメンバーを false とする宣言を、入力検証が拒否することを確かめる。
// GitHub はこの組み合わせを受け付けず、期待値だけで決まるため。拒否しなければ、計画の適用可能性の判断が不変条件の破れとして止まる。
// 例は、制約のメンバーをそれぞれ false と宣言していることも確かめる。
func TestCombinationConstraintsAreEnforced(t *testing.T) {
	examples := map[string]combinationExample{
		combinationName(setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge): {
			body:       "    general:\n      allow_squash_merge: false\n      allow_merge_commit: false\n      allow_rebase_merge: false\n",
			wantReason: "allow_squash_merge, allow_merge_commit, and allow_rebase_merge cannot all be false",
		},
	}
	used := map[string]bool{}
	for _, c := range settingdef.All().CombinationConstraints {
		name := combinationName(c.Members...)
		t.Run(name, func(t *testing.T) {
			example, ok := examples[name]
			if !ok {
				t.Fatalf("no example for the combination constraint of %s; add a declaration of every member false that the validation rejects", name)
			}
			used[name] = true
			got, err := parseConsistencyDeclaration(example.body)
			if err == nil {
				t.Fatalf("parse() = %+v, want an error containing %q", got, example.wantReason)
			}
			if !strings.Contains(err.Error(), example.wantReason) {
				t.Errorf("parse() error = %q, want it to contain %q", err, example.wantReason)
			}
			for _, member := range c.Members {
				// 前の空白は、ほかのキーの名前の末尾 (allow_merge_commit の merge_commit など) との一致を避ける
				if declaredFalse := " " + member.DeclaredKeyName() + ": false\n"; !strings.Contains(example.body, declaredFalse) {
					t.Errorf("example does not declare %q", strings.TrimSpace(declaredFalse))
				}
			}
		})
	}
	for name := range examples {
		if !used[name] {
			t.Errorf("example for %s matches no combination constraint; remove it or restore the fact", name)
		}
	}
}

// impliedExample は、期待値が含む状態を持つ設定の宣言と、含まれる設定を重ねて宣言した例。
type impliedExample struct {
	body string
	// impliedDeclared は、例が重ねて宣言する、含まれる設定の値。事実の含む状態と同じ値である。
	impliedDeclared setting.Value
}

// TestImpliedStatesAreNotManaged は、期待値が含む状態の事実ごとに、含まれる設定を重ねて宣言しても管理設定にならないことを確かめる。
// 含まれる設定の期待値は含む側が担うため、重ねて管理すると同じ変更が二重に現れる。
func TestImpliedStatesAreNotManaged(t *testing.T) {
	examples := map[factKey]impliedExample{
		{setting.AllowedActions, setting.ActionsEnabled}: {
			body:            "    actions:\n      permissions:\n        enabled: true\n        allowed_actions: all\n",
			impliedDeclared: setting.BoolValue(true),
		},
	}
	used := map[factKey]bool{}
	for _, s := range settingdef.All().ImpliedStates {
		key := factKey{s.Setting, s.Implied}
		t.Run(string(key.first)+"/"+string(key.second), func(t *testing.T) {
			example, ok := examples[key]
			if !ok {
				t.Fatalf("no example for the state implied by %s; add a declaration that also declares %s", key.first, key.second)
			}
			used[key] = true
			if !s.Value.Equal(example.impliedDeclared) {
				t.Errorf("example declares %s as %+v, want the implied value %+v", key.second, example.impliedDeclared, s.Value)
			}
			declaration, err := parseConsistencyDeclaration(example.body)
			if err != nil {
				t.Fatalf("parse() error = %v", err)
			}
			var managed []setting.Key
			for _, m := range declaration.Repositories[0].DesiredState.ManagedSettings() {
				managed = append(managed, m.Unit.Key())
			}
			var hasSetting, hasImplied bool
			for _, k := range managed {
				hasSetting = hasSetting || k == key.first
				hasImplied = hasImplied || k == key.second
			}
			if !hasSetting {
				t.Errorf("managed settings = %v, want %s", managed, key.first)
			}
			if hasImplied {
				t.Errorf("managed settings = %v, want %s left out because %s implies it", managed, key.second, key.first)
			}
		})
	}
	for key := range examples {
		if !used[key] {
			t.Errorf("example for %s implying %s matches no implied state; remove it or restore the fact", key.first, key.second)
		}
	}
}

// parseConsistencyDeclaration は、リポジトリの宣言 body (4つの空白で字下げした、セクションから始まる YAML) を一つ持つ文書を解析する。
func parseConsistencyDeclaration(body string) (Declaration, error) {
	return parse([]byte("repositories:\n  - name: owner/repo\n" + body))
}

// combinationName は、組み合わせの制約をメンバーの並びで識別する名前を返す。
func combinationName(members ...setting.Key) string {
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = string(m)
	}
	return strings.Join(names, "+")
}
