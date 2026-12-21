package cmd

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
)

// planCase は、plan の出力を確かめる、設定宣言と GitHub の応答の組である。
type planCase struct {
	name   string
	src    string
	routes map[string]githubtest.Response
	// observed は、計画時の観測を始める対象リポジトリ。stderr の先頭に、その進行ログの行が出る。
	observed []string
}

//trace:checks FR-002 FR-003 FR-007 QR-001
func TestPlan_Success(t *testing.T) {
	cases := []struct {
		name       string
		configName string
		src        string
		args       []string
		// wantObserved は、計画時の観測を始める対象リポジトリ。
		wantObserved []string
		wantPaths    []string
	}{
		{name: "omitted --config reads reco.yaml in the working directory", configName: "reco.yaml", src: declaredRepository, args: []string{"plan"}, wantObserved: []string{"owner/repo"}, wantPaths: []string{"/repos/owner/repo"}},
		{name: "relative --config is resolved against the working directory", configName: "sub/custom.yaml", src: declaredRepository, args: []string{"plan", "--config", "sub/custom.yaml"}, wantObserved: []string{"owner/repo"}, wantPaths: []string{"/repos/owner/repo"}},
		{name: "--repo selects one of the declared repositories", configName: "reco.yaml", src: declaredTwoRepositories, args: []string{"plan", "--repo", "owner/second"}, wantObserved: []string{"owner/second"}, wantPaths: []string{"/repos/owner/second"}},
		{name: "omitted --repo observes all declared repositories in the declared order", configName: "reco.yaml", src: declaredTwoRepositories, args: []string{"plan"}, wantObserved: []string{"owner/repo", "owner/second"}, wantPaths: []string{"/repos/owner/repo", "/repos/owner/second"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, tc.configName, tc.src)
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

			code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts, tc.args...)
			if code != 0 {
				t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
			}
			if !strings.Contains(stdout, "general.allow_auto_merge: false -> true") {
				t.Errorf("got stdout %q, want the change plan", stdout)
			}
			if _, rest := cutProgressLog(t, stderr, tc.wantObserved...); rest != "" {
				t.Errorf("got stderr %q, want only the progress log line of each observed repository", stderr)
			}
			// plan は GitHub の設定を更新しないため、受け取る要求は観測の GET だけになる
			got := server.Requests()
			if len(got) != len(tc.wantPaths) {
				t.Fatalf("got requests %+v, want GET %v", got, tc.wantPaths)
			}
			for i, r := range got {
				if r.Method != http.MethodGet || r.Path != tc.wantPaths[i] || !strings.Contains(r.Authorization, ghEnvValue) {
					t.Errorf("got request %d %+v, want GET %s with GH_TOKEN", i, r, tc.wantPaths[i])
				}
			}
			for _, token := range []string{ghEnvValue, githubEnvValue} {
				if strings.Contains(stdout+stderr, token) {
					t.Errorf("got output containing token %q", token)
				}
			}
		})
	}
}

// 変更に伴う副作用は変更計画の一部として stdout に出し、Actions の実行許可の観測は宣言した対象でだけ送る。
//
//trace:checks FR-004 FR-007
func TestPlan_ActionsPermissions(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        allowed_actions: all\n")
	server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":                                      {Status: http.StatusOK, Body: repositoryBody},
		"GET /repos/owner/repo/actions/permissions":                  {Status: http.StatusOK, Body: actionsPermissionsBody},
		"GET /repos/owner/repo/actions/permissions/selected-actions": {Status: http.StatusOK, Body: selectedActionsBody},
		"GET /repos/owner/repo/code-scanning/default-setup":          {Status: http.StatusOK, Body: notConfiguredDefaultSetupBody},
	}))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, "plan")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	for _, want := range []string{"actions.permissions.allowed_actions: selected -> all\n", "    Side effect: GitHub discards the current selected_actions ("} {
		if !strings.Contains(stdout, want) {
			t.Errorf("got stdout %q, want it to contain %q", stdout, want)
		}
	}
	if _, rest := cutProgressLog(t, stderr, "owner/repo"); rest != "" {
		t.Errorf("got stderr %q, want only the progress log line", stderr)
	}
	wantPaths := []string{
		"/repos/owner/repo", "/repos/owner/repo/actions/permissions", "/repos/owner/repo/actions/permissions/selected-actions", "/repos/owner/repo/code-scanning/default-setup",
	}
	got := server.Requests()
	if len(got) != len(wantPaths) {
		t.Fatalf("got requests %+v, want paths %v", got, wantPaths)
	}
	for i, r := range got {
		if r.Method != http.MethodGet || r.Path != wantPaths[i] {
			t.Errorf("got request %d %+v, want GET %s", i, r, wantPaths[i])
		}
	}
}

// 適用不能な変更予定は、変更計画を stdout に出したうえで、終了コード 1 と 1 件のエラーで知らせる。
//
//trace:checks FR-006 FR-007
func TestPlan_NotApplicable(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        sha_pinning_required: true\n")
	server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":                     {Status: http.StatusOK, Body: repositoryBody},
		"GET /repos/owner/repo/actions/permissions": {Status: http.StatusOK, Body: githubtest.ActionsDisabledBody},
	}))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, "plan")
	if code != 1 {
		t.Errorf("got exit code %d, want 1 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "Repository: owner/repo\n") {
		t.Errorf("got stdout %q, want the change plan", stdout)
	}
	_, rest := cutProgressLog(t, stderr, "owner/repo")
	if records := errorRecords(t, rest); len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Errorf("got ERROR records %v, want one command failed", records)
	}
	if strings.Contains(stdout, `"level"`) {
		t.Errorf("got stdout %q, want no log records", stdout)
	}
	for _, r := range server.Requests() {
		if r.Method != http.MethodGet {
			t.Errorf("got request %+v, want only GET", r)
		}
	}
}

func TestPlan_InvalidInput(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "empty --config", args: []string{"plan", "--config", ""}},
		{name: "malformed --repo", args: []string{"plan", "--repo", "owner"}},
		{name: "extra positional argument", args: []string{"plan", "extra"}},
		{name: "unknown flag", args: []string{"plan", "--unknown"}},
		{name: "--auto-approve is not defined for plan", args: []string{"plan", "--auto-approve"}},
		// 受け付けない値の種類は formatFlag の単体テストが確かめるため、ここでは配線を一つの値で確かめる
		{name: "uppercase --format JSON", args: []string{"plan", "--format", "JSON"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

			code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, tc.args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("got stdout %q, want empty", stdout)
			}
			records := errorRecords(t, stderr)
			if len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Errorf("got ERROR records %v, want one command failed record", records)
			}
			if got := server.Requests(); len(got) != 0 {
				t.Errorf("got %d requests, want none", len(got))
			}
		})
	}
}

//trace:checks FR-003
func TestPlan_TokenMissing(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(nil)}, opts, "plan")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want empty", stdout)
	}
	records := errorRecords(t, stderr)
	if len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Errorf("got ERROR records %v, want one command failed record", records)
	}
	if got := server.Requests(); len(got) != 0 {
		t.Errorf("got %d requests, want none", len(got))
	}
}

//trace:checks FR-001 QR-002
func TestPlan_ConfigNotFound(t *testing.T) {
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: t.TempDir(), Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, "plan")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want empty", stdout)
	}
	records := errorRecords(t, stderr)
	if len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Fatalf("got ERROR records %v, want one command failed record", records)
	}
	if msg, _ := records[0]["error"].(string); !strings.Contains(msg, "./reco.yaml") {
		t.Errorf("got error %q, want it to contain the configuration path", msg)
	}
	if got := server.Requests(); len(got) != 0 {
		t.Errorf("got %d requests, want none", len(got))
	}
}

// 観測操作の失敗の種類ごとの文言は internal/github が決めて検証しているため、ここでは失敗が計画として表示されず、
// 対象と理由が stderr に届くことを 1 種類で確かめる。
//
//trace:checks FR-004 QR-001
func TestPlan_ObservationFailure(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.Response{Status: http.StatusUnauthorized, Body: `{"message": "Bad credentials"}`})

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts, "plan")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want empty", stdout)
	}
	_, rest := cutProgressLog(t, stderr, "owner/repo")
	records := errorRecords(t, rest)
	if len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Fatalf("got ERROR records %v, want one command failed record", records)
	}
	if msg, _ := records[0]["error"].(string); !strings.Contains(msg, "owner/repo") || !strings.Contains(msg, observation.ErrUnauthorized.Error()) {
		t.Errorf("got error %q, want it to contain the target and the authentication failure", msg)
	}
	if got := server.Requests(); len(got) != 1 || !strings.Contains(got[0].Authorization, ghEnvValue) {
		t.Errorf("got requests %+v, want one request with GH_TOKEN and no retry with GITHUB_TOKEN", got)
	}
	for _, token := range []string{ghEnvValue, githubEnvValue} {
		if strings.Contains(stdout+stderr, token) {
			t.Errorf("got output containing token %q", token)
		}
	}
}

//trace:checks FR-014
func TestPlan_FormatDefaultIsUnchanged(t *testing.T) {
	for _, tc := range planCases() {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", tc.src)
			_, opts := newGitHubServer(t, githubtest.Routes(t, tc.routes))
			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

			omittedCode, omittedStdout, omittedStderr := runExecute(t, env, opts, "plan")
			code, stdout, stderr := runExecute(t, env, opts, "plan", "--format", "default")
			if code != omittedCode || stdout != omittedStdout {
				t.Errorf("--format default got (%d, %q), want the same as the omitted option (%d, %q)", code, stdout, omittedCode, omittedStdout)
			}
			progress, rest := cutProgressLog(t, stderr, tc.observed...)
			omittedProgress, omittedRest := cutProgressLog(t, omittedStderr, tc.observed...)
			// stderr のエラーの記録は時刻を持つため、時刻を除いて比べる
			if got, want := withoutTime(errorRecords(t, rest)), withoutTime(errorRecords(t, omittedRest)); !reflect.DeepEqual(got, want) ||
				!slices.Equal(progress, omittedProgress) || strings.Count(rest, "\n") != strings.Count(omittedRest, "\n") {
				t.Errorf("--format default got stderr %q, want the same as the omitted option %q", stderr, omittedStderr)
			}
		})
	}
}

// --detailed-exitcode は、変更予定があれば、エラーの1行を出さずに終了コード 2 で終わる。出力形式によらず同じ終了コードにする。
// --detailed-exitcode=false は、指定しない実行と同じ終了コードで終わる。
//
//trace:checks FR-007 FR-014
func TestPlan_DetailedExitCode(t *testing.T) {
	wantCodes := map[string]int{
		"no changes": 0,
		"two repositories, the first without changes":     2,
		"a change that is not applicable and one that is": 1,
	}
	for _, tc := range planCases() {
		want, ok := wantCodes[tc.name]
		if !ok {
			t.Fatalf("got plan case %q without the expected exit code", tc.name)
		}
		for _, format := range []string{"default", "json"} {
			t.Run(fmt.Sprintf("%s in %s exits with %d", tc.name, format, want), func(t *testing.T) {
				workDir := t.TempDir()
				writeConfig(t, workDir, "reco.yaml", tc.src)
				_, opts := newGitHubServer(t, githubtest.Routes(t, tc.routes))
				env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

				omittedCode, _, _ := runExecute(t, env, opts, "plan", "--format", format)
				code, _, stderr := runExecute(t, env, opts, "plan", "--detailed-exitcode", "--format", format)
				if code != want {
					t.Errorf("got exit code %d, want %d (stderr %q)", code, want, stderr)
				}
				if _, rest := cutProgressLog(t, stderr, tc.observed...); want != 1 && rest != "" {
					t.Errorf("got stderr %q, want no error line after the progress log", stderr)
				}
				if falseCode, _, _ := runExecute(t, env, opts, "plan", "--detailed-exitcode=false", "--format", format); falseCode != omittedCode {
					t.Errorf("--detailed-exitcode=false got exit code %d, want %d of the omitted option", falseCode, omittedCode)
				}
			})
		}
	}
}

//trace:checks FR-007 FR-014 QR-001
func TestPlan_JSON_Success(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts,
		"plan", "--format", "json")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if _, rest := cutProgressLog(t, stderr, "owner/repo"); rest != "" {
		t.Errorf("got stderr %q, want only the progress log line", stderr)
	}
	result := decodeSingleJSONObject(t, stdout)
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
		t.Errorf("stdout does not conform to the schema: %v", err)
	}
	if result["status"] != "succeeded" {
		t.Errorf("got status %v, want succeeded", result["status"])
	}
	if got := server.Requests(); len(got) != 1 || got[0].Method != http.MethodGet {
		t.Errorf("got requests %+v, want the one GET of the observation", got)
	}
	for _, token := range []string{ghEnvValue, githubEnvValue} {
		if strings.Contains(stdout+stderr, token) {
			t.Errorf("got output containing token %q", token)
		}
	}
}

// 適用不能な変更予定があっても、失敗結果ではなく変更計画の全体を書き、default と同じエラーを stderr に1件出す。
//
//trace:checks FR-006 FR-007 FR-014
func TestPlan_JSON_NotApplicable(t *testing.T) {
	notApplicable := planCases()[2]
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", notApplicable.src)
	_, opts := newGitHubServer(t, githubtest.Routes(t, notApplicable.routes))
	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

	_, _, defaultStderr := runExecute(t, env, opts, "plan")
	code, stdout, stderr := runExecute(t, env, opts, "plan", "--format", "json")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout)
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
		t.Errorf("stdout does not conform to the schema: %v", err)
	}
	if result["status"] != "not_applicable" {
		t.Errorf("got status %v, want not_applicable", result["status"])
	}
	_, rest := cutProgressLog(t, stderr, notApplicable.observed...)
	_, defaultRest := cutProgressLog(t, defaultStderr, notApplicable.observed...)
	records, defaultRecords := errorRecords(t, rest), errorRecords(t, defaultRest)
	if len(records) != 1 || len(defaultRecords) != 1 || records[0]["error"] != defaultRecords[0]["error"] {
		t.Errorf("got ERROR records %v, want the one record of the default format %v", records, defaultRecords)
	}
}

// 2件目の観測に失敗したら、1件目の変更計画を書かず、失敗したリポジトリを示す失敗結果だけを書く。
//
//trace:checks FR-004 FR-014 QR-001 QR-002
func TestPlan_JSON_ObservationFailure(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
	_, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":   {Status: http.StatusOK, Body: mismatchedRepositoryBody},
		"GET /repos/owner/second": {Status: http.StatusUnauthorized, Body: `{"message": "Bad credentials"}`},
	}))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, "plan", "--format", "json")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout)
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
		t.Errorf("stdout does not conform to the schema: %v", err)
	}
	if _, ok := result["repositories"]; ok {
		t.Errorf("got %v, want no change plan of the repository observed before the failure", result)
	}
	_, rest := cutProgressLog(t, stderr, "owner/repo", "owner/second")
	records := errorRecords(t, rest)
	if len(records) != 1 {
		t.Fatalf("got ERROR records %v, want one", records)
	}
	errorDetail, _ := result["error"].(map[string]any)
	want := map[string]any{"code": "observation_failed", "cause": "unauthorized", "repository": "owner/second", "message": records[0]["error"]}
	if !maps.Equal(errorDetail, want) {
		t.Errorf("got error %v, want %v", errorDetail, want)
	}
	if strings.Contains(stdout+stderr, ghEnvValue) {
		t.Errorf("got output containing the token")
	}
}

// 設定ファイルの誤りと宣言していないリポジトリの選択は、要求を送る前に、入力不正の失敗結果になる。
//
//trace:checks FR-001 FR-014
func TestPlan_JSON_InvalidInput(t *testing.T) {
	cases := []struct {
		name string
		src  string
		args []string
	}{
		{name: "missing configuration file", args: []string{"--config", "missing.yaml"}},
		{name: "configuration rejected by the input validation", src: "repositories: []\n"},
		{name: "--repo that is not declared", src: declaredRepository, args: []string{"--repo", "owner/other"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			if tc.src != "" {
				writeConfig(t, workDir, "reco.yaml", tc.src)
			}
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
			args := append([]string{"plan", "--format", "json"}, tc.args...)

			code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			result := decodeSingleJSONObject(t, stdout)
			if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
				t.Errorf("stdout does not conform to the schema: %v", err)
			}
			records := errorRecords(t, stderr)
			if len(records) != 1 {
				t.Fatalf("got ERROR records %v, want one", records)
			}
			errorDetail, _ := result["error"].(map[string]any)
			if want := map[string]any{"code": "invalid_input", "message": records[0]["error"]}; !maps.Equal(errorDetail, want) {
				t.Errorf("got error %v, want %v", errorDetail, want)
			}
			if got := server.Requests(); len(got) != 0 {
				t.Errorf("got %d requests, want none", len(got))
			}
		})
	}
}

//trace:checks FR-003 FR-014
func TestPlan_JSON_CredentialsUnavailable(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

	code, stdout, _ := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(nil)}, opts, "plan", "--format", "json")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout)
	if errorDetail, _ := result["error"].(map[string]any); errorDetail["code"] != "credentials_unavailable" {
		t.Errorf("got %v, want the credentials_unavailable failure result", result)
	}
	if got := server.Requests(); len(got) != 0 {
		t.Errorf("got %d requests, want none", len(got))
	}
}

// 3件目は stub に登録せず、要求が届けば stub がテストを失敗させる。
//
//trace:checks FR-008
func TestPlan_SecondObservationFailure(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories+"  - name: owner/third\n    general:\n      allow_auto_merge: true\n")
	server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":   {Status: http.StatusOK, Body: mismatchedRepositoryBody},
		"GET /repos/owner/second": {Status: http.StatusUnauthorized, Body: `{"message": "Bad credentials"}`},
	}))

	code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, "plan")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want empty", stdout)
	}
	// 進行ログの行も、観測を始めた2件ぶんだけ出る。3件目の行が出れば、エラーの記録として読めずに失敗する
	_, rest := cutProgressLog(t, stderr, "owner/repo", "owner/second")
	records := errorRecords(t, rest)
	if len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Fatalf("got ERROR records %v, want one command failed record", records)
	}
	if msg, _ := records[0]["error"].(string); !strings.Contains(msg, "owner/second") {
		t.Errorf("got error %q, want it to contain the failed repository", msg)
	}
	if got := server.Requests(); len(got) != 2 {
		t.Errorf("got requests %+v, want the first two GETs only", got)
	}
}

// planCases は、変更不要、変更予定のないリポジトリを含む複数のリポジトリ、適用不能な変更予定のそれぞれの組を返す。
// 適用不能な組は三つ目に置く。TestPlan_JSON_NotApplicable が使うため。
func planCases() []planCase {
	return []planCase{
		{
			name:     "no changes",
			src:      declaredRepository,
			routes:   map[string]githubtest.Response{"GET /repos/owner/repo": {Status: http.StatusOK, Body: repositoryBody}},
			observed: []string{"owner/repo"},
		},
		{
			name: "two repositories, the first without changes",
			src:  declaredTwoRepositories,
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo":   {Status: http.StatusOK, Body: repositoryBody},
				"GET /repos/owner/second": {Status: http.StatusOK, Body: mismatchedRepositoryBody},
			},
			observed: []string{"owner/repo", "owner/second"},
		},
		{
			name: "a change that is not applicable and one that is",
			src:  "repositories:\n  - name: owner/repo\n    general:\n      allow_auto_merge: true\n    actions:\n      permissions:\n        sha_pinning_required: true\n",
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo":                     {Status: http.StatusOK, Body: mismatchedRepositoryBody},
				"GET /repos/owner/repo/actions/permissions": {Status: http.StatusOK, Body: githubtest.ActionsDisabledBody},
			},
			observed: []string{"owner/repo"},
		},
	}
}

func withoutTime(records []map[string]any) []map[string]any {
	for _, r := range records {
		delete(r, "time")
	}
	return records
}
