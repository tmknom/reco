package githubtest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 期待値は、GitHub API 仕様が、個人アカウントが所有する GitHub Free のリポジトリで、Admin ロールのトークンに返すと記録する応答である。
func TestFake_Read(t *testing.T) {
	cases := []struct {
		name        string
		path        string
		public      Response
		private     Response
		publicOnly  bool
		privateOnly bool
	}{
		{
			// GitHub リポジトリ API 仕様 3章、5章の実際の動作の確認「GET の応答」（security_and_analysis は公開リポジトリだけが含む）、
			// 4章の実際の動作の確認「非公開リポジトリの has_wiki」
			name: "repository",
			path: "",
			public: OK(RepositoryBody{
				ID: 1, HasIssues: true, HasProjects: true, HasWiki: true, HasPullRequests: true,
				AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true, Admin: true,
			}.JSON()),
			private: OK(RepositoryBody{
				ID: 1, HasIssues: true, HasProjects: true, HasPullRequests: true,
				AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true, Admin: true, Private: true,
			}.JSON()),
		},
		{
			// GitHub ブランチ API 仕様 1章の実際の動作の確認「存在するブランチ」
			name:    "existing branch",
			path:    "/branches/main",
			public:  OK(BranchBody{Name: "main"}.JSON()),
			private: OK(BranchBody{Name: "main"}.JSON()),
		},
		{
			// GitHub ブランチ API 仕様 1章の実際の動作の確認「存在しないブランチ」「名前のエンコード」
			name:    "missing branch whose name has a slash",
			path:    "/branches/release/v1",
			public:  Response{Status: http.StatusNotFound, Body: `{"message": "Branch not found"}`},
			private: Response{Status: http.StatusNotFound, Body: `{"message": "Branch not found"}`},
		},
		{
			// GitHub ブランチ API 仕様 1章の実際の動作の確認「存在しないブランチ」（大文字小文字だけが違う名前）
			name:    "branch whose name differs from an existing one only in case",
			path:    "/branches/MAIN",
			public:  Response{Status: http.StatusNotFound, Body: `{"message": "Branch not found"}`},
			private: Response{Status: http.StatusNotFound, Body: `{"message": "Branch not found"}`},
		},
		{
			// GitHub Actions 権限 API 仕様 3.1節の実際の動作の確認（Actions が有効のとき、allowed_actions と sha_pinning_required を常に含む）
			name:    "actions permissions",
			path:    "/actions/permissions",
			public:  OK(ActionsPermissionsBody{AllowedActions: "selected"}.JSON()),
			private: OK(ActionsPermissionsBody{AllowedActions: "selected"}.JSON()),
		},
		{
			// GitHub Actions 権限 API 仕様 4章の実際の動作の確認（selected に切り替えた直後の値）
			name:    "selected actions",
			path:    "/actions/permissions/selected-actions",
			public:  OK(SelectedActionsBody{GitHubOwnedAllowed: true}.JSON()),
			private: OK(SelectedActionsBody{GitHubOwnedAllowed: true}.JSON()),
		},
		{
			// GitHub Actions 権限 API 仕様 5.1節（2フィールドは必須）
			name:    "workflow permissions",
			path:    "/actions/permissions/workflow",
			public:  OK(WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
			private: OK(WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
		},
		{
			// GitHub Actions 権限 API 仕様 6章の実際の動作の確認「公開リポジトリへの取得」
			name:    "access from outside the repository",
			path:    "/actions/permissions/access",
			public:  Response{Status: http.StatusUnprocessableEntity, Body: `{"message": "Access policy only applies to internal and private repositories."}`},
			private: OK(ActionsAccessBody{AccessLevel: "none"}.JSON()),
		},
		{
			// GitHub Actions 権限 API 仕様 8章の実際の動作の確認「公開リポジトリへの要求」
			name:    "fork pull request workflows of a private repository",
			path:    "/actions/permissions/fork-pr-workflows-private-repos",
			public:  Response{Status: http.StatusUnprocessableEntity, Body: `{"message": "Fork PR workflow settings is not allowed for public repositories."}`},
			private: OK(PrivateForkPullRequestWorkflowsBody{}.JSON()),
		},
		{
			// GitHub Actions 権限 API 仕様 7章（既定では、初めてのコントリビューターすべてに承認が要る）
			name:       "fork pull request approval",
			path:       "/actions/permissions/fork-pr-contributor-approval",
			public:     OK(ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON()),
			publicOnly: true,
		},
		{
			// GitHub Actions 権限 API 仕様 9章（既定の保持期間は90日）と実際の動作の確認（maximum_allowed_days は公開で 90、非公開で 400）
			name:    "retention",
			path:    "/actions/permissions/artifact-and-log-retention",
			public:  OK(RetentionBody{Days: 90, MaximumAllowedDays: 90}.JSON()),
			private: OK(RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
		},
		{
			// GitHub Actions OIDC API 仕様 3章の実際の動作の確認「use_default が true のとき」
			name:    "oidc subject",
			path:    "/actions/oidc/customization/sub",
			public:  OK(OIDCSubjectBody{UseDefault: true}.JSON()),
			private: OK(OIDCSubjectBody{UseDefault: true}.JSON()),
		},
		{
			// GitHub Actions 変数 API 仕様 4.1節（total_count と variables は必須）と実際の動作の確認（0件）
			name:    "repository variables",
			path:    "/actions/variables",
			public:  OK(VariablesBody{}.JSON()),
			private: OK(VariablesBody{}.JSON()),
		},
		{
			// GitHub Actions 変数 API 仕様 1章の実際の動作の確認（存在しない Environment の変数の一覧は 404）
			name:    "variables of a missing environment",
			path:    "/environments/production/variables",
			public:  notFound,
			private: notFound,
		},
		{
			// GitHub Actions シークレット API 仕様 1章の実際の動作の確認（削除した Environment の名前への一覧は 404）
			name:    "secrets of a missing environment",
			path:    "/environments/production/secrets",
			public:  notFound,
			private: notFound,
		},
		{
			// GitHub リポジトリ API 仕様 6章の実際の動作の確認「取得」（無効なら 404 で、message は Vulnerability alerts are disabled.）
			name:    "dependabot alerts",
			path:    "/vulnerability-alerts",
			public:  Response{Status: http.StatusNotFound, Body: `{"message": "Vulnerability alerts are disabled."}`},
			private: Response{Status: http.StatusNotFound, Body: `{"message": "Vulnerability alerts are disabled."}`},
		},
		{
			// GitHub リポジトリ API 仕様 7章の実際の動作の確認「取得」（無効のときも 200 で、enabled と paused は false）
			name:    "dependabot security updates",
			path:    "/automated-security-fixes",
			public:  OK(AutomatedSecurityFixesBody{}.JSON()),
			private: OK(AutomatedSecurityFixesBody{}.JSON()),
		},
		{
			// GitHub リポジトリ API 仕様 8章の実際の動作の確認「公開リポジトリ」「非公開リポジトリ」
			name:    "private vulnerability reporting",
			path:    "/private-vulnerability-reporting",
			public:  OK(PrivateVulnerabilityReportingBody{}.JSON()),
			private: notFound,
		},
		{
			// GitHub Code scanning API 仕様 3章の実際の動作の確認（公開リポジトリの未構成の取得）と、1.1節の実際の動作の確認（GitHub Free の非公開リポジトリの取得は 403）
			name:    "codeql default setup",
			path:    "/code-scanning/default-setup",
			public:  OK(CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"actions", "go"}}.JSON()),
			private: Response{Status: http.StatusForbidden, Body: `{"message": "Code scanning is not enabled for this repository. Please enable code scanning in the repository settings."}`},
		},
		{
			// GitHub Rules API 仕様 1章の実際の動作の確認「非公開リポジトリ」
			name:        "rulesets",
			path:        "/rulesets",
			private:     Response{Status: http.StatusForbidden, Body: `{"message": "Upgrade to GitHub Pro or make this repository public to enable this feature."}`},
			privateOnly: true,
		},
		{
			// GitHub Rules API 仕様 1章の実際の動作の確認「存在しない ruleset_id」「非公開リポジトリ」
			name:    "missing ruleset",
			path:    "/rulesets/10",
			public:  notFound,
			private: Response{Status: http.StatusForbidden, Body: `{"message": "Upgrade to GitHub Pro or make this repository public to enable this feature."}`},
		},
	}
	for _, tc := range cases {
		if !tc.privateOnly {
			t.Run(tc.name+" of a public repository in the default state", func(t *testing.T) {
				fake := NewFake(t)
				fake.AddPublicRepository("owner", "repo")
				s := NewServer(t, fake)
				if status, body := send(t, s, http.MethodGet, "/repos/owner/repo"+tc.path, ""); status != tc.public.Status || body != tc.public.Body {
					t.Errorf("GET got %d %s, want %d %s", status, body, tc.public.Status, tc.public.Body)
				}
			})
		}
		if !tc.publicOnly {
			t.Run(tc.name+" of a private repository in the default state", func(t *testing.T) {
				fake := NewFake(t)
				fake.AddPrivateRepository("owner", "repo")
				s := NewServer(t, fake)
				if status, body := send(t, s, http.MethodGet, "/repos/owner/repo"+tc.path, ""); status != tc.private.Status || body != tc.private.Body {
					t.Errorf("GET got %d %s, want %d %s", status, body, tc.private.Status, tc.private.Body)
				}
			})
		}
	}
}

func TestFake_Repositories(t *testing.T) {
	// GitHub リポジトリ API 仕様 6章の実際の動作の確認「取得」（存在しないリポジトリへの取得は 404 で、message は Not Found）
	t.Run("request to a repository that is not registered returns 404 without a failure", func(t *testing.T) {
		fake := NewFake(t)
		fake.AddPublicRepository("owner", "repo")
		s := NewServer(t, fake)
		if status, body := send(t, s, http.MethodGet, "/repos/owner/other", ""); status != http.StatusNotFound || body != `{"message": "Not Found"}` {
			t.Errorf("GET got %d %s, want 404 Not Found", status, body)
		}
	})

	// GitHub REST API 共通仕様 1章（パスの owner と repo は大文字小文字を区別しない）
	t.Run("owner and name match a registered repository regardless of case", func(t *testing.T) {
		fake := NewFake(t)
		fake.AddPublicRepository("Owner", "Repo")
		s := NewServer(t, fake)
		if status, _ := send(t, s, http.MethodGet, "/repos/oWNER/rEPO", ""); status != http.StatusOK {
			t.Errorf("GET got %d, want 200", status)
		}
	})

	// GitHub REST API 共通仕様 1章（パスの owner と repo は大文字小文字を区別しない）
	t.Run("registering a name that differs from a registered one only in case is reported as a test failure and keeps the registered repository", func(t *testing.T) {
		spy := &spyTB{TB: t}
		fake := NewFake(spy)
		first := fake.AddPublicRepository("owner", "repo")

		second := fake.AddPrivateRepository("Owner", "Repo")

		if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], "Owner/Repo") {
			t.Errorf("reported failures = %q, want one naming the repository", got)
		}
		if second != first {
			t.Errorf("second registration returned another repository, want the registered one")
		}
	})

	t.Run("each registered repository has its own id and state", func(t *testing.T) {
		fake := NewFake(t)
		first := fake.AddPublicRepository("owner", "first")
		fake.AddPrivateRepository("owner", "second")
		s := NewServer(t, fake)

		send(t, s, http.MethodPatch, "/repos/owner/second", `{"has_issues": false}`)

		if got := first.State(); !got.HasIssues {
			t.Errorf("first State() = %+v, want has_issues unchanged", got)
		}
		want := RepositoryBody{
			ID: 2, HasProjects: true, HasPullRequests: true,
			AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true, Admin: true, Private: true,
		}.JSON()
		if _, got := send(t, s, http.MethodGet, "/repos/owner/second", ""); got != want {
			t.Errorf("GET second body = %s, want %s", got, want)
		}
	})
}

// 根拠は、GitHub のテストダブルの仕様 3章の3と5、4.4節、5章。
// 対応しない要求と、GitHub API 仕様に応答の記録がない要求は、黙って受け付けずにテストを失敗させる
func TestFake_Unsupported(t *testing.T) {
	cases := []struct {
		name    string
		private bool
		method  string
		path    string
	}{
		{name: "update the fake does not support", method: http.MethodPut, path: "/repos/owner/repo/topics"},
		{name: "list of environments, whose response without an environment is not recorded", method: http.MethodGet, path: "/repos/owner/repo/environments"},
		{name: "deployment branch policies of a missing environment, whose response is not recorded", method: http.MethodGet, path: "/repos/owner/repo/environments/production/deployment-branch-policies"},
		{name: "list of rulesets of a public repository, whose response without a ruleset is not recorded", method: http.MethodGet, path: "/repos/owner/repo/rulesets"},
		{name: "fork pull request approval of a private repository, whose response body is recorded only for its status and errors text", private: true, method: http.MethodGet, path: "/repos/owner/repo/actions/permissions/fork-pr-contributor-approval"},
		{name: "method other than the ones of the supported operations", method: http.MethodHead, path: "/repos/owner/repo"},
		{name: "path with an empty element", method: http.MethodGet, path: "/repos/owner//repo"},
		{name: "list of branches", method: http.MethodGet, path: "/repos/owner/repo/branches"},
		{name: "branch without a name", method: http.MethodGet, path: "/repos/owner/repo/branches/"},
	}
	for _, tc := range cases {
		t.Run(tc.name+" returns 500 and is reported as a test failure", func(t *testing.T) {
			spy := &spyTB{TB: t}
			fake := NewFake(spy)
			if tc.private {
				fake.AddPrivateRepository("owner", "repo")
			} else {
				fake.AddPublicRepository("owner", "repo")
			}
			s := NewServer(t, fake)

			status, _ := send(t, s, tc.method, tc.path, "")

			if status != http.StatusInternalServerError {
				t.Errorf("got %d, want 500", status)
			}
			if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], tc.method+" "+tc.path) {
				t.Errorf("reported failures = %q, want one naming the request", got)
			}
		})
	}

	t.Run("request without the Authorization header returns 500 and is reported as a test failure", func(t *testing.T) {
		spy := &spyTB{TB: t}
		fake := NewFake(spy)
		fake.AddPublicRepository("owner", "repo")
		recorder := httptest.NewRecorder()

		fake.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/repos/owner/repo", nil))

		if recorder.Code != http.StatusInternalServerError {
			t.Errorf("got %d, want 500", recorder.Code)
		}
		if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], "Authorization") {
			t.Errorf("reported failures = %q, want one naming the Authorization header", got)
		}
	})

	t.Run("update whose body is not a JSON object returns 500, is reported as a test failure, and changes nothing", func(t *testing.T) {
		spy := &spyTB{TB: t}
		fake := NewFake(spy)
		repo := fake.AddPublicRepository("owner", "repo")
		before := repo.State()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/repos/owner/repo", strings.NewReader(`[{"delete_branch_on_merge": true}]`))
		request.Header.Set("Authorization", "Bearer token")
		recorder := httptest.NewRecorder()

		fake.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusInternalServerError {
			t.Errorf("got %d, want 500", recorder.Code)
		}
		if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], "PATCH /repos/owner/repo") {
			t.Errorf("reported failures = %q, want one naming the request", got)
		}
		if got := repo.State(); got != before {
			t.Errorf("State() = %+v, want unchanged %+v", got, before)
		}
	})
}
