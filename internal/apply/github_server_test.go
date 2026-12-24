package apply

import (
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
)

// response は stub が順に返す応答。
type response struct {
	status int
	body   string
}

// newSequenceServer は、要求ごとに responses を順に返す。足りなければ 500 を返す。
func newSequenceServer(t *testing.T, responses ...response) (*url.URL, *githubtest.Server) {
	t.Helper()
	var mu sync.Mutex
	next := 0
	server := githubtest.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		resp := response{status: http.StatusInternalServerError}
		if next < len(responses) {
			resp = responses[next]
			next++
		}
		mu.Unlock()

		w.WriteHeader(resp.status)
		_, _ = w.Write([]byte(resp.body))
	}))
	return server.URL(), server
}

// okRepository は、トークンの所有者が admin のアクセスを持つ、公開のリポジトリの取得の正常応答。Secret scanning の2設定は無効である。
// 設定を更新できるのは admin のアクセスを持つときだけのため、apply の観測は admin のアクセスを前提にする。
func okRepository(id int64, allowAutoMerge, deleteBranchOnMerge bool) response {
	return response{status: http.StatusOK, body: githubtest.RepositoryBody{ID: id, AllowAutoMerge: allowAutoMerge, DeleteBranchOnMerge: deleteBranchOnMerge, Admin: true}.JSON()}
}

// okRepositoryBody は、admin のアクセスを持つ公開のリポジトリについて、body の値を返す取得と更新の正常応答。
func okRepositoryBody(body githubtest.RepositoryBody) response {
	body.Admin = true
	return response{status: http.StatusOK, body: body.JSON()}
}

func okWorkflowPermissions(defaultWorkflowPermissions string, canApprovePullRequestReviews bool) response {
	return response{status: http.StatusOK, body: githubtest.WorkflowPermissionsBody{
		DefaultWorkflowPermissions: defaultWorkflowPermissions, CanApprovePullRequestReviews: canApprovePullRequestReviews}.JSON()}
}

// okAllowedActions は、Actions が有効で、Actions 許可ポリシーが policy の Actions permissions の取得の正常応答。
func okAllowedActions(policy string, shaPinningRequired bool) response {
	return response{status: http.StatusOK, body: githubtest.ActionsPermissionsBody{AllowedActions: policy, SHAPinningRequired: shaPinningRequired}.JSON()}
}

// okActionsDisabled は、Actions が無効のリポジトリの Actions permissions の取得の正常応答。
// GitHub は無効のときも sha_pinning_required を返すが、保存された値を示さない。
func okActionsDisabled() response {
	return response{status: http.StatusOK, body: githubtest.ActionsDisabledBody}
}

// okDefaultSetup は、CodeQL Default setup の取得の正常応答。
func okDefaultSetup(state string) response {
	return response{status: http.StatusOK, body: githubtest.CodeScanningDefaultSetupBody{State: state}.JSON()}
}

// okSelectedActions は、Selected actions の取得の正常応答。
func okSelectedActions(githubOwnedAllowed, verifiedAllowed bool, patternsAllowed ...string) response {
	return response{status: http.StatusOK, body: githubtest.SelectedActionsBody{
		GitHubOwnedAllowed: githubOwnedAllowed, VerifiedAllowed: verifiedAllowed, PatternsAllowed: patternsAllowed}.JSON()}
}

func newClient(baseURL *url.URL) *github.Client {
	return github.New("test-token", github.WithBaseURL(baseURL))
}

// okEnvironments は、environments を一覧の全体とする Environment の一覧の取得の正常応答。
func okEnvironments(environments ...githubtest.EnvironmentBody) response {
	return response{status: http.StatusOK, body: githubtest.EnvironmentsBody{TotalCount: len(environments), Environments: environments}.JSON()}
}

// okEnvironment は、Environment の作成と更新の正常応答。本文は個別取得と同じ形である。
func okEnvironment(environment githubtest.EnvironmentBody) response {
	return response{status: http.StatusOK, body: environment.JSON()}
}

// okVariables は、variables を一覧の全体とする変数の一覧の取得の正常応答。Repository Variables と Environment Variables で同じ形である。
func okVariables(variables ...githubtest.VariableBody) response {
	return response{status: http.StatusOK, body: githubtest.VariablesBody{TotalCount: len(variables), Variables: variables}.JSON()}
}

// okNoEnvironmentSecrets は、Secret が一つもない Environment Secret の一覧の取得の正常応答。
func okNoEnvironmentSecrets() response {
	return response{status: http.StatusOK, body: githubtest.EnvironmentSecretsBody{}.JSON()}
}

// createdVariable は、Repository Variable と Environment Variable の作成の正常応答。GitHub は 201 で、変数を含まない空のオブジェクトを返す。
func createdVariable() response {
	return response{status: http.StatusCreated, body: `{}`}
}

// noContent は、本文のない正常応答。
func noContent() response {
	return response{status: http.StatusNoContent}
}
