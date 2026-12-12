package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
)

// TestExecute_DebugLogHidesSecrets は、--log-level debug の実行が、CLI 仕様の診断ログに出さない情報を出さないことを確かめる。
// トークン、Location、許可した一覧にない応答ヘッダーは、stdout と stderr のどこにも出ない。
// Variable の値は plan の表示に現れるため、要求の本文と応答の本文の値は、診断ログに出ないことだけを確かめる。
// show はリダイレクト応答の Location を、plan と apply は Variable を作る要求の本文と、宣言していない Variable の一覧の応答を通る。
// apply は、実行の過程のログが出ていることも確かめる。msg とフィールドの名前は外部契約でないため、行は値 (対象リポジトリの名前) で見分ける。
//
//trace:checks QR-001
func TestExecute_DebugLogHidesSecrets(t *testing.T) {
	// 秘密情報の目印は、ほかに現れない文字列にし、出力に現れたら漏れとして検出する
	const (
		authorizationMarker = "marker-token-5f2c"
		locationMarker      = "marker-location-9a1e"
		otherHeaderMarker   = "marker-other-header-3d7b"
		requestValueMarker  = "marker-request-value-8c4f"
		responseValueMarker = "marker-response-value-1b6d"
	)
	config := "repositories:\n  - name: owner/repo\n    actions:\n      variables:\n        - name: NEW_VARIABLE\n          value: " + requestValueMarker + "\n"
	redirected := githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo": {Status: http.StatusMovedPermanently, Body: `{"message": "Moved Permanently"}`},
	})
	variables := githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{ID: 1, Admin: true}.JSON()),
		"GET /repos/owner/repo/actions/variables": githubtest.OK(githubtest.VariablesBody{
			TotalCount: 1, Variables: []githubtest.VariableBody{{Name: "UNDECLARED", Value: responseValueMarker}},
		}.JSON()),
		"POST /repos/owner/repo/actions/variables": {Status: http.StatusCreated, Body: "{}"},
	})
	cases := []struct {
		name    string
		args    []string
		handler http.Handler
		env     map[string]string
		// executes は、承認のあとに更新を実行し、実行の過程のログを出す場面か。
		executes bool
	}{
		{name: "show with a redirect", args: []string{"show", "--repo", "owner/repo"}, handler: redirected, env: map[string]string{"GH_TOKEN": authorizationMarker}},
		{name: "plan", args: []string{"plan"}, handler: variables, env: map[string]string{"GH_TOKEN": authorizationMarker}},
		{name: "apply", args: []string{"apply", "--auto-approve"}, handler: variables, env: map[string]string{"GITHUB_TOKEN": authorizationMarker}, executes: true},
		{name: "apply in JSON mode with the token from gh", args: []string{"apply", "--auto-approve", "--format", "json"}, handler: variables, executes: true},
	}
	for _, tc := range cases {
		t.Run(tc.name+" writes no secret", func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", config)
			server, opts := newGitHubServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "https://api.github.com/repositories/1?"+locationMarker)
				w.Header().Set("X-Unlisted-Header", otherHeaderMarker)
				tc.handler.ServeHTTP(w, r)
			}))
			deps := testDependencies(opts)
			deps.githubCLIToken = func(context.Context) (string, error) { return authorizationMarker, nil }

			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(tc.env)}
			_, stdout, stderr := runExecuteWith(t, env, deps, append([]string{"--log-level", "debug"}, tc.args...)...)
			for _, mark := range []string{authorizationMarker, locationMarker, otherHeaderMarker} {
				if strings.Contains(stdout+stderr, mark) {
					t.Errorf("got output containing %q, want none", mark)
				}
			}
			debug, _ := splitDebugRecords(stderr)
			// 要求ごとの行が出ていなければ、目印がないことは何も確かめない
			requestLogs := 0
			for _, record := range debug {
				for _, value := range record {
					if s, ok := value.(string); ok && strings.HasPrefix(s, server.URL().String()+"/") {
						requestLogs++
					}
				}
			}
			if len(server.Requests()) == 0 || requestLogs != len(server.Requests()) {
				t.Fatalf("got %d request logs for %d requests, want one for each request", requestLogs, len(server.Requests()))
			}
			// 実行の過程のログが出ていなければ、作る Variable の値 (送る値) と観測した値の目印がないことは、その行について何も確かめない
			if tc.executes && len(executionLogRecords(debug, "owner/repo")) == 0 {
				t.Fatal("got no execution log, want the steps of applying the change")
			}
			logged, err := json.Marshal(debug)
			if err != nil {
				t.Fatalf("encode DEBUG records: %v", err)
			}
			for _, mark := range []string{requestValueMarker, responseValueMarker} {
				if strings.Contains(string(logged), mark) {
					t.Errorf("got DEBUG records containing %q, want none", mark)
				}
			}
		})
	}
}

// executionLogRecords は、DEBUG のレコードのうち、値のどれかが対象リポジトリの名前 repository と等しいもの (実行の過程のログ) を返す。
// 要求のログは URL を、取得元のログは取得元を値に持ち、対象リポジトリの名前そのものを値に持たない。
func executionLogRecords(debug []map[string]any, repository string) []map[string]any {
	var records []map[string]any
	for _, record := range debug {
		for _, value := range record {
			if value == repository {
				records = append(records, record)
				break
			}
		}
	}
	return records
}
