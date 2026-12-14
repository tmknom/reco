package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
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
			want: observation.ErrRateLimited,
		},
		{
			name: "301 is redirect and is not followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusMovedPermanently)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "200 without allow_auto_merge is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"id": 1, "full_name": "owner/repo", "delete_branch_on_merge": false, "allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": true, "allow_update_branch": false, "squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES", "merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE", "has_issues": true, "has_projects": true, "has_wiki": true, "web_commit_signoff_required": false, "description": null, "homepage": null, "default_branch": "main", "archived": false, "private": false}`))
			},
			want: observation.ErrUnexpectedResponse,
		},
		{
			// 上限を超えても JSON として正しい本文にし、上限を見ずに読めば成功してしまう形にする
			name: "200 with oversized body is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(repositoryBody + strings.Repeat(" ", maxResponseBytes)))
			},
			want: observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, tc.handler)
			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil))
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
		_, err := c.Observe(ctx, mustReference(t, "owner/repo"), observation.ScopeOf(nil))
		if !errors.Is(err, observation.ErrCommunicationFailure) || !errors.Is(err, context.Canceled) {
			t.Fatalf("Observe() error = %v, want %v wrapping %v", err, observation.ErrCommunicationFailure, context.Canceled)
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
		// wantAP、wantWP、wantAA は、それぞれの設定の領域の観測値。nil はその領域を読まないこと。
		wantAP settingRecorder
		wantWP settingRecorder
		wantAA settingRecorder
	}{
		{
			name:        "selected policy sends the selected actions GET after the actions permissions",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("selected"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath, selectedActionsPath},
			wantAP: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Observed(selectedCriteria),
			},
		},
		{
			name:        "all policy does not send the selected actions GET",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("all"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath},
			wantAP: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsAll),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
		},
		{
			name:        "local_only policy does not send the selected actions GET",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("local_only"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath},
			wantAP: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsLocalOnly),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
		},
		{
			name:        "disabled actions does not send the selected actions GET",
			areas:       []setting.Area{setting.AreaActionsPermissions},
			actionsBody: actionsDisabledBody,
			wantPaths:   []string{repositoryPath, actionsPermissionsPath},
			wantAP: actionsPermissions{
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
				SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.ActionsEnabled)),
			},
		},
		{
			name:        "unknown policy does not send the selected actions GET and reads the next area",
			areas:       []setting.Area{setting.AreaActionsPermissions, setting.AreaWorkflowPermissions},
			actionsBody: actionsPermissionsBody("none"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath, workflowPermissionsPath},
			wantAP: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableUnknownValue),
			},
			wantWP: workflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
		},
		{
			name:        "both areas are read in the fixed order regardless of the given order",
			areas:       []setting.Area{setting.AreaWorkflowPermissions, setting.AreaActionsPermissions},
			actionsBody: actionsPermissionsBody("selected"),
			wantPaths:   []string{repositoryPath, actionsPermissionsPath, selectedActionsPath, workflowPermissionsPath},
			wantAP: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Observed(selectedCriteria),
			},
			wantWP: workflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
		},
		{
			name:      "workflow permissions area sends the second GET after the repository",
			areas:     []setting.Area{setting.AreaWorkflowPermissions},
			wantPaths: []string{repositoryPath, workflowPermissionsPath},
			wantWP:    workflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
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
			wantAP: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsAll),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			wantWP: workflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
			wantAA: actionsAccess{AccessLevel: observation.Observed(setting.AccessUser)},
		},
		{
			name:      "public repository does not send the actions access GET and is unavailable",
			areas:     []setting.Area{setting.AreaActionsAccess},
			wantPaths: []string{repositoryPath},
			wantAA:    actionsAccess{AccessLevel: observation.Unavailable[setting.AccessLevel](observation.RepositoryVisibility(repository.VisibilityPublic))},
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
			wantAP: actionsPermissions{
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
				SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.ActionsEnabled)),
			},
			wantAA: actionsAccess{AccessLevel: observation.Observed(setting.AccessUser)},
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

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(tc.areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			wantGeneral := general{
				AllowAutoMerge: true, DeleteBranchOnMerge: false, AllowSquashMerge: true, AllowMergeCommit: false, AllowRebaseMerge: true, AllowUpdateBranch: false,
				SquashMergeCommitDefault: observation.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
				MergeCommitDefault:       observation.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
				HasIssues:                true, HasProjects: false, HasWiki: true, WebCommitSignoffRequired: observation.Observed(false),
				Description: "Repository Configurator", Homepage: "", Topics: observation.Observed([]string{"cli", "github"}),
				IsTemplate: observation.Observed(false), HasPullRequests: observation.Observed(true), PullRequestCreationPolicy: observation.Observed(setting.PullRequestCreationPolicyAll),
				DefaultBranch: "main",
			}
			if got, want := settingsOfArea(observed, setting.AreaGeneral), recordedSettings(setting.AreaGeneral, wantGeneral); observed.RepositoryID() != 1296269 || !reflect.DeepEqual(got, want) {
				t.Errorf("Observe() = ID %d and General %+v, want ID 1296269 and General %+v", observed.RepositoryID(), got, want)
			}
			areas := map[setting.Area]settingRecorder{
				setting.AreaActionsPermissions:  tc.wantAP,
				setting.AreaWorkflowPermissions: tc.wantWP,
				setting.AreaActionsAccess:       tc.wantAA,
				// 次の領域は、どのケースでも読まない
				setting.AreaDependabot:                      nil,
				setting.AreaForkPullRequestApproval:         nil,
				setting.AreaPrivateForkPullRequestWorkflows: nil,
				setting.AreaRetention:                       nil,
				setting.AreaOIDCSubject:                     nil,
			}
			for area, want := range areas {
				if want == nil {
					if observed.Covers(observation.ScopeOf(nil).WithAreas(area)) {
						t.Errorf("Observe() read %v, want it not read without the area", area)
					}
					continue
				}
				if got, want := settingsOfArea(observed, area), recordedSettings(area, want); !reflect.DeepEqual(got, want) {
					t.Errorf("Observe() %v = %+v, want %+v", area, got, want)
				}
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

	_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(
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
// 領域を足して Observe に読み取りを足し忘れると、ResultBuilder.Build が範囲にある設定の欠けで止まる。
// Environment Variables の領域は Environment ごとの変数に入るため、Environment を1件にして名指しで確かめる。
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

	observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.EntireScope())
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	if !observed.Covers(observation.EntireScope()) {
		t.Error("Observe() does not cover the entire scope")
	}
	if got := observed.Environments().Existing[0].Variables(); !reflect.DeepEqual(got, observation.Variables{Existing: []observation.Variable{}}) {
		t.Errorf("Observe().Environments().Existing[0].Variables() = %+v, want the empty list of the environment variables area", got)
	}
}

// TestObserveArchivedRepository は、リポジトリの取得でアーカイブ済みと分かれば、選んだ設定の領域と名指したブランチによらず、
// ほかの要求を送らずに、対象を名指した observation.ErrArchivedRepository で観測を打ち切ることを確かめる。
//
//trace:checks FR-004
func TestObserveArchivedRepository(t *testing.T) {
	cases := []struct {
		name  string
		scope observation.Scope
	}{
		{name: "all areas stop after the repository GET", scope: observation.EntireScope()},
		{name: "no area stops after the repository GET", scope: observation.ScopeOf(nil)},
		{name: "named branch other than the default branch is not read", scope: observation.ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions).WithBranch("develop")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath: githubtest.OK(githubtest.RepositoryBody{ID: 1296269, AllowAutoMerge: true, Admin: true, Archived: true, SecretScanning: true}.JSON()),
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), tc.scope)
			if !errors.Is(err, observation.ErrArchivedRepository) {
				t.Fatalf("observe error = %v, want %v", err, observation.ErrArchivedRepository)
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

// TestObserveReturnsFailure は、観測操作の失敗が、失敗した場所によらず対象の Repository を持つ *observation.Failure で返り、
// 文言と失敗の種類の判定が包む前のままであることを確かめる。
//
//trace:checks FR-003 FR-004
func TestObserveReturnsFailure(t *testing.T) {
	cases := []struct {
		name     string
		routes   map[string]githubtest.Response
		scope    observation.Scope
		wantKind error
		wantMsg  string
		// wantNextStep と absentNextStep は、文言の末尾の次にすることと、付かない次にすること。
		wantNextStep   string
		absentNextStep string
	}{
		{
			name:           "repository fetch failure says to check the name and the account",
			routes:         map[string]githubtest.Response{"GET " + repositoryPath: {Status: http.StatusNotFound}},
			scope:          observation.ScopeOf(nil),
			wantKind:       observation.ErrNotFound,
			wantMsg:        "fetch repository owner/repo: not found or not accessible (HTTP 404): ",
			wantNextStep:   repositoryNotFoundNextStep,
			absentNextStep: permissionNextStep,
		},
		{
			// リポジトリを読めたあとの 404 は名前の綴りでは起きないため、綴りの案内を付けない
			name: "not found after the repository fetch says only that permissions may be insufficient",
			routes: map[string]githubtest.Response{
				"GET " + repositoryPath:          githubtest.OK(repositoryBody),
				"GET " + workflowPermissionsPath: {Status: http.StatusNotFound},
			},
			scope:          observation.ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions),
			wantKind:       observation.ErrNotFound,
			wantMsg:        "fetch workflow permissions owner/repo: not found or not accessible (HTTP 404): ",
			wantNextStep:   permissionNextStep,
			absentNextStep: repositoryNotFoundNextStep,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, tc.routes))
			c := New(testToken, WithBaseURL(s.URL()))

			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), tc.scope)

			var observationErr *observation.Failure
			if !errors.As(err, &observationErr) {
				t.Fatalf("Observe() error = %v (%T), want *observation.Failure", err, err)
			}
			if got := observationErr.Repository.String(); got != "owner/repo" {
				t.Errorf("Repository = %q, want owner/repo", got)
			}
			if !errors.Is(err, tc.wantKind) {
				t.Errorf("Observe() error = %v, want %v", err, tc.wantKind)
			}
			if !strings.HasPrefix(err.Error(), tc.wantMsg) {
				t.Errorf("Observe() error message = %q, want it to start with %q", err.Error(), tc.wantMsg)
			}
			if !strings.HasSuffix(err.Error(), tc.wantNextStep) || strings.Contains(err.Error(), tc.absentNextStep) {
				t.Errorf("Observe() error message = %q, want it to end with %q and not to contain %q", err.Error(), tc.wantNextStep, tc.absentNextStep)
			}
		})
	}
}

// TestObserve_Environments は、観測の範囲が個別パターンと変数の両方の読み取りに効き、範囲の外の Environment を読まないまま残すつなぎ目を確かめる。
//
//trace:checks FR-004 QR-002
func TestObserve_Environments(t *testing.T) {
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	noPatterns := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON())
	noVariables := githubtest.OK(githubtest.VariablesBody{}.JSON())
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }
	variablesPath := func(name string) string { return environmentsPath + "/" + name + "/variables" }
	list := func(environments ...githubtest.EnvironmentBody) githubtest.Response {
		return githubtest.OK(githubtest.EnvironmentsBody{TotalCount: len(environments), Environments: environments}.JSON())
	}

	cases := []struct {
		name  string
		names []string
		areas []setting.Area
		// routes は、送ってよい要求の応答。名指さない Environment の応答も置き、送れば要求の並びの比較で検出する。
		routes       map[string]githubtest.Response
		wantRequests []string
		// wantUnread は、個別パターンと変数のどちらも読まなかったはずの Environment の名前。
		wantUnread []string
	}{
		{
			name:  "deployment patterns are read only for the named selected environment of the same name",
			names: []string{"staging", "qa"},
			areas: []setting.Area{setting.AreaEnvironments},
			routes: map[string]githubtest.Response{
				environmentsPath: list(
					githubtest.EnvironmentBody{ID: 1, Name: "other", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 2, Name: "Staging", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 3, Name: "qa"},
				),
				policiesPath("other"):   noPatterns,
				policiesPath("Staging"): noPatterns,
			},
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("Staging") + firstPage},
			wantUnread:   []string{"other"},
		},
		{
			name:  "an unnamed environment named dot does not fail the observation",
			names: []string{"production"},
			areas: []setting.Area{setting.AreaEnvironments, setting.AreaEnvironmentVariables},
			routes: map[string]githubtest.Response{
				environmentsPath: list(
					githubtest.EnvironmentBody{ID: 1, Name: ".", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 2, Name: "production", DeploymentBranchPolicy: selected},
				),
				policiesPath("production"):  noPatterns,
				variablesPath("production"): noVariables,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage,
				policiesPath("production") + firstPage, variablesPath("production") + variablesFirstPage,
			},
			wantUnread: []string{"."},
		},
		{
			name:  "variables are read only from the named environments after the patterns in the list order",
			names: []string{"staging", "production"},
			areas: []setting.Area{setting.AreaEnvironmentVariables},
			routes: map[string]githubtest.Response{
				environmentsPath: list(
					githubtest.EnvironmentBody{ID: 1, Name: "production", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 2, Name: "other"},
					githubtest.EnvironmentBody{ID: 3, Name: "staging"},
				),
				policiesPath("production"):  noPatterns,
				variablesPath("production"): noVariables,
				variablesPath("other"):      noVariables,
				variablesPath("staging"):    noVariables,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage, policiesPath("production") + firstPage,
				variablesPath("production") + variablesFirstPage, variablesPath("staging") + variablesFirstPage,
			},
			wantUnread: []string{"other"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)
			var units []setting.Unit
			for _, name := range tc.names {
				units = append(units, setting.EnvironmentUnit(mustEnvironmentName(t, name)))
			}

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(units).WithAreas(tc.areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
			for _, e := range observed.Environments().Existing {
				if !slices.Contains(tc.wantUnread, e.Name) {
					continue
				}
				// 方式が selected でない Environment は個別パターンを持たないため、変数だけを確かめる
				if e.SelectsDeploymentPatterns() {
					assertPanics(t, func() { e.DeploymentBranchPolicy() })
				}
				assertPanics(t, func() { e.Variables() })
			}
		})
	}
}

// TestObserve_Rulesets は、範囲にある Ruleset にだけ詳細を読み、ほかの Ruleset を値を読まないまま一覧に残すつなぎ目を確かめる。
//
//trace:checks FR-004
func TestObserve_Rulesets(t *testing.T) {
	detail := func(id int64, name string) githubtest.Response {
		b := githubtest.RulesetBody{ID: id, Name: name, Target: "branch", Enforcement: "active", Rules: []string{githubtest.DeletionRuleBody}}
		return githubtest.OK(b.JSON())
	}
	list := func(summaries ...githubtest.RulesetSummaryBody) githubtest.Response {
		return githubtest.OK(githubtest.RulesetsBody(summaries).JSON())
	}
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	noPatterns := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON())
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }

	cases := []struct {
		name string
		// units は、範囲を作る管理の単位。
		units func(t *testing.T) []setting.Unit
		areas []setting.Area
		// routes は、送ってよい要求の応答。名指さない Ruleset の詳細も置き、送れば要求の並びの比較で検出する。
		routes       map[string]githubtest.Response
		wantRequests []string
		wantRulesets []observation.Ruleset
	}{
		{
			name: "details are read only for the named ruleset of the same name, not for a name whose identity cannot be determined",
			units: func(t *testing.T) []setting.Unit {
				return []setting.Unit{setting.RulesetUnit(mustRulesetName(t, "release")), setting.RulesetUnit(mustRulesetName(t, "protect"))}
			},
			areas: []setting.Area{setting.AreaRulesets},
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "other"}, githubtest.RulesetSummaryBody{ID: 2, Name: "Protect"}, githubtest.RulesetSummaryBody{ID: 3, Name: "Releasé"}),
				rulesetsPath + "/1": detail(1, "other"),
				rulesetsPath + "/2": detail(2, "Protect"),
				rulesetsPath + "/3": detail(3, "Releasé"),
			},
			wantRequests: []string{repositoryPath + "?", rulesetsList, rulesetsPath + "/2?"},
			wantRulesets: []observation.Ruleset{observation.UnreadRuleset(1, "other"), observation.InterpretedRuleset(2, "Protect", interpretedRulesetValue()), observation.UnreadRuleset(3, "Releasé")},
		},
		{
			name:  "no named ruleset reads only the list",
			units: func(*testing.T) []setting.Unit { return nil },
			areas: []setting.Area{setting.AreaRulesets},
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "protect"}),
				rulesetsPath + "/1": detail(1, "protect"),
			},
			wantRequests: []string{repositoryPath + "?", rulesetsList},
			wantRulesets: []observation.Ruleset{observation.UnreadRuleset(1, "protect")},
		},
		{
			name: "environment names and ruleset names limit only their own kind",
			units: func(t *testing.T) []setting.Unit {
				return []setting.Unit{setting.EnvironmentUnit(mustEnvironmentName(t, "production")), setting.RulesetUnit(mustRulesetName(t, "protect"))}
			},
			areas: []setting.Area{setting.AreaEnvironments, setting.AreaRulesets},
			routes: map[string]githubtest.Response{
				environmentsPath: githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
					{ID: 1, Name: "production", DeploymentBranchPolicy: selected},
					{ID: 2, Name: "protect", DeploymentBranchPolicy: selected},
				}}.JSON()),
				policiesPath("production"): noPatterns,
				policiesPath("protect"):    noPatterns,
				rulesetsPath:               list(githubtest.RulesetSummaryBody{ID: 1, Name: "production"}, githubtest.RulesetSummaryBody{ID: 2, Name: "protect"}),
				rulesetsPath + "/1":        detail(1, "production"),
				rulesetsPath + "/2":        detail(2, "protect"),
			},
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("production") + firstPage, rulesetsList, rulesetsPath + "/2?"},
			wantRulesets: []observation.Ruleset{observation.UnreadRuleset(1, "production"), observation.InterpretedRuleset(2, "protect", interpretedRulesetValue())},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(tc.units(t)).WithAreas(tc.areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
			if got, want := observed.Rulesets(), (observation.Rulesets{Existing: observation.Observed(tc.wantRulesets)}); !reflect.DeepEqual(got, want) {
				t.Errorf("Rulesets() = %+v, want %+v", got, want)
			}
		})
	}
}

// TestObserve_EnvironmentDeletionLosses は、削除で失われるものまで読む範囲の Environment にだけ、
// 個別パターンのあとに変数と Secret を読み、変数を二度読まないつなぎ目を確かめる。
//
//trace:checks FR-004 INV-001
func TestObserve_EnvironmentDeletionLosses(t *testing.T) {
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	noPatterns := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON())
	noVariables := githubtest.OK(githubtest.VariablesBody{}.JSON())
	noSecrets := githubtest.OK(environmentSecretsBody(0))
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }
	variablesPath := func(name string) string { return environmentsPath + "/" + name + "/variables" }
	secretsPath := func(name string) string { return environmentsPath + "/" + name + "/secrets" }
	list := func(environments ...githubtest.EnvironmentBody) githubtest.Response {
		return githubtest.OK(githubtest.EnvironmentsBody{TotalCount: len(environments), Environments: environments}.JSON())
	}
	twoEnvironments := list(githubtest.EnvironmentBody{ID: 1, Name: "Legacy", DeploymentBranchPolicy: selected}, githubtest.EnvironmentBody{ID: 2, Name: "staging"})

	cases := []struct {
		name string
		// environments は Environment そのものの管理の単位で名指す名前で、readForDeletionLoss は削除で失われるものまで読む名前。
		environments        []string
		readForDeletionLoss []string
		areas               []setting.Area
		// routes は、送ってよい要求の応答。範囲の外の Environment の応答も置き、送れば要求の並びの比較で検出する。
		routes       map[string]githubtest.Response
		wantRequests []string
		// wantRead は、変数と Secret の両方を読んだはずの Environment の名前。ほかの Environment は Secret を読んでいないはずである。
		wantRead []string
	}{
		{
			// legacy を管理の単位で名指さず、削除で失われるものまで読む範囲から個別パターンも読むことを確かめる
			name:                "variables and secrets of the environment read for deletion follow its deployment patterns",
			environments:        []string{"staging"},
			readForDeletionLoss: []string{"legacy"},
			areas:               []setting.Area{setting.AreaEnvironments},
			routes: map[string]githubtest.Response{
				environmentsPath:         twoEnvironments,
				policiesPath("Legacy"):   noPatterns,
				variablesPath("Legacy"):  noVariables,
				secretsPath("Legacy"):    noSecrets,
				variablesPath("staging"): noVariables,
				secretsPath("staging"):   noSecrets,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage, policiesPath("Legacy") + firstPage,
				variablesPath("Legacy") + variablesFirstPage, secretsPath("Legacy") + firstPage,
			},
			wantRead: []string{"Legacy"},
		},
		{
			name:                "an environment read for deletion that is not in the list gets no request",
			readForDeletionLoss: []string{"legacy"},
			areas:               []setting.Area{setting.AreaEnvironments},
			routes: map[string]githubtest.Response{
				environmentsPath:         list(githubtest.EnvironmentBody{ID: 2, Name: "staging"}),
				variablesPath("staging"): noVariables,
				secretsPath("staging"):   noSecrets,
			},
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			name:                "variables already read for the environment variables area are not read again",
			environments:        []string{"staging"},
			readForDeletionLoss: []string{"legacy"},
			areas:               []setting.Area{setting.AreaEnvironments, setting.AreaEnvironmentVariables},
			routes: map[string]githubtest.Response{
				environmentsPath:         twoEnvironments,
				policiesPath("Legacy"):   noPatterns,
				variablesPath("Legacy"):  noVariables,
				variablesPath("staging"): noVariables,
				secretsPath("Legacy"):    noSecrets,
				secretsPath("staging"):   noSecrets,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage, policiesPath("Legacy") + firstPage,
				variablesPath("Legacy") + variablesFirstPage, variablesPath("staging") + variablesFirstPage,
				secretsPath("Legacy") + firstPage,
			},
			wantRead: []string{"Legacy"},
		},
		{
			name:                "no area of environments reads no secrets",
			readForDeletionLoss: []string{"legacy"},
			areas:               nil,
			routes:              map[string]githubtest.Response{},
			wantRequests:        []string{repositoryPath + "?"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)
			var units []setting.Unit
			for _, name := range tc.environments {
				units = append(units, setting.EnvironmentUnit(mustEnvironmentName(t, name)))
			}
			var readForDeletionLoss []setting.EnvironmentName
			for _, name := range tc.readForDeletionLoss {
				readForDeletionLoss = append(readForDeletionLoss, mustEnvironmentName(t, name))
			}
			scope := observation.ScopeOf(units).WithEnvironmentDeletionLosses(readForDeletionLoss...).WithAreas(tc.areas...)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scope)
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
			if !observed.Covers(observation.ScopeOf(nil).WithAreas(setting.AreaEnvironments)) {
				return
			}
			for _, e := range observed.Environments().Existing {
				if !slices.Contains(tc.wantRead, e.Name) {
					assertPanics(t, func() { e.Secrets() })
					continue
				}
				if got := e.Variables(); !reflect.DeepEqual(got, observation.Variables{Existing: []observation.Variable{}}) {
					t.Errorf("environment %q variables = %+v, want the empty list read", e.Name, got)
				}
				if got := e.Secrets(); !reflect.DeepEqual(got, observation.EnvironmentSecrets{Existing: []observation.EnvironmentSecret{}}) {
					t.Errorf("environment %q secrets = %+v, want no secrets read", e.Name, got)
				}
			}
		})
	}
}

// TestObserve_EnvironmentDeletionFailure は、削除で失われるものの読み取りの失敗が観測の失敗になり、
// どの読み取りかを示すことを確かめる。
//
//trace:checks FR-003 FR-004
func TestObserve_EnvironmentDeletionFailure(t *testing.T) {
	environments := githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{{ID: 1, Name: "legacy"}}}.JSON())
	cases := []struct {
		name     string
		routes   map[string]githubtest.Response
		wantErr  error
		contains string
	}{
		{
			name: "404 of the secrets is not found naming the environment",
			routes: map[string]githubtest.Response{
				environmentsPath + "/legacy/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
				environmentsPath + "/legacy/secrets":   {Status: http.StatusNotFound},
			},
			wantErr:  observation.ErrNotFound,
			contains: `fetch environments owner/repo: secrets of environment "legacy"`,
		},
		{
			name: "403 of the variables is forbidden naming the environment and reads no secrets",
			routes: map[string]githubtest.Response{
				environmentsPath + "/legacy/variables": {Status: http.StatusForbidden},
			},
			wantErr:  observation.ErrForbidden,
			contains: `fetch environments owner/repo: variables of environment "legacy"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			tc.routes[environmentsPath] = environments
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)
			scope := observation.ScopeOf(nil).WithEnvironmentDeletionLosses(mustEnvironmentName(t, "legacy")).WithAreas(setting.AreaEnvironments)

			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scope)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.contains) {
				t.Errorf("Observe() error = %q, want it to contain %q", err, tc.contains)
			}
		})
	}
}
