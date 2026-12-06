package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/setting"
)

// TestObserveFailure は、失敗応答が種類を保って呼び出し元に届き、
// エラー文言にトークン、応答本文、転送先を含めないことを確かめる。種類の判定規則は TestClassifyFailure が確かめる。
//
//trace:checks FR-003 FR-004 QR-001
func TestObserveFailure(t *testing.T) {
	const bodyMarker = "BODY-MARKER"
	var redirected atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	t.Cleanup(redirectTarget.Close)
	location := redirectTarget.URL + "/repositories/1296269"

	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{
			name: "403 with retry-after is rate limited",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, bodyMarker, http.StatusForbidden)
			},
			want: ErrRateLimited,
		},
		{
			name: "301 is redirect and is not followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusMovedPermanently)
			},
			want: ErrRedirect,
		},
		{
			name: "200 without allow_auto_merge is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"id": 1, "full_name": "owner/repo", "delete_branch_on_merge": false, "allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": true, "allow_update_branch": false, "squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES", "merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE", "has_issues": true, "has_projects": true, "has_wiki": true, "web_commit_signoff_required": false, "description": null, "homepage": null, "default_branch": "main", "archived": false, "private": false}`))
			},
			want: ErrUnexpectedResponse,
		},
		{
			// 上限を超えても JSON として正しい本文にし、上限を見ずに読めば成功してしまう形にする
			name: "200 with oversized body is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(repositoryBody + strings.Repeat(" ", maxResponseBytes)))
			},
			want: ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, tc.handler)
			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.want)
			}
			msg := err.Error()
			if !strings.Contains(msg, "owner/repo") {
				t.Errorf("error = %q, want it to name owner/repo", msg)
			}
			for _, secret := range []string{testToken, bodyMarker, location} {
				if strings.Contains(msg, secret) {
					t.Errorf("error = %q, must not contain %q", msg, secret)
				}
			}
		})
	}
	if n := redirected.Load(); n != 0 {
		t.Errorf("redirect target received %d requests, want 0", n)
	}

	t.Run("canceled context is communication failure", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(repositoryBody))
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := c.Observe(ctx, mustReference(t, "owner/repo"), ScopeOf(nil))
		if !errors.Is(err, ErrCommunicationFailure) || !errors.Is(err, context.Canceled) {
			t.Fatalf("Observe() error = %v, want %v wrapping %v", err, ErrCommunicationFailure, context.Canceled)
		}
		if strings.Contains(err.Error(), testToken) {
			t.Errorf("error = %q, must not contain the token", err)
		}
	})
}

// TestObserveAreas は、選んだ設定の領域に応じて送る要求と、観測結果への詰め方を確かめる。
// Selected actions を送らない4件は selectedActionsUnavailability の単体テストと条件が重なるが、
// 取得条件に当たるときに要求そのものを送らないことは、要求の列でしか確かめられない。
//
//trace:checks FR-004 QR-002
func TestObserveAreas(t *testing.T) {
	type request struct {
		method        string
		path          string
		contentLength int64
		header        http.Header
	}
	selectedCriteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"z/*", "a/*"}}
	cases := []struct {
		name string
		// repositoryBody は空のとき公開のリポジトリの repositoryBody を使う
		repositoryBody string
		areas          []setting.Area
		actionsBody    string
		wantPaths      []string
		wantAP         *ActionsPermissions
		wantWP         *WorkflowPermissions
		wantAA         *ActionsAccess
	}{
		{
			name:        "selected policy sends the selected actions GET after the actions permissions",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("selected"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath, selectedActionsPath},
			wantAP: &ActionsPermissions{
				Enabled:            true,
				AllowedActions:     Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: Observed(true),
				SelectedActions:    Observed(selectedCriteria),
			},
		},
		{
			name:        "all policy does not send the selected actions GET",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("all"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath},
			wantAP: &ActionsPermissions{
				Enabled:            true,
				AllowedActions:     Observed(setting.AllowedActionsAll),
				SHAPinningRequired: Observed(true),
				SelectedActions:    Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse),
			},
		},
		{
			name:        "local_only policy does not send the selected actions GET",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("local_only"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath},
			wantAP: &ActionsPermissions{
				Enabled:            true,
				AllowedActions:     Observed(setting.AllowedActionsLocalOnly),
				SHAPinningRequired: Observed(true),
				SelectedActions:    Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse),
			},
		},
		{
			name:        "disabled actions does not send the selected actions GET",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsDisabledBody,
			wantPaths:   []string{repositoryPath, actionsPermissionsPath},
			wantAP: &ActionsPermissions{
				AllowedActions:     Unavailable[setting.AllowedActionsPolicy](UnavailableActionsDisabled),
				SHAPinningRequired: Unavailable[bool](UnavailableActionsDisabled),
				SelectedActions:    Unavailable[setting.SelectedActionsCriteria](UnavailableActionsDisabled),
			},
		},
		{
			name:        "unknown policy does not send the selected actions GET and reads the next area",
			areas:       []setting.Area{setting.AreaActionsPermissions, setting.AreaWorkflowPermissions},
			actionsBody: actionsPermissionsBody("none"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath, workflowPermissionsPath},
			wantAP: &ActionsPermissions{
				Enabled:            true,
				AllowedActions:     Unavailable[setting.AllowedActionsPolicy](UnavailableUnknownValue),
				SHAPinningRequired: Observed(true),
				SelectedActions:    Unavailable[setting.SelectedActionsCriteria](UnavailableUnknownValue),
			},
			wantWP: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
		},
		{
			name:        "both areas are read in the fixed order regardless of the given order",
			areas:       []setting.Area{setting.AreaWorkflowPermissions, setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("selected"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath, selectedActionsPath, workflowPermissionsPath},
			wantAP: &ActionsPermissions{
				Enabled:            true,
				AllowedActions:     Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: Observed(true),
				SelectedActions:    Observed(selectedCriteria),
			},
			wantWP: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
		},
		{
			name:      "workflow permissions area sends the second GET after the repository",
			areas:     []setting.Area{setting.AreaWorkflowPermissions},
			wantPaths: []string{repositoryPath, workflowPermissionsPath},
			wantWP:    &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
		},
		{
			name:      "no area observes the repository only",
			wantPaths: []string{repositoryPath},
		},
		{
			name:           "private repository reads all areas in the fixed order with the actions access last",
			repositoryBody: privateRepositoryBody,
			areas:          []setting.Area{setting.AreaActionsAccess, setting.AreaWorkflowPermissions, setting.AreaActionsPermissions},
			actionsBody:    actionsPermissionsBody("all"),
			wantPaths:      []string{repositoryPath, actionsPermissionsPath, workflowPermissionsPath, actionsAccessPath},
			wantAP: &ActionsPermissions{
				Enabled:            true,
				AllowedActions:     Observed(setting.AllowedActionsAll),
				SHAPinningRequired: Observed(true),
				SelectedActions:    Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse),
			},
			wantWP: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
			wantAA: &ActionsAccess{AccessLevel: Observed(setting.AccessUser)},
		},
		{
			name:      "public repository does not send the actions access GET and is unavailable",
			areas:     []setting.Area{setting.AreaActionsAccess},
			wantPaths: []string{repositoryPath},
			wantAA:    &ActionsAccess{AccessLevel: Unavailable[setting.AccessLevel](UnavailablePublicRepository)},
		},
		{
			name:           "private repository without the actions access area does not send its GET",
			repositoryBody: privateRepositoryBody,
			wantPaths:      []string{repositoryPath},
		},
		{
			name:           "private repository with disabled actions still observes the access level",
			repositoryBody: privateRepositoryBody,
			areas:          []setting.Area{setting.AreaActionsPermissions, setting.AreaActionsAccess},
			actionsBody:    actionsDisabledBody,
			wantPaths:      []string{repositoryPath, actionsPermissionsPath, actionsAccessPath},
			wantAP: &ActionsPermissions{
				AllowedActions:     Unavailable[setting.AllowedActionsPolicy](UnavailableActionsDisabled),
				SHAPinningRequired: Unavailable[bool](UnavailableActionsDisabled),
				SelectedActions:    Unavailable[setting.SelectedActionsCriteria](UnavailableActionsDisabled),
			},
			wantAA: &ActionsAccess{AccessLevel: Observed(setting.AccessUser)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []request
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				got = append(got, request{method: r.Method, path: r.URL.Path, contentLength: r.ContentLength, header: r.Header.Clone()})
				switch r.URL.Path {
				case repositoryPath:
					body := repositoryBody
					if tc.repositoryBody != "" {
						body = tc.repositoryBody
					}
					_, _ = w.Write([]byte(body))
				case actionsPermissionsPath:
					_, _ = w.Write([]byte(tc.actionsBody))
				case selectedActionsPath:
					_, _ = w.Write([]byte(selectedActionsBody))
				case workflowPermissionsPath:
					_, _ = w.Write([]byte(workflowPermissionsBody))
				case actionsAccessPath:
					_, _ = w.Write([]byte(actionsAccessBody))
				default:
					t.Errorf("unexpected request path %q", r.URL.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			})

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil).WithAreas(tc.areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			wantGeneral := General{
				AllowAutoMerge: true, DeleteBranchOnMerge: false, AllowSquashMerge: true, AllowMergeCommit: false, AllowRebaseMerge: true, AllowUpdateBranch: false,
				SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
				MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
				HasIssues:                true, HasProjects: false, HasWiki: true, WebCommitSignoffRequired: Observed(false),
				Description: "Repository Configurator", Homepage: "", Topics: Observed([]string{"cli", "github"}),
				IsTemplate: Observed(false), HasPullRequests: Observed(true), PullRequestCreationPolicy: Observed(setting.PullRequestCreationPolicyAll),
				DefaultBranch: "main",
			}
			if observed.RepositoryID != 1296269 || !reflect.DeepEqual(observed.General, wantGeneral) {
				t.Errorf("Observe() = %+v, want ID 1296269 and General %+v", observed, wantGeneral)
			}
			if !reflect.DeepEqual(observed.ActionsPermissions, tc.wantAP) {
				t.Errorf("Observe().ActionsPermissions = %+v, want %+v", observed.ActionsPermissions, tc.wantAP)
			}
			if !reflect.DeepEqual(observed.WorkflowPermissions, tc.wantWP) {
				t.Errorf("Observe().WorkflowPermissions = %+v, want %+v", observed.WorkflowPermissions, tc.wantWP)
			}
			if !reflect.DeepEqual(observed.ActionsAccess, tc.wantAA) {
				t.Errorf("Observe().ActionsAccess = %+v, want %+v", observed.ActionsAccess, tc.wantAA)
			}
			if observed.Dependabot != nil {
				t.Errorf("Observe().Dependabot = %+v, want nil without the dependabot area", observed.Dependabot)
			}
			if observed.ForkPullRequestApproval != nil || observed.PrivateForkPullRequestWorkflows != nil || observed.Retention != nil {
				t.Errorf("Observe() = %+v, want no fork pull request settings and no retention without their areas", observed)
			}
			if observed.OIDCSubject != nil {
				t.Errorf("Observe().OIDCSubject = %+v, want nil without the oidc subject area", observed.OIDCSubject)
			}

			if len(got) != len(tc.wantPaths) {
				t.Fatalf("got %d requests %+v, want paths %v", len(got), got, tc.wantPaths)
			}
			for i, r := range got {
				if r.method != http.MethodGet || r.path != tc.wantPaths[i] {
					t.Errorf("request %d = %s %s, want GET %s", i, r.method, r.path, tc.wantPaths[i])
				}
				if r.contentLength != 0 || r.header.Get("Content-Type") != "" {
					t.Errorf("request %d has Content-Length %d and Content-Type %q, want no body", i, r.contentLength, r.header.Get("Content-Type"))
				}
				headers := map[string]string{
					"Authorization":        "Bearer " + testToken,
					"Accept":               "application/vnd.github+json",
					"X-GitHub-Api-Version": "2026-03-10",
					"User-Agent":           userAgent,
				}
				for name, value := range headers {
					if v := r.header.Get(name); v != value {
						t.Errorf("request %d header %s = %q, want %q", i, name, v, value)
					}
				}
			}
		})
	}
}

// TestObserveForkPullRequestAndRetentionOrder は、Fork Pull Request と保持期間の領域が、
// 渡した並びによらず、リポジトリ外のワークフローからのアクセスのあと、Repository Variables の前に、公開範囲に合う取得だけを送ることを確かめる。
//
//trace:checks FR-004 QR-002
func TestObserveForkPullRequestAndRetentionOrder(t *testing.T) {
	s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET " + repositoryPath:                      githubtest.OK(privateRepositoryBody),
		"GET " + actionsAccessPath:                   githubtest.OK(actionsAccessBody),
		"GET " + privateForkPullRequestWorkflowsPath: githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
		"GET " + retentionPath:                       githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
		"GET " + repositoryVariablesPath:             githubtest.OK(githubtest.VariablesBody{}.JSON()),
	}))
	c := New(testToken, WithBaseURL(s.URL()))

	_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil).WithAreas(
		setting.AreaRepositoryVariables, setting.AreaRetention, setting.AreaPrivateForkPullRequestWorkflows,
		setting.AreaForkPullRequestApproval, setting.AreaActionsAccess))
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	wantLines := []string{
		"GET " + repositoryPath, "GET " + actionsAccessPath, "GET " + privateForkPullRequestWorkflowsPath,
		"GET " + retentionPath, "GET " + repositoryVariablesPath,
	}
	if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
		t.Errorf("requests = %q, want %q", got, wantLines)
	}
}

// TestObserveEntireScope は、全体の範囲の観測が、どの設定の領域の観測結果も持つことを確かめる。
// 領域を足して Observe に読み取りを足し忘れると、その観測結果が nil のまま残る。フィールドを名前で並べると、その一覧への足し忘れを検出できないため、
// ポインタのフィールドを reflection ですべて回す。NamedBranch は設定の領域ではなく、範囲がブランチを名指したときだけ読むため除く。
// Environment Variables の領域だけは自分のフィールドを持たず、Environment ごとの Variables に入るため、Environment を1件にして名指しで確かめる。
//
//trace:checks FR-004
func TestObserveEntireScope(t *testing.T) {
	// 非公開のリポジトリにし、公開範囲で観測不能になる領域の取得を送らずに済ませる
	s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET " + repositoryPath:                          githubtest.OK(githubtest.RepositoryBody{ID: 1296269, AllowAutoMerge: true, Private: true}.JSON()),
		"GET " + actionsPermissionsPath:                  githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()),
		"GET " + workflowPermissionsPath:                 githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
		"GET " + actionsAccessPath:                       githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "none"}.JSON()),
		"GET " + privateForkPullRequestWorkflowsPath:     githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
		"GET " + retentionPath:                           githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
		"GET " + oidcSubjectPath:                         githubtest.OK(githubtest.OIDCSubjectBody{}.JSON()),
		"GET " + repositoryVariablesPath:                 githubtest.OK(githubtest.VariablesBody{}.JSON()),
		"GET " + environmentsPath:                        githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{{ID: 2, Name: "staging"}}}.JSON()),
		"GET " + environmentsPath + "/staging/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
		"GET " + vulnerabilityAlertsPath:                 {Status: http.StatusNoContent},
		"GET " + automatedSecurityFixesPath:              githubtest.OK(githubtest.AutomatedSecurityFixesBody{Enabled: true}.JSON()),
	}))
	c := New(testToken, WithBaseURL(s.URL()))

	observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), EntireScope())
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	v := reflect.ValueOf(observed)
	for i := range v.NumField() {
		field := v.Type().Field(i)
		if field.Type.Kind() != reflect.Pointer || field.Name == "NamedBranch" {
			continue
		}
		if v.Field(i).IsNil() {
			t.Errorf("Observe().%s = nil, want the observation of its area", field.Name)
		}
	}
	if observed.Environments != nil && observed.Environments.Existing[0].Variables == nil {
		t.Error("Observe().Environments.Existing[0].Variables = nil, want the observation of the environment variables area")
	}
}

// TestObserveArchivedRepository は、リポジトリの取得でアーカイブ済みと分かれば、選んだ設定の領域と名指したブランチによらず、
// ほかの要求を送らずに、対象を名指した ErrArchivedRepository で観測を打ち切ることを確かめる。
//
//trace:checks FR-004
func TestObserveArchivedRepository(t *testing.T) {
	cases := []struct {
		name  string
		scope ObservationScope
	}{
		{name: "all areas stop after the repository GET", scope: EntireScope()},
		{name: "no area stops after the repository GET", scope: ScopeOf(nil)},
		{name: "named branch other than the default branch is not read", scope: ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions).WithBranch("develop")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath: githubtest.OK(githubtest.RepositoryBody{ID: 1296269, AllowAutoMerge: true, Admin: true, Archived: true, SecretScanning: true}.JSON()),
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), tc.scope)
			if !errors.Is(err, ErrArchivedRepository) {
				t.Fatalf("observe error = %v, want %v", err, ErrArchivedRepository)
			}
			if !strings.Contains(err.Error(), "owner/repo") {
				t.Errorf("error = %q, want it to name owner/repo", err)
			}
			if want := []string{"GET " + repositoryPath}; !reflect.DeepEqual(s.RequestLines(), want) {
				t.Errorf("requests = %q, want %q", s.RequestLines(), want)
			}
		})
	}
}

// TestObserveReturnsObservationError は、観測操作の失敗が、失敗した場所によらず対象の Repository を持つ *ObservationError で返り、
// 文言と失敗の種類の判定が包む前のままであることを確かめる。
//
//trace:checks FR-003 FR-004
func TestObserveReturnsObservationError(t *testing.T) {
	cases := []struct {
		name     string
		routes   map[string]githubtest.Response
		scope    ObservationScope
		wantKind error
		wantMsg  string
	}{
		{
			name:     "repository fetch failure",
			routes:   map[string]githubtest.Response{"GET " + repositoryPath: {Status: http.StatusNotFound}},
			scope:    ScopeOf(nil),
			wantKind: ErrNotFound,
			wantMsg:  "fetch repository owner/repo: not found or not accessible (HTTP 404)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, tc.routes))
			c := New(testToken, WithBaseURL(s.URL()))

			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), tc.scope)

			var observationErr *ObservationError
			if !errors.As(err, &observationErr) {
				t.Fatalf("Observe() error = %v (%T), want *ObservationError", err, err)
			}
			if got := observationErr.Repository.String(); got != "owner/repo" {
				t.Errorf("Repository = %q, want owner/repo", got)
			}
			if !errors.Is(err, tc.wantKind) {
				t.Errorf("Observe() error = %v, want %v", err, tc.wantKind)
			}
			if err.Error() != tc.wantMsg {
				t.Errorf("Observe() error message = %q, want %q", err.Error(), tc.wantMsg)
			}
		})
	}
}

func TestObservationResult_Setting(t *testing.T) {
	// 観測結果ごとに真偽値の設定を一つだけ真にし、どの設定も観測結果を通した値の並びがほかの設定とも定数とも異なるようにする。
	// 別の設定の値や定数を返す誤りを検出するため。
	observations := []ObservationResult{
		{General: General{DeleteBranchOnMerge: true}, WorkflowPermissions: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionWrite)}},
		{General: General{AllowAutoMerge: true}, WorkflowPermissions: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionRead)}},
		// 観測不能の default_workflow_permissions は同じ理由で写す
		{WorkflowPermissions: &WorkflowPermissions{DefaultWorkflowPermissions: Unavailable[setting.PermissionLevel](UnavailableUnknownValue), CanApprovePullRequestReviews: true}},
	}
	yes, no := Observed(setting.BoolValue(true)), Observed(setting.BoolValue(false))
	write, read := Observed(setting.PermissionLevelValue(setting.PermissionWrite)), Observed(setting.PermissionLevelValue(setting.PermissionRead))
	unknown := Unavailable[setting.Value](UnavailableUnknownValue)
	cases := []struct {
		key  setting.Key
		want []SettingObservation[setting.Value]
	}{
		{key: setting.DeleteBranchOnMerge, want: []SettingObservation[setting.Value]{yes, no, no}},
		{key: setting.AllowAutoMerge, want: []SettingObservation[setting.Value]{no, yes, no}},
		{key: setting.DefaultWorkflowPermissions, want: []SettingObservation[setting.Value]{write, read, unknown}},
		{key: setting.CanApprovePullRequestReviews, want: []SettingObservation[setting.Value]{no, no, yes}},
	}
	for _, tc := range cases {
		t.Run(string(tc.key)+" returns its observed value", func(t *testing.T) {
			for i, observed := range observations {
				if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want[i]) {
					t.Errorf("observations[%d].Setting(%q) = %v, want %v", i, tc.key, got, tc.want[i])
				}
			}
		})
	}
}

func TestObservationResult_SettingOfGeneral(t *testing.T) {
	// 観測結果ごとに General の設定を一つだけ真にし、別の設定の値を返す誤りを検出する。
	observations := []ObservationResult{
		{General: General{AllowSquashMerge: true}},
		{General: General{AllowMergeCommit: true}},
		{General: General{AllowRebaseMerge: true}},
		{General: General{AllowUpdateBranch: true}},
		{General: General{HasIssues: true}},
		{General: General{HasProjects: true}},
		{General: General{HasWiki: true}},
	}
	keys := []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch, setting.HasIssues, setting.HasProjects, setting.HasWiki}
	for k, key := range keys {
		t.Run(string(key)+" returns its observed value", func(t *testing.T) {
			for i, observed := range observations {
				want := Observed(setting.BoolValue(i == k))
				if got := observed.Setting(setting.RepositorySettingUnit(key)); !reflect.DeepEqual(got, want) {
					t.Errorf("observations[%d].Setting(%q) = %v, want %v", i, key, got, want)
				}
			}
		})
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfOptionalBoolSettings(t *testing.T) {
	cases := []struct {
		name     string
		key      setting.Key
		observed General
		want     SettingObservation[setting.Value]
	}{
		{
			name: "observed web_commit_signoff_required is returned", key: setting.WebCommitSignoffRequired,
			observed: General{WebCommitSignoffRequired: Observed(true), IsTemplate: Observed(false)}, want: Observed(setting.BoolValue(true)),
		},
		{
			name: "web_commit_signoff_required not returned stays unavailable", key: setting.WebCommitSignoffRequired,
			observed: General{WebCommitSignoffRequired: Unavailable[bool](UnavailableNotReturned)}, want: Unavailable[setting.Value](UnavailableNotReturned),
		},
		{
			name: "observed is_template is returned", key: setting.IsTemplate,
			observed: General{WebCommitSignoffRequired: Observed(false), IsTemplate: Observed(true)}, want: Observed(setting.BoolValue(true)),
		},
		{
			name: "observed has_pull_requests is returned", key: setting.HasPullRequests,
			observed: General{IsTemplate: Observed(true), HasPullRequests: Observed(false)}, want: Observed(setting.BoolValue(false)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{General: tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfPullRequestCreationPolicy(t *testing.T) {
	cases := []struct {
		name     string
		observed SettingObservation[setting.PullRequestCreationPolicy]
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "observed policy is returned",
			observed: Observed(setting.PullRequestCreationPolicyCollaboratorsOnly),
			want:     Observed(setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{General: General{PullRequestCreationPolicy: tc.observed}}
			if got := observed.Setting(setting.RepositorySettingUnit(setting.PullRequestCreation)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfFreeFormSettings(t *testing.T) {
	observed := ObservationResult{General: General{Description: "reco", Homepage: ""}}
	cases := []struct {
		key  setting.Key
		want SettingObservation[setting.Value]
	}{
		{key: setting.Description, want: Observed(setting.FreeFormValue("reco"))},
		{key: setting.Homepage, want: Observed(setting.FreeFormValue(""))},
	}
	for _, tc := range cases {
		t.Run(string(tc.key)+" returns its observed free-form value", func(t *testing.T) {
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfDefaultBranch(t *testing.T) {
	observed := ObservationResult{General: General{DefaultBranch: "release/v1"}}
	want := Observed(setting.DefaultBranchValue("release/v1"))
	if got := observed.Setting(setting.RepositorySettingUnit(setting.DefaultBranch)); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting() = %v, want %v", got, want)
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfTopics(t *testing.T) {
	cases := []struct {
		name   string
		topics SettingObservation[[]string]
		want   SettingObservation[setting.Value]
	}{
		{name: "returned topics are observed in the returned order", topics: Observed([]string{"go", "cli"}), want: Observed(setting.TopicsValue([]string{"go", "cli"}))},
		{name: "topics not returned stay unavailable for the same reason", topics: Unavailable[[]string](UnavailableNotReturned), want: Unavailable[setting.Value](UnavailableNotReturned)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{General: General{Topics: tc.topics}}
			if got := observed.Setting(setting.RepositorySettingUnit(setting.Topics)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfMergeMessages(t *testing.T) {
	squash := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}
	merge := setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}
	cases := []struct {
		name     string
		observed General
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "squash_merge_commit returns the observed pair",
			observed: General{SquashMergeCommitDefault: Observed(squash), MergeCommitDefault: Observed(merge)},
			key:      setting.SquashMergeCommit,
			want:     Observed(setting.SquashMergeCommitDefaultValue(squash)),
		},
		{
			name:     "merge_commit returns the observed pair",
			observed: General{SquashMergeCommitDefault: Observed(squash), MergeCommitDefault: Observed(merge)},
			key:      setting.MergeCommit,
			want:     Observed(setting.MergeCommitDefaultValue(merge)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{General: tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestObservationResult_SettingOfDependabot(t *testing.T) {
	cases := []struct {
		name     string
		observed Dependabot
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "dependabot_alerts returns the observed enablement as a boolean",
			observed: Dependabot{Alerts: true, SecurityUpdates: Observed(setting.DependabotSecurityUpdatesDisabled)},
			key:      setting.DependabotAlerts,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "dependabot_security_updates keeps the paused state",
			observed: Dependabot{Alerts: true, SecurityUpdates: Observed(setting.DependabotSecurityUpdatesPaused)},
			key:      setting.DependabotSecurityUpdates,
			want:     Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesPaused)),
		},
		{
			name:     "dependabot_security_updates of an unknown value stays unavailable for the same reason",
			observed: Dependabot{Alerts: true, SecurityUpdates: Unavailable[setting.DependabotSecurityUpdatesState](UnavailableUnknownValue)},
			key:      setting.DependabotSecurityUpdates,
			want:     Unavailable[setting.Value](UnavailableUnknownValue),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{Dependabot: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestObservationResult_SettingOfSecretScanning(t *testing.T) {
	private := Unavailable[bool](UnavailablePrivateRepository)
	cases := []struct {
		name     string
		observed SecretScanning
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "secret_scanning returns its own observed value",
			observed: SecretScanning{Enabled: Observed(true), PushProtection: Observed(false)},
			key:      setting.SecretScanningEnabled,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "push protection returns its own observed value",
			observed: SecretScanning{Enabled: Observed(true), PushProtection: Observed(false)},
			key:      setting.RepositoryPushProtection,
			want:     Observed(setting.BoolValue(false)),
		},
		{
			name:     "secret_scanning on a private repository keeps the unavailable reason",
			observed: SecretScanning{Enabled: private, PushProtection: private},
			key:      setting.SecretScanningEnabled,
			want:     Unavailable[setting.Value](UnavailablePrivateRepository),
		},
		{
			name:     "push protection on a private repository keeps the unavailable reason",
			observed: SecretScanning{Enabled: private, PushProtection: private},
			key:      setting.RepositoryPushProtection,
			want:     Unavailable[setting.Value](UnavailablePrivateRepository),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{SecretScanning: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestObservationResult_SettingOfPrivateVulnerabilityReporting(t *testing.T) {
	cases := []struct {
		name     string
		observed PrivateVulnerabilityReporting
		want     SettingObservation[setting.Value]
	}{
		{name: "observed enablement is a boolean", observed: PrivateVulnerabilityReporting{Enabled: Observed(true)}, want: Observed(setting.BoolValue(true))},
		{
			name:     "private repository keeps the unavailable reason",
			observed: PrivateVulnerabilityReporting{Enabled: Unavailable[bool](UnavailablePrivateRepository)},
			want:     Unavailable[setting.Value](UnavailablePrivateRepository),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{PrivateVulnerabilityReporting: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(setting.PrivateVulnerabilityReportingEnabled)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestObservationResult_SettingOfCodeScanningDefaultSetup(t *testing.T) {
	configured := CodeScanningDefaultSetup{
		State:       Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   Observed([]string{"go", "actions"}),
		QuerySuite:  Observed(setting.CodeScanningQuerySuiteExtended),
		ThreatModel: Observed(setting.CodeScanningThreatModelRemoteAndLocal),
	}
	notConfigured := CodeScanningDefaultSetup{
		State:       Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   Unavailable[[]string](UnavailableDefaultSetupNotConfigured),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableDefaultSetupNotConfigured),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableDefaultSetupNotConfigured),
	}
	cases := []struct {
		name     string
		observed CodeScanningDefaultSetup
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{name: "observed state is a default setup state", observed: configured, key: setting.DefaultSetupState, want: Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))},
		{name: "observed languages keep their order", observed: configured, key: setting.DefaultSetupLanguages, want: Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
		{name: "observed query suite is a query suite", observed: configured, key: setting.DefaultSetupQuerySuite, want: Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
		{name: "observed threat model is a threat model", observed: configured, key: setting.DefaultSetupThreatModel, want: Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal))},
		{name: "languages of a not configured setup keep the unavailable reason", observed: notConfigured, key: setting.DefaultSetupLanguages, want: Unavailable[setting.Value](UnavailableDefaultSetupNotConfigured)},
		{
			name:     "private repository keeps the unavailable reason of the state",
			observed: unavailableCodeScanningDefaultSetup(UnavailablePrivateRepository),
			key:      setting.DefaultSetupState,
			want:     Unavailable[setting.Value](UnavailablePrivateRepository),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ObservationResult{CodeScanningDefaultSetup: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObservationResult_SettingOfActionsPermissions(t *testing.T) {
	// 観測値の設定グループの許可パターンは、応答の並びと重複のまま運ばれることを確かめるため、順不同で重複を含める。
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"b/*", "a/*", "b/*"}}
	cases := []struct {
		name     string
		observed ActionsPermissions
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "enabled returns true observed for enabled actions",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsAll), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse)},
			key:      setting.ActionsEnabled,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "enabled returns false observed, not unavailable, for disabled actions",
			observed: ActionsPermissions{AllowedActions: Unavailable[setting.AllowedActionsPolicy](UnavailableActionsDisabled), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableActionsDisabled)},
			key:      setting.ActionsEnabled,
			want:     Observed(setting.BoolValue(false)),
		},
		{
			name:     "allowed_actions returns the observed policy",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsLocalOnly), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse)},
			key:      setting.AllowedActions,
			want:     Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)),
		},
		{
			name:     "allowed_actions keeps the unavailable reason",
			observed: ActionsPermissions{AllowedActions: Unavailable[setting.AllowedActionsPolicy](UnavailableActionsDisabled), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableActionsDisabled)},
			key:      setting.AllowedActions,
			want:     Unavailable[setting.Value](UnavailableActionsDisabled),
		},
		{
			name:     "sha_pinning_required returns the observed value",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsAll), SHAPinningRequired: Observed(true), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse)},
			key:      setting.SHAPinningRequired,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "sha_pinning_required keeps the unavailable reason",
			observed: ActionsPermissions{AllowedActions: Unavailable[setting.AllowedActionsPolicy](UnavailableActionsDisabled), SHAPinningRequired: Unavailable[bool](UnavailableActionsDisabled), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableActionsDisabled)},
			key:      setting.SHAPinningRequired,
			want:     Unavailable[setting.Value](UnavailableActionsDisabled),
		},
		{
			name:     "selected_actions returns the observed criteria as is",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsSelected), SelectedActions: Observed(criteria)},
			key:      setting.SelectedActions,
			want:     Observed(setting.SelectedActionsCriteriaValue(criteria)),
		},
		{
			name:     "selected_actions keeps the unavailable reason",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsAll), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UnavailableNotInUse)},
			key:      setting.SelectedActions,
			want:     Unavailable[setting.Value](UnavailableNotInUse),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (ObservationResult{ActionsPermissions: &tc.observed}).Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObservationResult_SettingOfActionsAccess(t *testing.T) {
	cases := []struct {
		name     string
		observed ActionsAccess
		want     SettingObservation[setting.Value]
	}{
		{name: "access_level returns the observed level", observed: ActionsAccess{AccessLevel: Observed(setting.AccessUser)}, want: Observed(setting.AccessLevelValue(setting.AccessUser))},
		{name: "access_level keeps the unavailable reason", observed: ActionsAccess{AccessLevel: Unavailable[setting.AccessLevel](UnavailablePublicRepository)}, want: Unavailable[setting.Value](UnavailablePublicRepository)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (ObservationResult{ActionsAccess: &tc.observed}).Setting(setting.RepositorySettingUnit(setting.ActionsAccessLevel)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", setting.ActionsAccessLevel, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObservationResult_SettingOfForkPullRequestApproval(t *testing.T) {
	cases := []struct {
		name     string
		observed ForkPullRequestApproval
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "approval_policy returns the observed policy",
			observed: ForkPullRequestApproval{ApprovalPolicy: Observed(setting.ForkPullRequestApprovalFirstTimeContributors)},
			want:     Observed(setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
		},
		{
			name:     "approval_policy keeps the unavailable reason",
			observed: ForkPullRequestApproval{ApprovalPolicy: Unavailable[setting.ForkPullRequestApprovalPolicy](UnavailablePrivateRepository)},
			want:     Unavailable[setting.Value](UnavailablePrivateRepository),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (ObservationResult{ForkPullRequestApproval: &tc.observed}).Setting(setting.RepositorySettingUnit(setting.ForkPullRequestApproval)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", setting.ForkPullRequestApproval, got, tc.want)
			}
		})
	}
}

// TestObservationResult_SettingOfRetentionDays は、保持日数の観測値を、上限と取り違えずに返すことを確かめる。
//
//trace:checks FR-004 QR-002
func TestObservationResult_SettingOfRetentionDays(t *testing.T) {
	got := (ObservationResult{Retention: &Retention{Days: 30, MaximumAllowedDays: 400}}).Setting(setting.RepositorySettingUnit(setting.RetentionDays))
	if want := Observed(setting.RetentionDaysValue(30)); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%q) = %+v, want %+v", setting.RetentionDays, got, want)
	}
}

//trace:checks FR-004 QR-002
func TestObservationResult_SettingOfPrivateForkPullRequestWorkflows(t *testing.T) {
	conditions := setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}
	cases := []struct {
		name     string
		observed PrivateForkPullRequestWorkflows
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "conditions return the observed four items",
			observed: PrivateForkPullRequestWorkflows{Conditions: Observed(conditions)},
			want:     Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(conditions)),
		},
		{
			name:     "conditions keep the unavailable reason",
			observed: PrivateForkPullRequestWorkflows{Conditions: Unavailable[setting.PrivateForkPullRequestWorkflowConditions](UnavailablePublicRepository)},
			want:     Unavailable[setting.Value](UnavailablePublicRepository),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (ObservationResult{PrivateForkPullRequestWorkflows: &tc.observed}).Setting(setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", setting.PrivateForkPullRequestWorkflows, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestObservationResult_SettingOfEnvironmentDeploymentBranchPolicy(t *testing.T) {
	// 別の Environment の方式を返す誤りと、宣言の名前を綴りのまま比べる誤りを検出するため、
	// 方式の異なる二つを並べ、ASCII の大小が違う宣言の名前で引く。
	patterns := []setting.DeploymentPattern{{Type: setting.DeploymentPatternBranch, Name: "main"}, {Type: setting.DeploymentPatternTag, Name: "v*"}}
	selected := setting.SelectedDeploymentBranchPolicy(patterns)
	readPatterns := Observed(DeploymentPatterns{Existing: patterns})
	observed := ObservationResult{Environments: &Environments{Existing: []Environment{
		{ID: 1, Name: "staging", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
		{ID: 2, Name: "Production", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &readPatterns, Protection: unprotectedEnvironment()},
	}}}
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
			name: "absent environment returns UnavailableEnvironmentAbsent",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](UnavailableEnvironmentAbsent),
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
func TestObservationResult_SettingOfEnvironmentReviewerSet(t *testing.T) {
	reviewers := []setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}}
	observed := ObservationResult{Environments: &Environments{Existing: []Environment{
		{ID: 1, Name: "staging", Protection: EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))}},
		{ID: 2, Name: "Production", Protection: EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOf(reviewers))}},
	}}}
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
			name: "absent environment returns UnavailableEnvironmentAbsent",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](UnavailableEnvironmentAbsent),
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

// 一つの Key をほかのメソッドへ届ける取り違えを検出するため、自己承認の禁止、待機時間、管理者による迂回の値が互いに異なる二つの Environment を並べ、
// ASCII の大小が違う宣言の名前で引く。
//
//trace:checks FR-004
func TestObservationResult_SettingOfPreventSelfReviewWaitTimerAndAdminBypass(t *testing.T) {
	observed := ObservationResult{Environments: &Environments{Existing: []Environment{
		{ID: 1, Name: "staging", Protection: EnvironmentProtection{WaitTimer: Observed(5), ReviewerSet: Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: Observed(false), AdminBypass: true}},
		{ID: 2, Name: "Production", Protection: EnvironmentProtection{
			WaitTimer: Observed(30), ReviewerSet: Observed(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), PreventSelfReview: Observed(true), AdminBypass: false,
		}},
	}}}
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
			name: "prevent_self_review of an absent environment returns UnavailableEnvironmentAbsent",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](UnavailableEnvironmentAbsent),
		},
		{
			name: "wait_timer of a declared name differing in ASCII case returns that environment's minutes",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "production")),
			want: Observed(setting.WaitTimerValue(30)),
		},
		{
			name: "wait_timer of an absent environment returns UnavailableEnvironmentAbsent",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](UnavailableEnvironmentAbsent),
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
func TestObservationResult_SettingOfRepositoryVariable(t *testing.T) {
	observed := ObservationResult{RepositoryVariables: &Variables{Existing: []Variable{{Name: "GO_VERSION", Value: "1.27"}}}}
	unit := setting.RepositoryVariableUnit(mustVariableName(t, "GO_VERSION"))
	if got, want := observed.Setting(unit), Observed(setting.VariableValue("1.27")); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%v) = %+v, want %+v", unit.String(), got, want)
	}
}

// 同じ名前の Repository Variable を引く誤りと、Environment の名前を使わずに最初の Environment を引く誤りを検出するため、
// 同じ名前で値の異なる変数を、Repository と二つの Environment に置く。
//
//trace:checks FR-004
func TestObservationResult_SettingOfEnvironmentVariable(t *testing.T) {
	observed := ObservationResult{
		RepositoryVariables: &Variables{Existing: []Variable{{Name: "REGION", Value: "repository"}}},
		Environments: &Environments{Existing: []Environment{
			{ID: 1, Name: "staging", Variables: &Variables{Existing: []Variable{{Name: "REGION", Value: "staging"}}}},
			{ID: 2, Name: "production", Variables: &Variables{Existing: []Variable{{Name: "REGION", Value: "production"}}}},
		}},
	}
	unit := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "production"), mustVariableName(t, "REGION"))
	if got, want := observed.Setting(unit), Observed(setting.VariableValue("production")); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%v) = %+v, want %+v", unit.String(), got, want)
	}
}

// Environment の名前を使わずに最初の Environment を引く誤りを検出するため、別の名前の Environment を先に置く。
//
//trace:checks FR-004
func TestObservationResult_SettingOfEnvironmentResource(t *testing.T) {
	observed := ObservationResult{Environments: &Environments{Existing: []Environment{{ID: 1, Name: "staging"}, {ID: 2, Name: "Production"}}}}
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
func TestObservationResult_SettingOfRulesetResource(t *testing.T) {
	observed := ObservationResult{Rulesets: &Rulesets{Existing: Observed([]Ruleset{
		InterpretedRuleset(1, "release", setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementDisabled}),
		InterpretedRuleset(2, "Protect", interpretedRulesetValue()),
	})}}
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

func TestObservationResult_SettingOfUnknownSettingPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Setting() did not panic for an unknown setting")
		}
	}()
	_ = ObservationResult{}.Setting(setting.RepositorySettingUnit("general.unknown"))
}

// TestObservationResult_SettingOfOIDCSubject は、観測した3項目を落とさずに値にし、観測不能を同じ理由のまま返し、
// immutable を持たない観測値を不変条件の破れとして止めることを確かめる。
//
//trace:checks FR-004 QR-002
func TestObservationResult_SettingOfOIDCSubject(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.OIDCSubject)
	t.Run("observation keeps all three items", func(t *testing.T) {
		customization := setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: new(true)}
		got := (ObservationResult{OIDCSubject: &OIDCSubject{Customization: Observed(customization)}}).Setting(unit)
		if want := Observed(setting.OIDCSubjectCustomizationValue(customization)); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(%q) = %+v, want %+v", setting.OIDCSubject, got, want)
		}
	})
	t.Run("not returned stays unavailable for the same reason", func(t *testing.T) {
		got := (ObservationResult{OIDCSubject: &OIDCSubject{Customization: Unavailable[setting.OIDCSubjectCustomization](UnavailableNotReturned)}}).Setting(unit)
		if want := Unavailable[setting.Value](UnavailableNotReturned); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(%q) = %+v, want %+v", setting.OIDCSubject, got, want)
		}
	})
	t.Run("observation without immutable panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("Setting() did not panic for an observation without use_immutable_subject")
			}
		}()
		_ = (ObservationResult{OIDCSubject: &OIDCSubject{Customization: Observed(setting.OIDCSubjectCustomization{UseDefault: true})}}).Setting(unit)
	})
}
