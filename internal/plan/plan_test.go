package plan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

const repositoryRoute = "GET /repos/owner/repo"

const configSource = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
`

var errToken = errors.New("no token")

//trace:checks FR-007
func TestRun(t *testing.T) {
	newConfig := func(files fstest.MapFS, out *bytes.Buffer, baseURL *url.URL) Config {
		return Config{
			Token:         staticToken("test-token"),
			Configuration: configuration.File{Dir: files, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:           out,
			GitHubOptions: []github.Option{github.WithBaseURL(baseURL)},
		}
	}

	t.Run("generated change plan is written to Out", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		}))
		var out bytes.Buffer
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}

		if err := Run(context.Background(), newConfig(files, &out, server.URL())); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		requests := server.Requests()
		if len(requests) == 0 {
			t.Fatal("GitHub received no request, want at least one")
		}
		for _, r := range requests {
			if !strings.Contains(r.Authorization, "test-token") {
				t.Errorf("got Authorization %q, want it to contain the token", r.Authorization)
			}
		}
		for _, want := range []string{"false -> true", "Configuration: ./reco.yaml"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("got Out %q, want it to contain %q", out.String(), want)
			}
		}
	})

	t.Run("change plan with planned changes is written to Out in full before ErrPlannedChanges is returned when distinguished", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		}))
		var out bytes.Buffer
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}
		cfg := newConfig(files, &out, server.URL())
		cfg.DistinguishPlannedChanges = true

		if err := Run(context.Background(), cfg); !errors.Is(err, ErrPlannedChanges) {
			t.Errorf("Run() error = %v, want %v", err, ErrPlannedChanges)
		}
		if !strings.Contains(out.String(), "false -> true") || !strings.HasSuffix(out.String(), "Repositories checked: 1\n") {
			t.Errorf("got Out %q, want the whole change plan", out.String())
		}
	})

	t.Run("not-applicable change plan returns only the not-applicable error even when planned changes are distinguished", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		}))
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    general:\n      allow_auto_merge: true\n    actions:\n      permissions:\n        sha_pinning_required: true\n")}}
		cfg := newConfig(files, &bytes.Buffer{}, server.URL())
		cfg.DistinguishPlannedChanges = true

		err := Run(context.Background(), cfg)
		if !errors.Is(err, changeplan.ErrNotApplicable) || errors.Is(err, ErrPlannedChanges) {
			t.Errorf("Run() error = %v, want %v without %v", err, changeplan.ErrNotApplicable, ErrPlannedChanges)
		}
	})

	t.Run("not-applicable change plan is written to Out in full before the error is returned", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
			"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		}))
		var out bytes.Buffer
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        sha_pinning_required: true\n")}}

		if err := Run(context.Background(), newConfig(files, &out, server.URL())); err == nil {
			t.Error("Run() error = nil, want an error")
		}
		if !strings.HasSuffix(out.String(), "\nPlan cannot be applied.\n") {
			t.Errorf("got Out %q, want the whole change plan ending with Plan cannot be applied.", out.String())
		}
	})

	t.Run("write failure is returned", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		}))
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}
		cfg := newConfig(files, nil, server.URL())
		cfg.Out = failingWriter{}

		if err := Run(context.Background(), cfg); !errors.Is(err, errWrite) {
			t.Errorf("Run() error = %v, want %v", err, errWrite)
		}
	})

	// 選択を渡し損ねると、宣言したリポジトリの計画が作られて成功する
	t.Run("invalid input is returned without asking for the token", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, nil))
		var out bytes.Buffer
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}
		cfg := newConfig(files, &out, server.URL())
		selection := mustReference(t, "owner/other")
		cfg.Selection = &selection
		cfg.Token = func(context.Context) (string, error) {
			t.Error("Token was called, want it not to be called for invalid input")
			return "", errToken
		}

		if err := Run(context.Background(), cfg); !errors.Is(err, changeplan.ErrInvalidInput) {
			t.Errorf("Run() error = %v, want %v", err, changeplan.ErrInvalidInput)
		}
		if len(server.Requests()) != 0 {
			t.Errorf("got requests %v, want none", server.RequestLines())
		}
	})

	t.Run("token failure is returned", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, nil))
		var out bytes.Buffer
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}
		cfg := newConfig(files, &out, server.URL())
		cfg.Token = func(context.Context) (string, error) { return "", errToken }

		if err := Run(context.Background(), cfg); !errors.Is(err, errToken) {
			t.Errorf("Run() error = %v, want %v", err, errToken)
		}
	})

	t.Run("plan-time observation failure is returned without writing to Out", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: {Status: http.StatusNotFound},
		}))
		var out bytes.Buffer
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}

		err := Run(context.Background(), newConfig(files, &out, server.URL()))
		if !errors.Is(err, observation.ErrNotFound) {
			t.Errorf("Run() error = %v, want %v", err, observation.ErrNotFound)
		}
		if out.Len() != 0 {
			t.Errorf("got Out %q, want empty", out.String())
		}
	})
}

// TestPresentPlan は、apply が承認の前に行う論理的な設定変更の導出を、plan も通すことを確かめる。
// 導けない変更計画は Change Planning の不変条件が破れたときにしか生じないため、計画を直接組み立てて渡す。
//
//trace:checks FR-007
func TestPresentPlan(t *testing.T) {
	cfg := Config{Configuration: configuration.File{Path: "./reco.yaml"}, Out: &bytes.Buffer{}}
	plan := func(s changeplan.SettingPlan) changeplan.Plan {
		return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []changeplan.SettingPlan{s}}}}
	}

	t.Run("write failure of a plan that is not applicable returns both the write failure and the reason", func(t *testing.T) {
		notApplicable := changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
			Judgment: changeplan.NotComparableJudgment(shaPinningUnresolved()),
		}
		failing := cfg
		failing.Out = failingWriter{}
		err := presentPlan(failing, plan(notApplicable))
		if !errors.Is(err, errWrite) || !errors.Is(err, changeplan.ErrNotApplicable) {
			t.Errorf("presentPlan() error = %v, want both %v and %v", err, errWrite, changeplan.ErrNotApplicable)
		}
	})

	// 遷移先が selected のポリシーの変更予定を伴わない、比較不能な選択方式の Actions 許可条件の変更予定は、
	// 表示はできるが、論理的な設定変更を導くと対になるポリシーの変更予定がなく panic する
	t.Run("planned change that cannot form a logical change panics", func(t *testing.T) {
		criteria := changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions)),
			Desired: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true}), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
		}
		defer func() {
			if recover() == nil {
				t.Error("presentPlan() did not panic")
			}
		}()
		_ = presentPlan(cfg, plan(criteria))
	})
}

//trace:checks FR-007 FR-014
func TestPlannedChangesError(t *testing.T) {
	planOf := func(s changeplan.SettingPlan) changeplan.Plan {
		return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []changeplan.SettingPlan{s}}}}
	}
	withChange := planOf(changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	})
	withoutChange := planOf(changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true),
		Judgment: changeplan.MatchJudgment(),
	})
	cases := []struct {
		name        string
		distinguish bool
		plan        changeplan.Plan
		want        error
	}{
		{name: "planned changes distinguished return ErrPlannedChanges", distinguish: true, plan: withChange, want: ErrPlannedChanges},
		{name: "no planned change distinguished returns nil", distinguish: true, plan: withoutChange, want: nil},
		{name: "planned changes not distinguished return nil", distinguish: false, plan: withChange, want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangesError(Config{DistinguishPlannedChanges: tc.distinguish}, tc.plan); !errors.Is(got, tc.want) {
				t.Errorf("plannedChangesError() = %v, want %v", got, tc.want)
			}
		})
	}
}

// notApplicableSource は、Actions が無効なリポジトリに sha_pinning_required だけを宣言し、Environment を一つ作り一つ削除する設定宣言。
const notApplicableSource = `repositories:
  - name: example/project
    actions:
      permissions:
        sha_pinning_required: true
    environments:
      - name: new
        wait_timer: 2
      - name: old
        state: absent
`

// enablesActionsSource は、Actions が無効な非公開リポジトリで Actions 許可ポリシーを宣言して Actions を有効にし、Fork Pull Request ワークフローに書き込みトークンを渡す設定宣言。
// 二つ目のリポジトリは変更予定を持たない。
const enablesActionsSource = `repositories:
  - name: example/project
    actions:
      permissions:
        allowed_actions: local_only
      fork_pr_workflows_private_repos:
        run_workflows_from_fork_pull_requests: true
        send_write_tokens_to_workflows: true
        send_secrets_and_variables: false
        require_approval_for_fork_pr_workflows: true
  - name: example/unchanged
    general:
      has_wiki: true
`

//trace:checks FR-007 FR-014 QR-002
func TestRunJSON(t *testing.T) {
	strict := jsonoutputtest.Strict(t, schemaPath, nil)
	cases := []struct {
		name       string
		source     string
		routes     func() map[string]githubtest.Response
		wantStatus string
		wantErr    error
	}{
		{
			name: "a plan that is not applicable is written as not_applicable with the not-applicable error", source: notApplicableSource, routes: notApplicableRoutes,
			wantStatus: "not_applicable", wantErr: changeplan.ErrNotApplicable,
		},
		{
			name: "a plan that can be applied is written as succeeded", source: enablesActionsSource, routes: enablesActionsRoutes,
			wantStatus: "succeeded",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newConfig := func(out io.Writer, server *githubtest.Server) Config {
				return Config{
					Token:         staticToken("test-token"),
					Configuration: configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(tc.source)}}, Name: "reco.yaml", Path: "./reco.yaml"},
					Out:           out,
					GitHubOptions: []github.Option{github.WithBaseURL(server.URL())},
				}
			}
			server := githubtest.NewServer(t, githubtest.Routes(t, tc.routes()))
			var out bytes.Buffer

			if err := RunJSON(context.Background(), newConfig(&out, server)); !errors.Is(err, tc.wantErr) {
				t.Errorf("RunJSON() error = %v, want %v", err, tc.wantErr)
			}
			var got map[string]any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("got Out %q, want one JSON value: %v", out.String(), err)
			}
			if got["status"] != tc.wantStatus {
				t.Errorf("RunJSON() wrote status %v, want %s", got["status"], tc.wantStatus)
			}
			if err := strict.Validate(got); err != nil {
				t.Errorf("the result does not conform to the schema: %v", err)
			}

			// 出力形式は、設定宣言の読み込み、対象の選択、観測の範囲と要求の並びを変えない
			defaultServer := githubtest.NewServer(t, githubtest.Routes(t, tc.routes()))
			if err := Run(context.Background(), newConfig(&bytes.Buffer{}, defaultServer)); !errors.Is(err, tc.wantErr) {
				t.Errorf("Run() error = %v, want %v", err, tc.wantErr)
			}
			if got, want := server.RequestLines(), defaultServer.RequestLines(); !slices.Equal(got, want) {
				t.Errorf("RunJSON() sent %v, want the requests of Run %v", got, want)
			}
		})
	}

	t.Run("change plan with planned changes returns ErrPlannedChanges after writing succeeded when distinguished", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, enablesActionsRoutes()))
		var out bytes.Buffer
		cfg := Config{
			Token:                     staticToken("test-token"),
			Configuration:             configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(enablesActionsSource)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:                       &out,
			GitHubOptions:             []github.Option{github.WithBaseURL(server.URL())},
			DistinguishPlannedChanges: true,
		}

		if err := RunJSON(context.Background(), cfg); !errors.Is(err, ErrPlannedChanges) {
			t.Errorf("RunJSON() error = %v, want %v", err, ErrPlannedChanges)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["status"] != "succeeded" {
			t.Errorf("got Out %q (%v), want the succeeded result", out.String(), err)
		}
	})

	t.Run("write failure is returned without ErrPlannedChanges when distinguished", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, enablesActionsRoutes()))
		cfg := Config{
			Token:                     staticToken("test-token"),
			Configuration:             configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(enablesActionsSource)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:                       failingWriter{},
			GitHubOptions:             []github.Option{github.WithBaseURL(server.URL())},
			DistinguishPlannedChanges: true,
		}

		err := RunJSON(context.Background(), cfg)
		if !errors.Is(err, errWrite) || errors.Is(err, ErrPlannedChanges) {
			t.Errorf("RunJSON() error = %v, want %v without %v", err, errWrite, ErrPlannedChanges)
		}
	})

	t.Run("plan-time observation failure is returned without writing to Out", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			repositoryRoute: {Status: http.StatusNotFound},
		}))
		var out bytes.Buffer
		cfg := Config{
			Token:         staticToken("test-token"),
			Configuration: configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:           &out,
			GitHubOptions: []github.Option{github.WithBaseURL(server.URL())},
		}

		if err := RunJSON(context.Background(), cfg); !errors.Is(err, observation.ErrNotFound) {
			t.Errorf("RunJSON() error = %v, want %v", err, observation.ErrNotFound)
		}
		if out.Len() != 0 {
			t.Errorf("got Out %q, want empty", out.String())
		}
	})
}

// notApplicableRoutes は、notApplicableSource の計画時の観測への応答を返す。old の Environment は、Variable と Secret を一つずつ持つ。
func notApplicableRoutes() map[string]githubtest.Response {
	return map[string]githubtest.Response{
		"GET /repos/example/project":                     githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		"GET /repos/example/project/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		"GET /repos/example/project/environments": githubtest.OK(githubtest.EnvironmentsBody{
			TotalCount: 1, Environments: []githubtest.EnvironmentBody{{ID: 10, Name: "old", CanAdminsBypass: true}},
		}.JSON()),
		"GET /repos/example/project/environments/old/variables": githubtest.OK(githubtest.VariablesBody{
			TotalCount: 1, Variables: []githubtest.VariableBody{{Name: "REGION", Value: "ap-northeast-1"}},
		}.JSON()),
		"GET /repos/example/project/environments/old/secrets": githubtest.OK(
			`{"total_count": 1, "secrets": [{"name": "DEPLOY_KEY", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"}]}`,
		),
	}
}

func enablesActionsRoutes() map[string]githubtest.Response {
	return map[string]githubtest.Response{
		"GET /repos/example/project":                     githubtest.OK(githubtest.RepositoryBody{ID: 1, Private: true}.JSON()),
		"GET /repos/example/project/actions/permissions": githubtest.OK(githubtest.ActionsDisabledBody),
		"GET /repos/example/project/actions/permissions/fork-pr-workflows-private-repos": githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{
			RequireApprovalForForkPullRequestWorkflows: true,
		}.JSON()),
		"GET /repos/example/unchanged": githubtest.OK(githubtest.RepositoryBody{ID: 2, HasWiki: true}.JSON()),
	}
}

func staticToken(token string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return token, nil }
}
