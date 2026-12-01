package changeplan

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

const twoRepositoriesSource = `repositories:
  - name: owner/first
    general:
      allow_auto_merge: true
  - name: owner/second
    general:
      allow_auto_merge: true
      delete_branch_on_merge: true
`

//trace:checks FR-006 FR-007 FR-008
func TestPlan_NotApplicableError(t *testing.T) {
	zeta, alpha := mustReference(t, "owner/zeta"), mustReference(t, "owner/alpha")
	match := SettingPlan{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: Match}
	applicable := SettingPlan{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable()}
	notApplicable := SettingPlan{
		Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: setting.BoolValue(true),
		Result: NotComparable, Applicability: NotApplicable(NotApplicableActionsRemainDisabled),
	}
	cases := []struct {
		name         string
		repositories []RepositoryPlan
		want         string
	}{
		{
			name:         "plan without not-applicable changes has no error",
			repositories: []RepositoryPlan{{Target: zeta, Settings: []SettingPlan{match, applicable}}},
		},
		{
			name: "not-applicable settings in two repositories are all named in the change plan order",
			repositories: []RepositoryPlan{
				{Target: zeta, Settings: []SettingPlan{applicable, notApplicable}},
				{Target: alpha, Settings: []SettingPlan{notApplicable}},
			},
			want: "plan cannot be applied: owner/zeta: actions.permissions.sha_pinning_required is not applicable; owner/alpha: actions.permissions.sha_pinning_required is not applicable",
		},
		{
			name: "not-applicable environment is named with its environment name",
			repositories: []RepositoryPlan{{Target: zeta, Settings: []SettingPlan{{
				Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, "cafe")}, Result: NotComparable,
				Applicability: NotApplicable(NotApplicableNameUndetermined),
			}}}},
			want: "plan cannot be applied: owner/zeta: environments.cafe is not applicable",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Plan{Repositories: tc.repositories}.NotApplicableError()
			if tc.want == "" {
				if err != nil {
					t.Errorf("NotApplicableError() = %v, want nil", err)
				}
				return
			}
			if err == nil || err.Error() != tc.want {
				t.Errorf("NotApplicableError() = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestSettingPlan_IsConfirmedCreation は、確認済みの差分の作成を、存在しないと確かめたリポジトリリソースの不一致とする定義を確かめる。
//
//trace:checks FR-007
func TestSettingPlan_IsConfirmedCreation(t *testing.T) {
	environment := setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, "production")}
	ruleset := rulesetUnit(t, "protect")
	absent := github.Observed(setting.Absent())
	disabled := protectRuleset()
	disabled.Enforcement = setting.RulesetEnforcementDisabled
	cases := []struct {
		name string
		plan SettingPlan
		want bool
	}{
		{name: "mismatch of an absent environment is a creation", plan: SettingPlan{Unit: environment, Observed: absent, Desired: setting.Present(), Result: Mismatch}, want: true},
		{
			name: "mismatch of an existing ruleset is a value change, not a creation",
			plan: SettingPlan{Unit: ruleset, Observed: github.Observed(setting.RulesetValue(disabled)), Desired: setting.RulesetValue(protectRuleset()), Result: Mismatch},
		},
		{
			name: "variable declared absent and observed absent is not a creation",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: mustVariableName(t, "REGION")}, Observed: absent, Desired: setting.Absent(), Result: Match},
		},
		{name: "environment whose existence cannot be determined is not a creation", plan: SettingPlan{Unit: environment, Observed: github.Unavailable[setting.Value](github.UnavailableNameUndetermined), Desired: setting.Present(), Result: NotComparable}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.IsConfirmedCreation(); got != tc.want {
				t.Errorf("IsConfirmedCreation() = %t, want %t", got, tc.want)
			}
		})
	}
}

//trace:checks FR-007
func TestSettingPlan_IsEnvironmentCreation(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	absent := github.Observed(setting.Absent())
	cases := []struct {
		name string
		plan SettingPlan
		want bool
	}{
		{name: "creation of an environment is an environment creation", plan: SettingPlan{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Observed: absent, Desired: setting.Present(), Result: Mismatch}, want: true},
		{
			name: "creation of a variable in an environment is not an environment creation",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: production, Variable: mustVariableName(t, "REGION")}, Observed: absent, Desired: setting.VariableValue("eu"), Result: Mismatch},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.IsEnvironmentCreation(); got != tc.want {
				t.Errorf("IsEnvironmentCreation() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestSettingPlan_IsDeletion は、削除を、存在しないことを宣言したリポジトリリソースの不一致とする定義を確かめる。
//
//trace:checks FR-007 INV-001
func TestSettingPlan_IsDeletion(t *testing.T) {
	ruleset := rulesetUnit(t, "protect")
	absent := github.Observed(setting.Absent())
	cases := []struct {
		name string
		plan SettingPlan
		want bool
	}{
		{name: "mismatch of an existing ruleset declared absent is a deletion", plan: SettingPlan{Unit: ruleset, Observed: github.Observed(setting.RulesetValue(protectRuleset())), Desired: setting.Absent(), Result: Mismatch}, want: true},
		{name: "creation of a ruleset is not a deletion", plan: SettingPlan{Unit: ruleset, Observed: absent, Desired: setting.RulesetValue(protectRuleset()), Result: Mismatch}},
		{name: "absent ruleset declared absent is a match, not a deletion", plan: SettingPlan{Unit: ruleset, Observed: absent, Desired: setting.Absent(), Result: Match}},
		{
			name: "ruleset declared absent whose existence cannot be determined is not a deletion",
			plan: SettingPlan{Unit: ruleset, Observed: github.Unavailable[setting.Value](github.UnavailableNameUndetermined), Desired: setting.Absent(), Result: NotComparable},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.IsDeletion(); got != tc.want {
				t.Errorf("IsDeletion() = %t, want %t", got, tc.want)
			}
		})
	}
}

//trace:checks FR-007 INV-001
func TestSettingPlan_IsEnvironmentDeletion(t *testing.T) {
	environment := setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, "production")}
	present, absent := github.Observed(setting.Present()), github.Observed(setting.Absent())
	cases := []struct {
		name string
		plan SettingPlan
		want bool
	}{
		{name: "mismatch of an existing environment declared absent is an environment deletion", plan: SettingPlan{Unit: environment, Observed: present, Desired: setting.Absent(), Result: Mismatch}, want: true},
		{name: "creation of an environment is not an environment deletion", plan: SettingPlan{Unit: environment, Observed: absent, Desired: setting.Present(), Result: Mismatch}},
		{name: "absent environment declared absent is a match, not an environment deletion", plan: SettingPlan{Unit: environment, Observed: absent, Desired: setting.Absent(), Result: Match}},
		{
			name: "deletion of a ruleset is not an environment deletion",
			plan: SettingPlan{Unit: rulesetUnit(t, "protect"), Observed: github.Observed(setting.RulesetValue(protectRuleset())), Desired: setting.Absent(), Result: Mismatch},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.IsEnvironmentDeletion(); got != tc.want {
				t.Errorf("IsEnvironmentDeletion() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestRepositoryPlan_Count(t *testing.T) {
	r := RepositoryPlan{Settings: []SettingPlan{{Result: Mismatch}, {Result: Match}, {Result: Mismatch}, {Result: NotComparable}}}
	if got := r.Count(Mismatch); got != 2 {
		t.Errorf("Count(Mismatch) = %d, want 2", got)
	}
}

// TestSettingPlan_IsPlannedChange は、変更予定を不一致と比較不能の管理設定とする定義を確かめる。
//
//trace:checks FR-008
func TestSettingPlan_IsPlannedChange(t *testing.T) {
	cases := []struct {
		name   string
		result ReconciliationResult
		want   bool
	}{
		{name: "match is not a planned change", result: Match, want: false},
		{name: "mismatch is a planned change", result: Mismatch, want: true},
		{name: "not comparable is a planned change", result: NotComparable, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (SettingPlan{Result: tc.result}).IsPlannedChange(); got != tc.want {
				t.Errorf("IsPlannedChange() = %v, want %v", got, tc.want)
			}
		})
	}

	// 照合結果を設定し損ねた計画を、変更不要として黙って消すことも、変更予定として表示に流すこともしないため
	t.Run("plan without a reconciliation result panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("IsPlannedChange() did not panic")
			}
		}()
		SettingPlan{}.IsPlannedChange()
	})
}

//trace:checks FR-008
func TestRepositoryPlan_HasPlannedChanges(t *testing.T) {
	cases := []struct {
		name     string
		settings []SettingPlan
		want     bool
	}{
		{name: "no setting has no planned change", want: false},
		{name: "only matches have no planned change", settings: []SettingPlan{{Result: Match}, {Result: Match}}, want: false},
		{name: "a planned change after a match is found", settings: []SettingPlan{{Result: Match}, {Result: Mismatch}}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (RepositoryPlan{Settings: tc.settings}).HasPlannedChanges(); got != tc.want {
				t.Errorf("HasPlannedChanges() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-006 FR-007
func TestRepositoryPlan_NotApplicableChanges(t *testing.T) {
	notApplicable := SettingPlan{
		Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: setting.BoolValue(true),
		Result: NotComparable, Applicability: NotApplicable(NotApplicableActionsRemainDisabled),
	}
	applicable := SettingPlan{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Result: Mismatch, Applicability: Applicable()}
	match := SettingPlan{Unit: setting.Unit{Key: setting.DeleteBranchOnMerge}, Result: Match}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []SettingPlan
	}{
		{name: "matches and applicable changes have no not-applicable change", settings: []SettingPlan{match, applicable}, want: nil},
		{name: "only the not-applicable change is returned among the other plans", settings: []SettingPlan{applicable, notApplicable, match}, want: []SettingPlan{notApplicable}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (RepositoryPlan{Settings: tc.settings}).NotApplicableChanges(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("NotApplicableChanges() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSettingPlan_EnablesActionsByPolicy(t *testing.T) {
	cases := []struct {
		name string
		plan SettingPlan
		want bool
	}{
		{
			name: "allowed_actions unavailable because actions is disabled enables actions",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Result: NotComparable},
			want: true,
		},
		{
			name: "allowed_actions with an observed policy does not enable actions",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Result: Mismatch},
			want: false,
		},
		{
			name: "allowed_actions unavailable for another reason does not enable actions",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Unavailable[setting.Value](github.UnavailableNotSelected), Result: NotComparable},
			want: false,
		},
		{
			name: "selected_actions unavailable because actions is disabled does not enable actions",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.SelectedActions}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Result: NotComparable},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.EnablesActionsByPolicy(); got != tc.want {
				t.Errorf("EnablesActionsByPolicy() = %t, want %t", got, tc.want)
			}
		})
	}
}

//trace:checks FR-001 FR-002 FR-005
func TestGenerate(t *testing.T) {
	file := func(files fstest.MapFS) configuration.File {
		return configuration.File{Dir: files, Name: "reco.yaml", Path: "./reco.yaml"}
	}
	declared := fstest.MapFS{"reco.yaml": {Data: []byte(twoRepositoriesSource)}}

	t.Run("no selection observes all declarations in the declared order", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/first":  githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, DeleteBranchOnMerge: true}.JSON()),
			"GET /repos/owner/second": githubtest.OK(githubtest.RepositoryBody{ID: 2, AllowAutoMerge: true, DeleteBranchOnMerge: true}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(declared), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/first", "GET /repos/owner/second"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		var targets []string
		var ids []repository.ID
		for _, r := range got.Repositories {
			targets = append(targets, r.Target.String())
			ids = append(ids, r.RepositoryID)
		}
		if want := []string{"owner/first", "owner/second"}; !slices.Equal(targets, want) {
			t.Errorf("targets = %v, want %v", targets, want)
		}
		if want := []repository.ID{1, 2}; !slices.Equal(ids, want) {
			t.Errorf("repository IDs = %v, want %v", ids, want)
		}
	})

	t.Run("selected declaration is the only one observed and reconciled", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/second": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		sel := mustReference(t, "Owner/Second")

		got, err := Generate(context.Background(), client, file(declared), &sel)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/second"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []RepositoryPlan{{
			Target:       mustReference(t, "owner/second"),
			RepositoryID: 7,
			Settings: []SettingPlan{
				{Unit: setting.Unit{Key: setting.DeleteBranchOnMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable()},
				{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable()},
			},
		}}
		if !reflect.DeepEqual(got.Repositories, want) {
			t.Errorf("Repositories = %+v, want %+v", got.Repositories, want)
		}
	})

	t.Run("missing configuration file is reported before any request", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, nil))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		_, err := Generate(context.Background(), client, file(fstest.MapFS{}), nil)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Generate() error = %v, want %v", err, fs.ErrNotExist)
		}
		if len(server.Requests()) != 0 {
			t.Errorf("got requests %v, want none", server.RequestLines())
		}
	})

	t.Run("invalid declaration of an unselected repository is rejected before any request", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, nil))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n  - name: owner/first\n    general:\n      allow_auto_merge: true\n  - name: owner/second\n    general:\n      allow_auto_merge: yes\n"
		files := fstest.MapFS{"reco.yaml": {Data: []byte(src)}}

		_, err := Generate(context.Background(), client, file(files), new(mustReference(t, "owner/first")))
		if err == nil {
			t.Error("Generate() error = nil, want a configuration error")
		}
		if len(server.Requests()) != 0 {
			t.Errorf("got requests %v, want none", server.RequestLines())
		}
	})

	t.Run("target selection failure is returned before any request", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, nil))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		sel := mustReference(t, "owner/other")

		if _, err := Generate(context.Background(), client, file(declared), &sel); err == nil {
			t.Fatal("Generate() error = nil, want an error")
		}
		if len(server.Requests()) != 0 {
			t.Errorf("got requests %v, want none", server.RequestLines())
		}
	})
}

//trace:checks FR-008
func TestGenerate_SecondObservationFailureStopsPlan(t *testing.T) {
	server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/first":  githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		"GET /repos/owner/second": {Status: http.StatusForbidden},
	}))
	client := github.New("test-token", github.WithBaseURL(server.URL()))
	const src = "repositories:\n" +
		"  - name: owner/first\n    general:\n      allow_auto_merge: true\n" +
		"  - name: owner/second\n    general:\n      allow_auto_merge: true\n" +
		"  - name: owner/third\n    general:\n      allow_auto_merge: true\n"
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}

	got, err := Generate(context.Background(), client, file, nil)
	if !errors.Is(err, github.ErrForbidden) {
		t.Errorf("Generate() error = %v, want %v", err, github.ErrForbidden)
	}
	if err == nil || !strings.HasPrefix(err.Error(), "fetch repository owner/second") {
		t.Errorf("Generate() error = %v, want it to start with %q", err, "fetch repository owner/second")
	}
	if !reflect.DeepEqual(got, Plan{}) {
		t.Errorf("Generate() = %+v, want the zero plan", got)
	}
	if want := []string{"GET /repos/owner/first", "GET /repos/owner/second"}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want %v", server.RequestLines(), want)
	}
}

const workflowSource = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
    actions:
      workflow_permissions:
        default_workflow_permissions: read
`

// TestGenerate_DefaultBranch は、計画時の観測が宣言したデフォルトブランチの存在を読み、適用可能性の判断に渡すことを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_DefaultBranch(t *testing.T) {
	const src = `repositories:
  - name: owner/repo
    general:
      default_branch: develop
`
	server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":                  githubtest.OK(githubtest.RepositoryBody{ID: 7, DefaultBranch: "main"}.JSON()),
		"GET /repos/owner/repo/branches/develop": {Status: http.StatusNotFound, Body: `{"message": "Branch not found"}`},
	}))
	client := github.New("test-token", github.WithBaseURL(server.URL()))

	got, err := Generate(context.Background(), client, configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}, nil)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	want := []SettingPlan{{
		Unit: setting.Unit{Key: setting.DefaultBranch}, Observed: github.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"),
		Result: Mismatch, Applicability: NotApplicable(NotApplicableDeclaredBranchAbsent),
	}}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
	}
}

// TestGenerate_Archived は、アーカイブする宣言で Dependabot と Secret scanning の領域を読み、止まる設定を副作用として計画に入れることと、
// 解除する宣言で計画時の観測を再開する設定の判断に渡すことを、観測から計画まで通して確かめる。
//
//trace:checks FR-004 FR-006 FR-007 INV-001
func TestGenerate_Archived(t *testing.T) {
	file := func(src string) configuration.File {
		return configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	}

	t.Run("archiving shows the enabled settings it stops", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    general:\n      archived: true\n"
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                          githubtest.OK(githubtest.RepositoryBody{ID: 7, Admin: true, SecretScanning: true, SecretScanningPushProtection: true}.JSON()),
			"GET /repos/owner/repo/vulnerability-alerts":     {Status: http.StatusNoContent},
			"GET /repos/owner/repo/automated-security-fixes": githubtest.OK(githubtest.AutomatedSecurityFixesBody{}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.Archived}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Result: Mismatch, Applicability: Applicable(),
			SideEffects: []SideEffect{
				{Kind: SideEffectDependabotAlertsStoppedWhileArchived, Observed: github.Observed(setting.BoolValue(true))},
				{Kind: SideEffectPushProtectionStoppedWhileArchived, Observed: github.Observed(setting.BoolValue(true))},
			},
			SettingsExpectedUnaffected: []SettingExpectedUnaffected{
				{Key: setting.DependabotSecurityUpdates, Observed: github.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled))},
			},
		}}
		if len(got.Repositories) != 1 || !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Repositories = %+v, want one repository plan with settings %+v", got.Repositories, want)
		}
	})

	t.Run("unarchiving a private repository with secret scanning declared does not resume push protection", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    general:\n      has_issues: true\n      archived: false\n    security:\n      secret_scanning: true\n"
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, Archived: true, Private: true}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{
			{Unit: setting.Unit{Key: setting.HasIssues}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable()},
			{
				Unit: setting.Unit{Key: setting.Archived}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Result: Mismatch, Applicability: Applicable(),
				ResumedSettings: []setting.Key{setting.DependabotAlerts, setting.DependabotSecurityUpdates},
			},
			{
				Unit: setting.Unit{Key: setting.SecretScanningEnabled}, Observed: github.Unavailable[setting.Value](github.UnavailablePrivateRepository), Desired: setting.BoolValue(true),
				Result: NotComparable, Applicability: NotApplicable(NotApplicablePrivateRepository),
			},
		}
		if len(got.Repositories) != 1 || !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Repositories = %+v, want one repository plan with settings %+v", got.Repositories, want)
		}
	})

	t.Run("archived repository without archived declared remains archived and its general change is not applicable", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    general:\n      has_issues: true\n"
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, Archived: true}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.HasIssues}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Result: Mismatch, Applicability: NotApplicable(NotApplicableRepositoryRemainsArchived),
		}}
		if len(got.Repositories) != 1 || !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Fatalf("Repositories = %+v, want one repository plan with settings %+v", got.Repositories, want)
		}
		if transition := got.Repositories[0].ArchiveTransition(); transition != ArchiveTransitionRemainsArchived {
			t.Errorf("ArchiveTransition() = %d, want %d", transition, ArchiveTransitionRemainsArchived)
		}
	})
}

// TestGenerate_MergeMethods は、無効のまま残るマージ方式が、適用不能の判断とともに管理設定の計画に入ることを確かめる。
//
//trace:checks FR-006 INV-001
func TestGenerate_MergeMethods(t *testing.T) {
	const src = `repositories:
  - name: owner/repo
    general:
      allow_squash_merge: false
      allow_merge_commit: false
`
	server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, AllowSquashMerge: true, AllowMergeCommit: true}.JSON()),
	}))
	client := github.New("test-token", github.WithBaseURL(server.URL()))

	got, err := Generate(context.Background(), client, configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}, nil)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	disabled := func(key setting.Key) SettingPlan {
		return SettingPlan{
			Unit: setting.Unit{Key: key}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Result: Mismatch,
			Applicability: NotApplicable(NotApplicableNoMergeMethodEnabled, setting.AllowRebaseMerge),
		}
	}
	want := []SettingPlan{disabled(setting.AllowSquashMerge), disabled(setting.AllowMergeCommit)}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
	}
}

//trace:checks FR-004 FR-005
func TestGenerate_ObservedAreas(t *testing.T) {
	file := func(src string) configuration.File {
		return configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	}
	repositoryBody := githubtest.RepositoryBody{ID: 7}.JSON()

	t.Run("general only sends only the repository GET", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/first": githubtest.OK(repositoryBody),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		if _, err := Generate(context.Background(), client, file(twoRepositoriesSource), new(mustReference(t, "owner/first"))); err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/first"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
	})

	t.Run("declared workflow permissions are observed and reconciled", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                              githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions/workflow": githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "write", CanApprovePullRequestReviews: true}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(workflowSource), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/workflow"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{
			{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable()},
			{
				Unit: setting.Unit{Key: setting.DefaultWorkflowPermissions}, Observed: github.Observed(setting.PermissionLevelValue(setting.PermissionWrite)), Desired: setting.PermissionLevelValue(setting.PermissionRead),
				Result: Mismatch, Applicability: Applicable(),
			},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("each repository reads only the areas of its own management scope", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/first":                               githubtest.OK(repositoryBody),
			"GET /repos/owner/second":                              githubtest.OK(repositoryBody),
			"GET /repos/owner/second/actions/permissions/workflow": githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
			"GET /repos/owner/third":                               githubtest.OK(repositoryBody),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n" +
			"  - name: owner/first\n    general:\n      allow_auto_merge: true\n" +
			"  - name: owner/second\n    actions:\n      workflow_permissions:\n        default_workflow_permissions: read\n" +
			"  - name: owner/third\n    general:\n      allow_auto_merge: true\n"

		if _, err := Generate(context.Background(), client, file(src), nil); err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []string{"GET /repos/owner/first", "GET /repos/owner/second", "GET /repos/owner/second/actions/permissions/workflow", "GET /repos/owner/third"}
		if got := server.RequestLines(); !slices.Equal(got, want) {
			t.Errorf("requests = %v, want %v", got, want)
		}
	})

	const environmentsSource = "repositories:\n  - name: owner/repo\n    environments:\n      - name: production\n        deployment_branch_policy:\n          mode: protected_branches\n      - name: staging\n"

	t.Run("declared environments are observed and planned with their applicability", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{
				{ID: 2, Name: "Staging"},
			}}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(environmentsSource), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		type planned struct {
			unit          string
			result        ReconciliationResult
			applicability Applicability
		}
		var plans []planned
		for _, s := range got.Repositories[0].Settings {
			plans = append(plans, planned{s.Unit.String(), s.Result, s.Applicability})
		}
		want := []planned{
			{"environments.production", Mismatch, Applicable()},
			{"environments.production.deployment_branch_policy", NotComparable, Applicable()},
			{"environments.staging", Match, Applicability{}},
		}
		if !reflect.DeepEqual(plans, want) {
			t.Errorf("plans = %+v, want %+v", plans, want)
		}
	})

	t.Run("declared environment variables are read only from listed environments and planned after each environment", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    environments:\n" +
			"      - name: production\n        variables:\n          - name: REGION\n            value: eu\n" +
			"      - name: staging\n        variables:\n          - name: REGION\n            value: us\n"
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{
				{ID: 2, Name: "production"},
			}}.JSON()),
			"GET /repos/owner/repo/environments/production/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
				{Name: "REGION", Value: "us"},
			}}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		// 存在しない staging には変数の一覧を送らない
		want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments", "GET /repos/owner/repo/environments/production/variables"}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		type planned struct {
			unit          string
			result        ReconciliationResult
			applicability Applicability
		}
		var plans []planned
		for _, s := range got.Repositories[0].Settings {
			plans = append(plans, planned{s.Unit.String(), s.Result, s.Applicability})
		}
		wantPlans := []planned{
			{"environments.production", Match, Applicability{}},
			{"environments.production.variables.REGION", Mismatch, Applicable()},
			{"environments.staging", Mismatch, Applicable()},
			{"environments.staging.variables.REGION", NotComparable, Applicable()},
		}
		if !reflect.DeepEqual(plans, wantPlans) {
			t.Errorf("plans = %+v, want %+v", plans, wantPlans)
		}
	})

	t.Run("environment declared absent is read with its variables and secrets and planned as a deletion with what it loses", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    environments:\n" +
			"      - name: legacy\n        state: absent\n" +
			"      - name: staging\n"
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
				{ID: 3, Name: "Legacy"}, {ID: 2, Name: "staging"},
			}}.JSON()),
			"GET /repos/owner/repo/environments/Legacy/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
				{Name: "REGION", Value: "eu"},
			}}.JSON()),
			"GET /repos/owner/repo/environments/Legacy/secrets": githubtest.OK(
				`{"total_count": 1, "secrets": [{"name": "TOKEN", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-02T03:04:05Z"}]}`,
			),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		// 存在を宣言した staging には変数と Secret の一覧を送らない
		want := []string{
			"GET /repos/owner/repo", "GET /repos/owner/repo/environments",
			"GET /repos/owner/repo/environments/Legacy/variables", "GET /repos/owner/repo/environments/Legacy/secrets",
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		settings := got.Repositories[0].Settings
		if len(settings) != 2 || !settings[0].IsEnvironmentDeletion() || !settings[0].Applicability.IsApplicable() || settings[1].Result != Match {
			t.Fatalf("Settings = %+v, want an applicable deletion of legacy and a match of staging", settings)
		}
		wantLoss := &EnvironmentDeletionLoss{
			DeletedValue: setting.EnvironmentDeletedValue{DeploymentBranchPolicy: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyAll}, ReviewerSet: setting.ReviewerSetOfRule(nil)},
			Variables:    []github.Variable{{Name: "REGION", Value: "eu"}},
			Secrets:      []github.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}},
		}
		if !reflect.DeepEqual(settings[0].EnvironmentDeletionLoss, wantLoss) {
			t.Errorf("EnvironmentDeletionLoss = %+v, want %+v", settings[0].EnvironmentDeletionLoss, wantLoss)
		}
		wantEffects := []SideEffect{{Kind: SideEffectEnvironmentVariablesDeleted}, {Kind: SideEffectEnvironmentSecretsDeleted}}
		if !reflect.DeepEqual(settings[0].SideEffects, wantEffects) {
			t.Errorf("SideEffects = %+v, want %+v", settings[0].SideEffects, wantEffects)
		}
	})

	t.Run("undeclared environments are listed but their patterns and variables are not read", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    environments:\n" +
			"      - name: production\n        variables:\n          - name: REGION\n            value: eu\n"
		selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
				{ID: 1, Name: "undeclared", DeploymentBranchPolicy: selected},
				{ID: 2, Name: "production", DeploymentBranchPolicy: selected},
			}}.JSON()),
			"GET /repos/owner/repo/environments/production/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON()),
			"GET /repos/owner/repo/environments/production/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
				{Name: "REGION", Value: "eu"},
			}}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []string{
			"GET /repos/owner/repo", "GET /repos/owner/repo/environments",
			"GET /repos/owner/repo/environments/production/deployment-branch-policies", "GET /repos/owner/repo/environments/production/variables",
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		for _, s := range got.Repositories[0].Settings {
			if s.Result != Match {
				t.Errorf("%s result = %v, want %v", s.Unit, s.Result, Match)
			}
		}
	})

	t.Run("environments observation failure is returned without planning a creation", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":              githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/environments": {Status: http.StatusForbidden},
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(environmentsSource), nil)
		if !errors.Is(err, github.ErrForbidden) {
			t.Errorf("Generate() error = %v, want %v", err, github.ErrForbidden)
		}
		if !reflect.DeepEqual(got, Plan{}) {
			t.Errorf("Generate() = %+v, want the zero plan", got)
		}
	})

	const variablesSource = "repositories:\n  - name: owner/repo\n    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n        - name: GO_ARCH\n          value: amd64\n"

	t.Run("declared repository variables are observed and planned as a value update and a creation", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 2, Variables: []githubtest.VariableBody{
				{Name: "GO_VERSION", Value: "1.26"}, {Name: "UNDECLARED", Value: "u"},
			}}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(variablesSource), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/variables"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{
			{Unit: variableUnit(t, "GO_VERSION"), Observed: github.Observed(setting.VariableValue("1.26")), Desired: setting.VariableValue("1.27"), Result: Mismatch, Applicability: Applicable()},
			{Unit: variableUnit(t, "GO_ARCH"), Observed: github.Observed(setting.Absent()), Desired: setting.VariableValue("amd64"), Result: Mismatch, Applicability: Applicable()},
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("repository variables observation failure is returned without planning a creation", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                   githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/variables": {Status: http.StatusForbidden},
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(variablesSource), nil)
		if !errors.Is(err, github.ErrForbidden) {
			t.Errorf("Generate() error = %v, want %v", err, github.ErrForbidden)
		}
		if !reflect.DeepEqual(got, Plan{}) {
			t.Errorf("Generate() = %+v, want the zero plan", got)
		}
	})

	t.Run("workflow permissions observation failure is returned without a plan", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                              githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions/workflow": {Status: http.StatusForbidden},
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(workflowSource), nil)
		if !errors.Is(err, github.ErrForbidden) {
			t.Errorf("Generate() error = %v, want %v", err, github.ErrForbidden)
		}
		if !reflect.DeepEqual(got, Plan{}) {
			t.Errorf("Generate() = %+v, want the zero plan", got)
		}
	})
}

const rulesetsSource = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
    rulesets:
      - name: protect
        target: branch
        enforcement: active
        conditions:
          ref_name:
            include: ["~DEFAULT_BRANCH"]
            exclude: []
        bypass_actors:
          - actor_type: RepositoryRole
            actor_id: 5
            bypass_mode: always
        rules:
          - type: deletion
`

// TestGenerate_Rulesets は、入口が宣言した Ruleset の名前を観測の読む範囲に渡し、Ruleset の計画を照合と適用可能性まで生成することを確かめる。
//
//trace:checks INV-001 FR-004 FR-005
func TestGenerate_Rulesets(t *testing.T) {
	file := func(src string) configuration.File {
		return configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	}
	type planned struct {
		unit          string
		result        ReconciliationResult
		applicability Applicability
	}
	plansOf := func(p Plan) []planned {
		var plans []planned
		for _, s := range p.Repositories[0].Settings {
			plans = append(plans, planned{s.Unit.String(), s.Result, s.Applicability})
		}
		return plans
	}

	t.Run("declared ruleset is read in detail only for the same name and planned with its applicability", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, AllowAutoMerge: true}.JSON()),
			"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{
				{ID: 2, Name: "undeclared"}, {ID: 1, Name: "Protect"},
			}.JSON()),
			"GET /repos/owner/repo/rulesets/1": githubtest.OK(githubtest.RulesetBody{
				ID: 1, Name: "Protect", Target: "branch", Enforcement: "disabled", Include: []string{"~DEFAULT_BRANCH"},
				BypassActors: []githubtest.BypassActorBody{{ActorType: "RepositoryRole", ActorID: 5, BypassMode: "always"}}, Rules: []string{githubtest.DeletionRuleBody},
			}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(rulesetsSource), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/rulesets", "GET /repos/owner/repo/rulesets/1"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []planned{
			{"general.allow_auto_merge", Match, Applicability{}},
			{"rulesets.protect", Mismatch, Applicable()},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	const requiringStagingSource = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: protect\n        target: branch\n        enforcement: active\n" +
		"        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: []\n" +
		"        bypass_actors: []\n        rules:\n          - type: required_deployments\n            parameters:\n              required_deployment_environments: [staging, production]\n"

	t.Run("ruleset requiring environments reads only the environment list and is not applicable for an absent name", func(t *testing.T) {
		selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
				{ID: 1, Name: "staging", DeploymentBranchPolicy: selected}, {ID: 2, Name: "Production"},
			}}.JSON()),
			"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(requiringStagingSource), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		// 宣言していない Environment の個別パターンは、方式が selected でも読まない
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments", "GET /repos/owner/repo/rulesets"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []planned{{"rulesets.protect", Mismatch, NotApplicableAbsentEnvironments([]string{"production"})}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	t.Run("environments created by the same plan are created before the ruleset that requires them", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":              githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{}.JSON()),
			"GET /repos/owner/repo/rulesets":     githubtest.OK(githubtest.RulesetsBody{}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		// rulesets を environments より前に書いても、Environment の作成が先になる
		src := requiringStagingSource + "    environments:\n      - name: staging\n      - name: production\n"

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []planned{
			{"environments.staging", Mismatch, Applicable()},
			{"environments.production", Mismatch, Applicable()},
			{"rulesets.protect", Mismatch, Applicable()},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Fatalf("plans = %+v, want %+v", got, want)
		}
		changes, err := got.Repositories[0].LogicalChanges()
		if err != nil {
			t.Fatalf("LogicalChanges() error = %v", err)
		}
		var kinds []UpdateOperationKind
		for _, c := range changes {
			for _, o := range c.Operations {
				kinds = append(kinds, o.Kind)
			}
		}
		if want := []UpdateOperationKind{EnvironmentCreation, EnvironmentCreation, RulesetCreation}; !slices.Equal(kinds, want) {
			t.Errorf("operation kinds = %v, want %v", kinds, want)
		}
	})

	t.Run("declared tag ruleset matches the same tag ruleset on GitHub", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":          githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{{ID: 1, Name: "Tags"}}.JSON()),
			"GET /repos/owner/repo/rulesets/1": githubtest.OK(githubtest.RulesetBody{
				ID: 1, Name: "Tags", Target: "tag", Enforcement: "active", Include: []string{"~ALL"}, Exclude: []string{"refs/tags/wip/*"},
				Rules: []string{githubtest.DeletionRuleBody},
			}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: tags\n        target: tag\n        enforcement: active\n" +
			"        conditions:\n          ref_name:\n            include: [\"~ALL\"]\n            exclude: [refs/tags/wip/*]\n" +
			"        bypass_actors: []\n        rules:\n          - type: deletion\n"

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []planned{{"rulesets.tags", Match, Applicability{}}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	t.Run("ruleset declared absent is read in detail only for the same name and planned as a deletion", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{
				{ID: 2, Name: "undeclared"}, {ID: 1, Name: "Legacy"},
			}.JSON()),
			"GET /repos/owner/repo/rulesets/1": githubtest.OK(githubtest.RulesetBody{
				ID: 1, Name: "Legacy", Target: "branch", Enforcement: "disabled", Include: []string{"~DEFAULT_BRANCH"},
				BypassActors: []githubtest.BypassActorBody{{ActorType: "RepositoryRole", ActorID: 5, BypassMode: "always"}}, Rules: []string{githubtest.DeletionRuleBody},
			}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: legacy\n        state: absent\n"

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/rulesets", "GET /repos/owner/repo/rulesets/1"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []planned{{"rulesets.legacy", Mismatch, Applicable()}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	t.Run("ruleset declared absent with an unknown enforcement is not applicable because of the uninterpreted enforcement", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":          githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{{ID: 1, Name: "Legacy"}}.JSON()),
			"GET /repos/owner/repo/rulesets/1": githubtest.OK(githubtest.RulesetBody{
				ID: 1, Name: "Legacy", Target: "branch", Enforcement: "enforced", Include: []string{"~DEFAULT_BRANCH"},
				BypassActors: []githubtest.BypassActorBody{{ActorType: "RepositoryRole", ActorID: 5, BypassMode: "always"}}, Rules: []string{githubtest.DeletionRuleBody},
			}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: legacy\n        state: absent\n"

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []planned{{"rulesets.legacy", NotComparable, NotApplicable(NotApplicableUninterpretedParts)}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
		wantParts := []github.UninterpretedPart{{Kind: github.UninterpretedEnforcement, Name: "enforced"}}
		if parts := got.Repositories[0].Settings[0].UninterpretedParts; !reflect.DeepEqual(parts, wantParts) {
			t.Errorf("UninterpretedParts = %+v, want %+v", parts, wantParts)
		}
	})

	// 判断の理由は Rulesets の設計の適用可能性と副作用にある
	t.Run("ruleset allowing only a merge method the repository disables stays applicable without notes", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":          githubtest.OK(githubtest.RepositoryBody{ID: 7, AllowMergeCommit: true}.JSON()),
			"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: protect\n        target: branch\n        enforcement: active\n" +
			"        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: []\n        bypass_actors: []\n" +
			"        rules:\n          - type: pull_request\n            parameters:\n              required_approving_review_count: 0\n" +
			"              dismiss_stale_reviews_on_push: false\n              require_code_owner_review: false\n" +
			"              require_last_push_approval: false\n              required_review_thread_resolution: false\n" +
			"              allowed_merge_methods: [squash]\n              require_extra_approval_for_unattributed_changes: false\n"

		got, err := Generate(context.Background(), client, file(src), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		settings := got.Repositories[0].Settings
		if len(settings) != 1 {
			t.Fatalf("settings = %+v, want only the ruleset plan", settings)
		}
		s := settings[0]
		if s.Result != Mismatch || !reflect.DeepEqual(s.Applicability, Applicable()) {
			t.Errorf("ruleset plan = %v, %+v, want Mismatch and applicable", s.Result, s.Applicability)
		}
		if s.SideEffects != nil || s.SettingsExpectedUnaffected != nil || s.ResumedSettings != nil {
			t.Errorf("ruleset plan has side effects %+v, expected unaffected %+v, resumed %+v, want none", s.SideEffects, s.SettingsExpectedUnaffected, s.ResumedSettings)
		}
	})

	t.Run("repository without declared rulesets sends no ruleset request", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		const src = "repositories:\n  - name: owner/repo\n    general:\n      allow_auto_merge: true\n"

		if _, err := Generate(context.Background(), client, file(src), nil); err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
	})

	t.Run("private repository sends no ruleset request and plans the other settings", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, Private: true}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file(rulesetsSource), nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []planned{
			{"general.allow_auto_merge", Mismatch, Applicable()},
			{"rulesets.protect", NotComparable, NotApplicable(NotApplicablePrivateRepository)},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})
}

const actionsPermissionsSource = `repositories:
  - name: owner/repo
    actions:
      permissions:
        allowed_actions: all
`

//trace:checks FR-004 FR-005 FR-006 FR-007
func TestGenerate_ActionsPermissions(t *testing.T) {
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(actionsPermissionsSource)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	repositoryBody := githubtest.RepositoryBody{ID: 7}.JSON()

	t.Run("declared policy is observed, judged applicable, and carries the side effect", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                                      githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions":                  githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "selected"}.JSON()),
			"GET /repos/owner/repo/actions/permissions/selected-actions": githubtest.OK(githubtest.SelectedActionsBody{GitHubOwnedAllowed: true, PatternsAllowed: []string{"example/*"}}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		wantPaths := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions", "GET /repos/owner/repo/actions/permissions/selected-actions"}
		if got := server.RequestLines(); !slices.Equal(got, wantPaths) {
			t.Errorf("requests = %v, want %v", got, wantPaths)
		}
		criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"example/*"}}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)),
			Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Result: Mismatch, Applicability: Applicable(),
			SideEffects: []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: github.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("declared enabled alone is reconciled and judged applicable without a side effect", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		enabledFile := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(strings.Replace(actionsPermissionsSource, "allowed_actions: all", "enabled: false", 1))}}, Name: "reco.yaml", Path: "./reco.yaml"}

		got, err := Generate(context.Background(), client, enabledFile, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.ActionsEnabled}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Result: Mismatch, Applicability: Applicable(),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("enabled true with a policy on disabled actions plans only the not-comparable policy", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		enabledFile := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(strings.Replace(actionsPermissionsSource, "allowed_actions: all", "enabled: true\n        allowed_actions: all", 1))}}, Name: "reco.yaml", Path: "./reco.yaml"}

		got, err := Generate(context.Background(), client, enabledFile, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if s := got.Repositories[0].Settings; len(s) != 1 || s[0].Unit.Key != setting.AllowedActions || s[0].Result != NotComparable {
			t.Errorf("Settings = %+v, want only the not-comparable %s", s, setting.AllowedActions)
		}
	})

	t.Run("sha_pinning_required alone on disabled actions is judged not applicable with the reason", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		shaFile := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(strings.Replace(actionsPermissionsSource, "allowed_actions: all", "sha_pinning_required: true", 1))}}, Name: "reco.yaml", Path: "./reco.yaml"}

		got, err := Generate(context.Background(), client, shaFile, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: setting.BoolValue(true),
			Result: NotComparable, Applicability: NotApplicable(NotApplicableActionsRemainDisabled),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("sha_pinning_required with enabled true on disabled actions is judged applicable with the enabling change", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		shaFile := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(strings.Replace(actionsPermissionsSource, "allowed_actions: all", "enabled: true\n        sha_pinning_required: true", 1))}}, Name: "reco.yaml", Path: "./reco.yaml"}

		got, err := Generate(context.Background(), client, shaFile, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{
			{
				Unit: setting.Unit{Key: setting.ActionsEnabled}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable(),
				ResumedSettings: []setting.Key{setting.AllowedActions, setting.SelectedActions},
			},
			{Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: setting.BoolValue(true), Result: NotComparable, Applicability: Applicable()},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("sha_pinning_required alone with an unknown policy is observed and judged applicable", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "future_policy"}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))
		shaFile := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(strings.Replace(actionsPermissionsSource, "allowed_actions: all", "sha_pinning_required: true", 1))}}, Name: "reco.yaml", Path: "./reco.yaml"}

		got, err := Generate(context.Background(), client, shaFile, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable(),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("declared policy of an unknown value is judged not applicable without a side effect", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "future_policy"}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Unavailable[setting.Value](github.UnavailableUnknownValue),
			Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Result: NotComparable, Applicability: NotApplicable(NotApplicableUnknownValue),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("actions permissions observation failure is returned without a plan", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                     githubtest.OK(repositoryBody),
			"GET /repos/owner/repo/actions/permissions": {Status: http.StatusForbidden},
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if !errors.Is(err, github.ErrForbidden) {
			t.Errorf("Generate() error = %v, want %v", err, github.ErrForbidden)
		}
		if !reflect.DeepEqual(got, Plan{}) {
			t.Errorf("Generate() = %+v, want the zero plan", got)
		}
	})
}

const actionsAccessSource = `repositories:
  - name: owner/repo
    actions:
      access:
        access_level: none
`

//trace:checks FR-005 FR-006
func TestGenerate_ActionsAccess(t *testing.T) {
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(actionsAccessSource)}}, Name: "reco.yaml", Path: "./reco.yaml"}

	t.Run("private repository is observed and organization is reconciled as an applicable mismatch", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo":                            githubtest.OK(githubtest.RepositoryBody{ID: 7, Private: true}.JSON()),
			"GET /repos/owner/repo/actions/permissions/access": githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "organization"}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/access"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{{
			Unit: setting.Unit{Key: setting.ActionsAccessLevel}, Observed: github.Observed(setting.AccessLevelValue(setting.AccessOrganization)), Desired: setting.AccessLevelValue(setting.AccessNone),
			Result: Mismatch, Applicability: Applicable(),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const forkPullRequestApprovalSource = `repositories:
  - name: owner/repo
    actions:
      fork_pr_contributor_approval:
        approval_policy: all_external_contributors
`

//trace:checks FR-005 FR-006
func TestGenerate_ForkPullRequestApproval(t *testing.T) {
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(forkPullRequestApprovalSource)}}, Name: "reco.yaml", Path: "./reco.yaml"}

	t.Run("public repository reads only the approval policy and reconciles it as an applicable mismatch", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval": githubtest.OK(githubtest.ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{{
			Unit:     setting.Unit{Key: setting.ForkPullRequestApproval},
			Observed: github.Observed(setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
			Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
			Result:   Mismatch, Applicability: Applicable(),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("private repository sends no read request and is not applicable", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, Private: true}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{{
			Unit:     setting.Unit{Key: setting.ForkPullRequestApproval},
			Observed: github.Unavailable[setting.Value](github.UnavailablePrivateRepository),
			Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
			Result:   NotComparable, Applicability: NotApplicable(NotApplicablePrivateRepository),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const forkPullRequestsSource = `repositories:
  - name: owner/repo
    actions:
      fork_pr_contributor_approval:
        approval_policy: all_external_contributors
      fork_pr_workflows_private_repos:
        run_workflows_from_fork_pull_requests: true
        send_write_tokens_to_workflows: false
        send_secrets_and_variables: true
        require_approval_for_fork_pr_workflows: true
`

// TestGenerate_PrivateForkPullRequestWorkflows は、承認ポリシーと実行条件を両方宣言したとき、
// 公開範囲に合う側だけを読み、合わない側を適用不能にすることを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_PrivateForkPullRequestWorkflows(t *testing.T) {
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(forkPullRequestsSource)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	approval := setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors)
	conditions := setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
		RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: true,
	})

	t.Run("private repository reads only the conditions and reconciles them as an applicable mismatch", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7, Private: true}.JSON()),
			"GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos": githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{
			{
				Unit: setting.Unit{Key: setting.ForkPullRequestApproval}, Observed: github.Unavailable[setting.Value](github.UnavailablePrivateRepository),
				Desired: approval, Result: NotComparable, Applicability: NotApplicable(NotApplicablePrivateRepository),
			},
			{
				Unit:     setting.Unit{Key: setting.PrivateForkPullRequestWorkflows},
				Observed: github.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
				Desired:  conditions, Result: Mismatch, Applicability: Applicable(),
			},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("public repository sends no read request for the conditions and makes them not applicable", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
			"GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval": githubtest.OK(githubtest.ForkPullRequestApprovalBody{ApprovalPolicy: "all_external_contributors"}.JSON()),
		}))
		client := github.New("test-token", github.WithBaseURL(server.URL()))

		got, err := Generate(context.Background(), client, file, nil)
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []SettingPlan{
			{Unit: setting.Unit{Key: setting.ForkPullRequestApproval}, Observed: github.Observed(approval), Desired: approval, Result: Match},
			{
				Unit: setting.Unit{Key: setting.PrivateForkPullRequestWorkflows}, Observed: github.Unavailable[setting.Value](github.UnavailablePublicRepository),
				Desired: conditions, Result: NotComparable, Applicability: NotApplicable(NotApplicablePublicRepository),
			},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const oidcSubjectSource = `repositories:
  - name: owner/repo
    actions:
      oidc_subject:
        use_default: false
        include_claim_keys:
          - repo
          - context
`

// TestGenerate_OIDCSubject は、oidc_subject の宣言が OIDC subject の領域だけを読ませ、不一致の計画が適用可能になり、
// 論理的な設定変更が、省略した項目を除いた承認時に予定した値を持つ一つの更新操作になることを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_OIDCSubject(t *testing.T) {
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(oidcSubjectSource)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":                                githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
		"GET /repos/owner/repo/actions/oidc/customization/sub": githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true, UseImmutableSubject: true}.JSON()),
	}))
	client := github.New("test-token", github.WithBaseURL(server.URL()))

	got, err := Generate(context.Background(), client, file, nil)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/oidc/customization/sub"}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want %v", server.RequestLines(), want)
	}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	unit := setting.Unit{Key: setting.OIDCSubject}
	observed := github.Observed(setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true}))
	desired := setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}})
	wantSettings := []SettingPlan{{Unit: unit, Observed: observed, Desired: desired, Result: Mismatch, Applicability: Applicable()}}
	if !reflect.DeepEqual(got.Repositories[0].Settings, wantSettings) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, wantSettings)
	}
	changes, err := got.Repositories[0].LogicalChanges()
	if err != nil {
		t.Fatalf("LogicalChanges() error = %v", err)
	}
	wantChanges := []LogicalChange{{
		DesiredState: []configuration.ManagedSetting{{Unit: unit, Desired: desired}},
		Operations: []UpdateOperation{{
			Kind: SettingUpdate, Unit: unit, Value: desired,
			PreconditionBases: []PreconditionBasis{
				{Unit: setting.Unit{Key: setting.Archived}, AnticipatedValue: AnticipateValue(setting.BoolValue(false))},
				{Unit: unit, AnticipatedValue: AnticipateUnchanged(observed)},
			},
		}},
	}}
	if !reflect.DeepEqual(changes, wantChanges) {
		t.Errorf("LogicalChanges() = %+v, want %+v", changes, wantChanges)
	}
}

const retentionSource = `repositories:
  - name: owner/repo
    actions:
      artifact_and_log_retention:
        days: 120
`

// TestGenerate_RetentionDays は、保持日数の照合と適用可能性が、同じ読み取りで観測した上限を使うことを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_RetentionDays(t *testing.T) {
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(retentionSource)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 7}.JSON()),
		"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention": githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 90}.JSON()),
	}))
	client := github.New("test-token", github.WithBaseURL(server.URL()))

	got, err := Generate(context.Background(), client, file, nil)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/artifact-and-log-retention"}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want %v", server.RequestLines(), want)
	}
	want := []SettingPlan{{
		Unit:     setting.Unit{Key: setting.RetentionDays},
		Observed: github.Observed(setting.RetentionDaysValue(90)),
		Desired:  setting.RetentionDaysValue(120),
		Result:   Mismatch, Applicability: NotApplicableAboveMaximum(90),
	}}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
	}
}
