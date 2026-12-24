package githubtest

import (
	"net/http"
	"path"
	"strings"
	"sync"
	"testing"
)

// Fake は、登録したリポジトリの状態から応答を決める GitHub のフェイクである。
// 要求は記録しない。記録するテストは、NewServer に渡してテストスパイの内側に置く。
type Fake struct {
	t   testing.TB
	mux *http.ServeMux

	mu           sync.Mutex
	repositories map[string]*FakeRepository
}

// defaultBranch は、登録したリポジトリが持つただ一つのブランチの名前である。
const defaultBranch = "main"

// notFound は、GitHub が、見つからないリポジトリとその下のリソースに返す応答である。
var notFound = Response{Status: http.StatusNotFound, Body: `{"message": "Not Found"}`}

// NewFake は、リポジトリを一つも持たないフェイクを返す。対応しない要求は t の失敗として報告する。
func NewFake(t testing.TB) *Fake {
	f := &Fake{t: t, mux: http.NewServeMux(), repositories: map[string]*FakeRepository{}}
	f.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		f.unsupported(r, "the operation").ServeHTTP(w, r)
	})

	f.route("GET /repos/{owner}/{repo}", func(repo *FakeRepository, _ *http.Request) Response {
		return OK(repo.body())
	})
	f.route("PATCH /repos/{owner}/{repo}", f.updateRepository)
	// 経路がないと、ServeMux が、末尾に / を足したパスへ転送する
	f.mux.HandleFunc("GET /repos/{owner}/{repo}/branches", func(w http.ResponseWriter, r *http.Request) {
		f.unsupported(r, "the operation").ServeHTTP(w, r)
	})
	f.route("GET /repos/{owner}/{repo}/branches/{branch...}", func(_ *FakeRepository, r *http.Request) Response {
		if r.PathValue("branch") != defaultBranch {
			return Response{Status: http.StatusNotFound, Body: `{"message": "Branch not found"}`}
		}
		return OK(BranchBody{Name: defaultBranch}.JSON())
	})

	// selected-actions の取得が値を返す状態にするため、allowed_actions は selected にする
	f.route("GET /repos/{owner}/{repo}/actions/permissions", always(OK(ActionsPermissionsBody{AllowedActions: "selected"}.JSON())))
	f.route("GET /repos/{owner}/{repo}/actions/permissions/selected-actions", always(OK(SelectedActionsBody{GitHubOwnedAllowed: true}.JSON())))
	f.route("GET /repos/{owner}/{repo}/actions/permissions/workflow", always(OK(WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON())))
	f.route("GET /repos/{owner}/{repo}/actions/permissions/access", byVisibility(
		Response{Status: http.StatusUnprocessableEntity, Body: `{"message": "Access policy only applies to internal and private repositories."}`},
		OK(ActionsAccessBody{AccessLevel: "none"}.JSON()),
	))
	f.route("GET /repos/{owner}/{repo}/actions/permissions/fork-pr-workflows-private-repos", byVisibility(
		Response{Status: http.StatusUnprocessableEntity, Body: `{"message": "Fork PR workflow settings is not allowed for public repositories."}`},
		OK(PrivateForkPullRequestWorkflowsBody{}.JSON()),
	))
	f.route("GET /repos/{owner}/{repo}/actions/permissions/fork-pr-contributor-approval", func(repo *FakeRepository, r *http.Request) Response {
		if repo.private {
			return f.unsupported(r, "the read on a private repository")
		}
		return OK(ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON())
	})
	f.route("GET /repos/{owner}/{repo}/actions/permissions/artifact-and-log-retention", byVisibility(
		OK(RetentionBody{Days: 90, MaximumAllowedDays: 90}.JSON()),
		OK(RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
	))
	f.route("GET /repos/{owner}/{repo}/actions/oidc/customization/sub", always(OK(OIDCSubjectBody{UseDefault: true}.JSON())))
	f.route("GET /repos/{owner}/{repo}/actions/variables", always(OK(VariablesBody{}.JSON())))

	// Environment は一つもない
	f.route("GET /repos/{owner}/{repo}/environments/{environment}/variables", always(notFound))
	f.route("GET /repos/{owner}/{repo}/environments/{environment}/secrets", always(notFound))

	f.route("GET /repos/{owner}/{repo}/vulnerability-alerts", always(Response{Status: http.StatusNotFound, Body: `{"message": "Vulnerability alerts are disabled."}`}))
	f.route("GET /repos/{owner}/{repo}/automated-security-fixes", always(OK(AutomatedSecurityFixesBody{}.JSON())))
	f.route("GET /repos/{owner}/{repo}/private-vulnerability-reporting", byVisibility(OK(PrivateVulnerabilityReportingBody{}.JSON()), notFound))
	// languages は、GitHub API 仕様が未構成のリポジトリで記録する値である
	f.route("GET /repos/{owner}/{repo}/code-scanning/default-setup", byVisibility(
		OK(CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"actions", "go"}}.JSON()),
		Response{Status: http.StatusForbidden, Body: `{"message": "Code scanning is not enabled for this repository. Please enable code scanning in the repository settings."}`},
	))

	// Ruleset は一つもない
	rulesetsUnavailable := Response{Status: http.StatusForbidden, Body: `{"message": "Upgrade to GitHub Pro or make this repository public to enable this feature."}`}
	f.route("GET /repos/{owner}/{repo}/rulesets", func(repo *FakeRepository, r *http.Request) Response {
		if repo.private {
			return rulesetsUnavailable
		}
		return f.unsupported(r, "the list of no rulesets")
	})
	f.route("GET /repos/{owner}/{repo}/rulesets/{ruleset_id}", byVisibility(notFound, rulesetsUnavailable))
	return f
}

// AddPublicRepository は、既定の状態の公開リポジトリを登録する。
func (f *Fake) AddPublicRepository(owner, name string) *FakeRepository {
	return f.addRepository(owner, name, false)
}

// AddPrivateRepository は、既定の状態の非公開リポジトリを登録する。
func (f *Fake) AddPrivateRepository(owner, name string) *FakeRepository {
	return f.addRepository(owner, name, true)
}

// ServeHTTP は、要求に、宛先のリポジトリの状態から決めた応答を返す。
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Header.Get("Authorization") == "":
		f.unsupported(r, "a request without the Authorization header").ServeHTTP(w, r)
	case r.Method == http.MethodHead:
		// ServeMux は、GET の経路を HEAD にも当てる
		f.unsupported(r, "the method").ServeHTTP(w, r)
	case path.Clean(r.URL.Path) != r.URL.Path:
		// ServeMux は、正規の形でないパスを、経路に渡さずに正規の形へ転送する
		f.unsupported(r, "a path that is not in the canonical form").ServeHTTP(w, r)
	default:
		f.mux.ServeHTTP(w, r)
	}
}

func (f *Fake) addRepository(owner, name string, private bool) *FakeRepository {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := repositoryKey(owner, name)
	if registered, ok := f.repositories[key]; ok {
		f.t.Errorf("repository %s/%s is registered twice, want each repository registered once", owner, name)
		return registered
	}
	repo := &FakeRepository{
		fake:    f,
		id:      int64(len(f.repositories) + 1),
		private: private,
		state:   RepositoryState{HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true},
	}
	f.repositories[key] = repo
	return repo
}

func (f *Fake) route(pattern string, respond func(repo *FakeRepository, r *http.Request) Response) {
	f.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		response := notFound
		if repo, ok := f.repositories[repositoryKey(r.PathValue("owner"), r.PathValue("repo"))]; ok {
			response = respond(repo, r)
		}
		response.ServeHTTP(w, r)
	})
}

func (f *Fake) unsupported(r *http.Request, what string) Response {
	f.t.Errorf("got request %s %s, want a request the fake supports: the fake does not support %s", r.Method, r.URL.Path, what)
	return Response{Status: http.StatusInternalServerError}
}

func always(response Response) func(*FakeRepository, *http.Request) Response {
	return byVisibility(response, response)
}

func byVisibility(public, private Response) func(*FakeRepository, *http.Request) Response {
	return func(repo *FakeRepository, _ *http.Request) Response {
		if repo.private {
			return private
		}
		return public
	}
}

// repositoryKey は、所有者と名前の大文字小文字を区別しない、リポジトリの登録の鍵を返す。
func repositoryKey(owner, name string) string {
	return strings.ToLower(owner + "/" + name)
}
