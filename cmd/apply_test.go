package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
)

// appliedRepositoryBody は、宣言の期待値 true に更新されたあとの観測結果。
var appliedRepositoryBody = githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, Admin: true}.JSON()

// streamWrite は、taggedWriter が記録した一回の書き込み。
type streamWrite struct {
	stream, text string
}

//trace:checks FR-008 FR-002
func TestApply_NoChanges(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "sub/custom.yaml", declaredTwoRepositories)
	server, opts := newGitHubServer(t, githubtest.OK(appliedRepositoryBody))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply", "--config", "sub/custom.yaml", "--repo", "owner/second")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "No changes.") {
		t.Errorf("got stdout %q, want No changes.", stdout)
	}
	if stderr != "" {
		t.Errorf("got stderr %q, want no approval prompt", stderr)
	}
	got := server.Requests()
	if len(got) != 1 || got[0].Method != http.MethodGet || got[0].Path != "/repos/owner/second" {
		t.Errorf("got requests %+v, want one GET /repos/owner/second", got)
	}
}

//trace:checks FR-009 FR-011 QR-001
func TestApply_Approved(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.Sequence(t,
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
	))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "owner/repo: completed") {
		t.Errorf("got stdout %q, want owner/repo: completed", stdout)
	}
	if stderr != approvalPrompt {
		t.Errorf("got stderr %q, want only the approval prompt", stderr)
	}
	got := server.Requests()
	want := []string{http.MethodGet, http.MethodGet, http.MethodPatch, http.MethodGet}
	if !slices.Equal(server.Methods(), want) {
		t.Errorf("got requests %+v, want methods %v", got, want)
	}
	for _, r := range got {
		if !strings.Contains(r.Authorization, ghEnvValue) {
			t.Errorf("got request %+v, want GH_TOKEN in Authorization", r)
		}
	}
	for _, token := range []string{ghEnvValue, githubEnvValue} {
		if strings.Contains(stdout+stderr, token) {
			t.Errorf("got output containing token %q", token)
		}
	}
}

// TestApply_ApprovedWithWorkflowPermissions は、PATCH と PUT が混ざる承認済みの実行の配線を確かめる。
//
//trace:checks FR-011
func TestApply_ApprovedWithWorkflowPermissions(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
    actions:
      workflow_permissions:
        default_workflow_permissions: read
`)
	writePermissionsBody := githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "write"}.JSON()
	server, opts := newGitHubServer(t, githubtest.Sequence(t,
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: writePermissionsBody},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: writePermissionsBody},
		githubtest.Response{Status: http.StatusNoContent, Body: ""},
		githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: workflowPermissionsBody},
	))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "owner/repo: completed") {
		t.Errorf("got stdout %q, want owner/repo: completed", stdout)
	}
	repo, workflow := "/repos/owner/repo", "/repos/owner/repo/actions/permissions/workflow"
	want := []githubtest.Request{
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: workflow},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodPatch, Path: repo}, {Method: http.MethodGet, Path: repo},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: workflow}, {Method: http.MethodPut, Path: workflow},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: workflow},
	}
	got := server.Requests()
	if len(got) != len(want) {
		t.Fatalf("got requests %+v, want %d requests", got, len(want))
	}
	for i, r := range got {
		if r.Method != want[i].Method || r.Path != want[i].Path {
			t.Errorf("got request %d %s %s, want %s %s", i, r.Method, r.Path, want[i].Method, want[i].Path)
		}
		if !strings.Contains(r.Authorization, ghEnvValue) {
			t.Errorf("got request %d %+v, want GH_TOKEN in Authorization", i, r)
		}
	}
}

// TestApply_ApprovedWithActionsPermissions は、Actions permissions の PUT を含む承認済みの実行の配線を確かめる。
//
//trace:checks FR-011
func TestApply_ApprovedWithActionsPermissions(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", `repositories:
  - name: owner/repo
    actions:
      permissions:
        allowed_actions: local_only
`)
	allBody := githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()
	localOnlyBody := githubtest.ActionsPermissionsBody{AllowedActions: "local_only"}.JSON()
	server, opts := newGitHubServer(t, githubtest.Sequence(t,
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: allBody},
		githubtest.Response{Status: http.StatusOK, Body: notConfiguredDefaultSetupBody},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: allBody},
		githubtest.Response{Status: http.StatusNoContent, Body: ""},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: localOnlyBody},
	))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "owner/repo: completed") {
		t.Errorf("got stdout %q, want owner/repo: completed", stdout)
	}
	repo, permissions := "/repos/owner/repo", "/repos/owner/repo/actions/permissions"
	want := []githubtest.Request{
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions}, {Method: http.MethodGet, Path: "/repos/owner/repo/code-scanning/default-setup"},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions}, {Method: http.MethodPut, Path: permissions},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions},
	}
	got := server.Requests()
	if len(got) != len(want) {
		t.Fatalf("got requests %+v, want %d requests", got, len(want))
	}
	for i, r := range got {
		if r.Method != want[i].Method || r.Path != want[i].Path {
			t.Errorf("got request %d %s %s, want %s %s", i, r.Method, r.Path, want[i].Method, want[i].Path)
		}
		if !strings.Contains(r.Authorization, ghEnvValue) {
			t.Errorf("got request %d %+v, want GH_TOKEN in Authorization", i, r)
		}
	}
}

// TestApply_ApprovedWithTwoUpdates は、Actions permissions と Selected actions の二つの PUT を含む承認済みの実行の配線を確かめる。
// 応答の数は観測し直しを求めない数だけ渡すため、待機が更新要求の間隔の一回だけであることは、待機が apply に届いていることを示す。
//
//trace:checks FR-011
func TestApply_ApprovedWithTwoUpdates(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", `repositories:
  - name: owner/repo
    actions:
      permissions:
        allowed_actions: selected
        selected_actions:
          github_owned_allowed: true
          verified_allowed: false
          patterns_allowed: ["example/*"]
`)
	allBody := githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()
	setBackBody := githubtest.SelectedActionsBody{GitHubOwnedAllowed: true}.JSON()
	server, opts := newGitHubServer(t, githubtest.Sequence(t,
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: allBody},
		githubtest.Response{Status: http.StatusOK, Body: notConfiguredDefaultSetupBody},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: allBody}, githubtest.Response{Status: http.StatusNoContent, Body: ""},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: actionsPermissionsBody}, githubtest.Response{Status: http.StatusOK, Body: setBackBody},
		githubtest.Response{Status: http.StatusNoContent, Body: ""},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: actionsPermissionsBody}, githubtest.Response{Status: http.StatusOK, Body: selectedActionsBody},
	))
	var delays []time.Duration
	after := func(d time.Duration) <-chan time.Time {
		delays = append(delays, d)
		return elapsedAtOnce(d)
	}

	var stdout, stderr bytes.Buffer
	env := Environment{
		Stdout: &stdout, Stderr: &stderr, WorkDir: workDir,
		Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true,
	}
	if code := execute(context.Background(), []string{"apply"}, env, dependencies{after: after, githubOptions: opts}); code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "owner/repo: completed") {
		t.Errorf("got stdout %q, want owner/repo: completed", stdout.String())
	}
	if want := []time.Duration{time.Second}; !slices.Equal(delays, want) {
		t.Errorf("got delays %v, want %v", delays, want)
	}
	repo, permissions, selected := "/repos/owner/repo", "/repos/owner/repo/actions/permissions", "/repos/owner/repo/actions/permissions/selected-actions"
	want := []githubtest.Request{
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions}, {Method: http.MethodGet, Path: "/repos/owner/repo/code-scanning/default-setup"},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions}, {Method: http.MethodPut, Path: permissions},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions}, {Method: http.MethodGet, Path: selected}, {Method: http.MethodPut, Path: selected},
		{Method: http.MethodGet, Path: repo}, {Method: http.MethodGet, Path: permissions}, {Method: http.MethodGet, Path: selected},
	}
	got := server.Requests()
	if len(got) != len(want) {
		t.Fatalf("got requests %+v, want %d requests", got, len(want))
	}
	for i, r := range got {
		if r.Method != want[i].Method || r.Path != want[i].Path {
			t.Errorf("got request %d %s %s, want %s %s", i, r.Method, r.Path, want[i].Method, want[i].Path)
		}
		if !strings.Contains(r.Authorization, ghEnvValue) {
			t.Errorf("got request %d %+v, want GH_TOKEN in Authorization", i, r)
		}
	}
}

//trace:checks FR-009 INV-003
func TestApply_NotApproved(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		stdin      io.Reader
		terminal   bool
		wantPrompt string
	}{
		{name: "y from standard input that is not a terminal does not update", args: []string{"apply"}, stdin: strings.NewReader("y\n"), terminal: false, wantPrompt: ""},
		{name: "n from the terminal does not update", args: []string{"apply"}, stdin: strings.NewReader("n\n"), terminal: true, wantPrompt: approvalPrompt},
		{name: "--auto-approve=false asks for interactive approval", args: []string{"apply", "--auto-approve=false"}, stdin: strings.NewReader("n\n"), terminal: true, wantPrompt: approvalPrompt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: tc.stdin, StdinIsTerminal: tc.terminal}
			code, stdout, stderr := runExecute(t, env, opts, tc.args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if !strings.Contains(stdout, "general.allow_auto_merge: false -> true") {
				t.Errorf("got stdout %q, want the change plan", stdout)
			}
			log, ok := strings.CutPrefix(stderr, tc.wantPrompt)
			if !ok {
				t.Errorf("got stderr %q, want it to start with %q", stderr, tc.wantPrompt)
			}
			records := errorRecords(t, log)
			if len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Errorf("got error records %v, want one command failed", records)
			}
			if got := server.Methods(); slices.Contains(got, http.MethodPatch) {
				t.Errorf("got requests %v, want no PATCH", got)
			}
		})
	}
}

// taggedWriter は、stdout と stderr に渡し、ストリームをまたいだ書き込みの順を一つの並びに残す。
type taggedWriter struct {
	stream string
	writes *[]streamWrite
}

func (w taggedWriter) Write(p []byte) (int, error) {
	*w.writes = append(*w.writes, streamWrite{stream: w.stream, text: string(p)})
	return len(p), nil
}

// TestApply_SideEffectOnStdoutBeforeApprovalPrompt は、副作用を伴う変更計画で、Side effect: を stdout に、
// 承認プロンプトを stderr に、この順で書くことを確かめる。
//
//trace:checks FR-009 INV-001 INV-003
func TestApply_SideEffectOnStdoutBeforeApprovalPrompt(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", `repositories:
  - name: owner/repo
    actions:
      permissions:
        allowed_actions: all
`)
	server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":                                      {Status: http.StatusOK, Body: repositoryBody},
		"GET /repos/owner/repo/actions/permissions":                  {Status: http.StatusOK, Body: actionsPermissionsBody},
		"GET /repos/owner/repo/actions/permissions/selected-actions": {Status: http.StatusOK, Body: selectedActionsBody},
		"GET /repos/owner/repo/code-scanning/default-setup":          {Status: http.StatusOK, Body: notConfiguredDefaultSetupBody},
	}))
	var writes []streamWrite
	env := Environment{
		WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("n\n"), StdinIsTerminal: true,
		Stdout: taggedWriter{stream: "stdout", writes: &writes}, Stderr: taggedWriter{stream: "stderr", writes: &writes},
	}

	if code := execute(context.Background(), []string{"apply"}, env, dependencies{after: elapsedAtOnce, githubOptions: opts}); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	sideEffect := slices.IndexFunc(writes, func(w streamWrite) bool { return w.stream == "stdout" && strings.Contains(w.text, "Side effect:") })
	prompt := slices.IndexFunc(writes, func(w streamWrite) bool { return w.stream == "stderr" && strings.Contains(w.text, approvalPrompt) })
	if sideEffect < 0 || prompt < 0 || sideEffect > prompt {
		t.Errorf("got writes %+v, want Side effect: on stdout before the approval prompt on stderr", writes)
	}
	if got := server.Methods(); slices.Contains(got, http.MethodPut) {
		t.Errorf("got requests %v, want no PUT", got)
	}
}

// TestApply_PlannedChangeNoteOnStdoutBeforeApprovalPrompt は、変更予定の注記を伴う変更計画で、Note: を stdout に、
// 承認プロンプトを stderr に、この順で書き、承認が拒否されたら更新要求を送らないことを確かめる。
//
//trace:checks FR-009 INV-003
func TestApply_PlannedChangeNoteOnStdoutBeforeApprovalPrompt(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", `repositories:
  - name: owner/repo
    actions:
      fork_pr_workflows_private_repos:
        run_workflows_from_fork_pull_requests: true
        send_write_tokens_to_workflows: false
        send_secrets_and_variables: true
        require_approval_for_fork_pr_workflows: true
`)
	server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo": {Status: http.StatusOK, Body: githubtest.RepositoryBody{ID: 1, Private: true}.JSON()},
		"GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos": {Status: http.StatusOK, Body: githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()},
	}))
	var writes []streamWrite
	env := Environment{
		WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("n\n"), StdinIsTerminal: true,
		Stdout: taggedWriter{stream: "stdout", writes: &writes}, Stderr: taggedWriter{stream: "stderr", writes: &writes},
	}

	if code := execute(context.Background(), []string{"apply"}, env, dependencies{after: elapsedAtOnce, githubOptions: opts}); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	note := slices.IndexFunc(writes, func(w streamWrite) bool { return w.stream == "stdout" && strings.Contains(w.text, "Note:") })
	prompt := slices.IndexFunc(writes, func(w streamWrite) bool { return w.stream == "stderr" && strings.Contains(w.text, approvalPrompt) })
	if note < 0 || prompt < 0 || note > prompt {
		t.Errorf("got writes %+v, want Note: on stdout before the approval prompt on stderr", writes)
	}
	if got := server.Methods(); slices.Contains(got, http.MethodPut) {
		t.Errorf("got requests %v, want no PUT", got)
	}
}

//trace:checks INV-003
func TestApply_CanceledWhileWaitingForApproval(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })

	var stdout, stderr bytes.Buffer
	env := Environment{
		Stdout: &stdout, Stderr: &stderr, WorkDir: workDir,
		Getenv:          fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}),
		Stdin:           blockingReader{cancel: cancel, done: done},
		StdinIsTerminal: true,
	}
	if code := execute(ctx, []string{"apply"}, env, dependencies{after: elapsedAtOnce, githubOptions: opts}); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if got := server.Methods(); slices.Contains(got, http.MethodPatch) {
		t.Errorf("got requests %v, want no PATCH", got)
	}
}

// TestApply_ApprovedMultipleRepositories は、--repo を省略して2件を選んだ apply が、承認を一度だけ求め、
// 宣言順に一つずつ更新し、対象リポジトリのあいだで更新要求の間隔を待つ配線を確かめる。
// 応答の数は観測し直しを求めない数だけ渡すため、待機が一回であることは、間隔が対象リポジトリをまたいで apply に届いていることを示す。
//
//trace:checks FR-009 FR-011 INV-003
func TestApply_ApprovedMultipleRepositories(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
	mismatchedSecond := githubtest.RepositoryBody{ID: 2, Admin: true}.JSON()
	appliedSecond := githubtest.RepositoryBody{ID: 2, AllowAutoMerge: true, Admin: true}.JSON()
	server, opts := newGitHubServer(t, githubtest.Sequence(t,
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: mismatchedSecond},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody}, githubtest.Response{Status: http.StatusOK, Body: appliedRepositoryBody},
		githubtest.Response{Status: http.StatusOK, Body: mismatchedSecond}, githubtest.Response{Status: http.StatusOK, Body: appliedSecond}, githubtest.Response{Status: http.StatusOK, Body: appliedSecond},
	))
	var delays []time.Duration
	after := func(d time.Duration) <-chan time.Time {
		delays = append(delays, d)
		return elapsedAtOnce(d)
	}

	var stdout, stderr bytes.Buffer
	env := Environment{
		Stdout: &stdout, Stderr: &stderr, WorkDir: workDir,
		Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true,
	}
	if code := execute(context.Background(), []string{"apply"}, env, dependencies{after: after, githubOptions: opts}); code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr.String())
	}
	if stderr.String() != approvalPrompt {
		t.Errorf("got stderr %q, want the approval prompt once", stderr.String())
	}
	for _, want := range []string{"owner/repo: completed\n  owner/second: completed\n", "Repositories completed: 2"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("got stdout %q, want it to contain %q", stdout.String(), want)
		}
	}
	if want := []time.Duration{time.Second}; !slices.Equal(delays, want) {
		t.Errorf("got delays %v, want %v", delays, want)
	}
	first, second := "/repos/owner/repo", "/repos/owner/second"
	want := []githubtest.Request{
		{Method: http.MethodGet, Path: first}, {Method: http.MethodGet, Path: second},
		{Method: http.MethodGet, Path: first}, {Method: http.MethodPatch, Path: first}, {Method: http.MethodGet, Path: first},
		{Method: http.MethodGet, Path: second}, {Method: http.MethodPatch, Path: second}, {Method: http.MethodGet, Path: second},
	}
	got := server.Requests()
	if len(got) != len(want) {
		t.Fatalf("got requests %+v, want %d requests", got, len(want))
	}
	for i, r := range got {
		if r.Method != want[i].Method || r.Path != want[i].Path {
			t.Errorf("got request %d %s %s, want %s %s", i, r.Method, r.Path, want[i].Method, want[i].Path)
		}
		if !strings.Contains(r.Authorization, ghEnvValue) {
			t.Errorf("got request %d %+v, want GH_TOKEN in Authorization", i, r)
		}
	}
}

// 2件目の観測が失敗すると、変更計画を示さず、承認を求めず、更新要求を送らない。
//
//trace:checks INV-002 FR-008
func TestApply_SecondObservationFailureFailsBeforeApproval(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
	server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":   {Status: http.StatusOK, Body: mismatchedRepositoryBody},
		"GET /repos/owner/second": {Status: http.StatusInternalServerError, Body: `{"message": "Server Error"}`},
	}))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want no change plan", stdout)
	}
	if strings.Contains(stderr, approvalPrompt) {
		t.Errorf("got stderr with the approval prompt, want none")
	}
	if records := errorRecords(t, stderr); len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Errorf("got ERROR records %v, want one command failed record", records)
	}
	if got := server.Methods(); !slices.Equal(got, []string{http.MethodGet, http.MethodGet}) {
		t.Errorf("got requests %v, want the two observation GETs only", got)
	}
}

// --repo を省略して選んだ全リポジトリが変更不要なら、承認を求めずに正常終了する。
//
//trace:checks FR-008
func TestApply_NoChangesForAllRepositories(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
	server, opts := newGitHubServer(t, githubtest.OK(appliedRepositoryBody))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if want := "No changes.\nRepositories checked: 2\n"; stdout != want {
		t.Errorf("got stdout %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("got stderr %q, want no approval prompt", stderr)
	}
	if got := server.Methods(); !slices.Equal(got, []string{http.MethodGet, http.MethodGet}) {
		t.Errorf("got requests %v, want the two observation GETs only", got)
	}
}

//trace:checks INV-002 FR-003
func TestApply_FailsBeforeApproval(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		getenv map[string]string
		status int
	}{
		{name: "empty --config", args: []string{"apply", "--config", ""}, getenv: map[string]string{"GH_TOKEN": ghEnvValue}, status: http.StatusOK},
		{name: "positional argument", args: []string{"apply", "extra"}, getenv: map[string]string{"GH_TOKEN": ghEnvValue}, status: http.StatusOK},
		{name: "token missing", args: []string{"apply"}, getenv: map[string]string{}, status: http.StatusOK},
		{name: "observation failure", args: []string{"apply"}, getenv: map[string]string{"GH_TOKEN": ghEnvValue}, status: http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name+" fails without asking for approval", func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			server, opts := newGitHubServer(t, githubtest.Response{Status: tc.status, Body: mismatchedRepositoryBody})

			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(tc.getenv), Stdin: unreadableReader{t}, StdinIsTerminal: true}
			code, stdout, stderr := runExecute(t, env, opts, tc.args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if strings.Contains(stdout+stderr, approvalPrompt) {
				t.Errorf("got output with the approval prompt, want none")
			}
			if records := errorRecords(t, stderr); len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Errorf("got error records %v, want one command failed", records)
			}
			if got := server.Methods(); slices.Contains(got, http.MethodPatch) {
				t.Errorf("got requests %v, want no PATCH", got)
			}
		})
	}
}

// declaredAllActions は、Actions permissions を selected から all へ変え、Selected actions を失う副作用を伴う変更計画を作る宣言。
const declaredAllActions = `repositories:
  - name: owner/repo
    actions:
      permissions:
        allowed_actions: all
`

// newAllActionsServer は、declaredAllActions の変更を受け付ける GitHub の stub を立てる。
// 承認方法を比べるテストが同じ応答を両方の実行に返せるよう、応答を要求の順ではなく更新の前後で決める。
func newAllActionsServer(t *testing.T) (*githubtest.Server, []github.Option) {
	t.Helper()
	var mu sync.Mutex
	permissions := actionsPermissionsBody
	routes := map[string]githubtest.Response{
		"GET /repos/owner/repo": githubtest.OK(repositoryBody),
		"GET /repos/owner/repo/actions/permissions/selected-actions": githubtest.OK(selectedActionsBody),
		"GET /repos/owner/repo/code-scanning/default-setup":          githubtest.OK(notConfiguredDefaultSetupBody),
		"PUT /repos/owner/repo/actions/permissions":                  {Status: http.StatusNoContent},
	}
	return newGitHubServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		line := r.Method + " " + r.URL.Path
		if line == "GET /repos/owner/repo/actions/permissions" {
			githubtest.OK(permissions).ServeHTTP(w, r)
			return
		}
		if line == "PUT /repos/owner/repo/actions/permissions" {
			permissions = githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()
		}
		githubtest.Routes(t, routes).ServeHTTP(w, r)
	}))
}

// TestApply_AutoApproved は、--auto-approve の apply が、標準入力を読まず、承認プロンプトの代わりに通知を stderr に書き、
// 対話承認で承認した実行と同じ変更計画、更新要求、変更結果になることを確かめる。副作用を伴う変更予定も自動承認で実行する。
//
//trace:checks FR-009 INV-003
func TestApply_AutoApproved(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredAllActions)
	interactive, interactiveOpts := newAllActionsServer(t)
	interactiveEnv := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true}
	code, wantStdout, stderr := runExecute(t, interactiveEnv, interactiveOpts, "apply")
	if code != 0 {
		t.Fatalf("got exit code %d for interactive approval, want 0 (stderr %q)", code, stderr)
	}

	cases := []struct {
		name     string
		terminal bool
	}{
		{name: "standard input is a terminal", terminal: true},
		{name: "standard input is not a terminal", terminal: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, opts := newAllActionsServer(t)
			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: tc.terminal}
			code, stdout, stderr := runExecute(t, env, opts, "apply", "--auto-approve")
			if code != 0 {
				t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
			}
			if stderr != autoApprovalNotice {
				t.Errorf("got stderr %q, want only the auto-approval notice", stderr)
			}
			if stdout != wantStdout {
				t.Errorf("got stdout %q, want the same as interactive approval %q", stdout, wantStdout)
			}
			if !strings.Contains(stdout, "Side effect:") || !strings.Contains(stdout, "owner/repo: completed") {
				t.Errorf("got stdout %q, want the side effect in the change plan and the repository completed", stdout)
			}
			if !slices.Equal(server.RequestLines(), interactive.RequestLines()) || !reflect.DeepEqual(server.Bodies(), interactive.Bodies()) {
				t.Errorf("got requests %v, want the same requests as interactive approval %v", server.Requests(), interactive.Requests())
			}
		})
	}
}

// TestApply_AutoApproveNoChanges は、変更不要の --auto-approve の apply が、通知を書かずに正常終了することを確かめる。
// 通知を承認の関数の外で書く配線の誤りは、承認へ進まない実行でだけ現れる。
//
//trace:checks FR-008 FR-009
func TestApply_AutoApproveNoChanges(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(appliedRepositoryBody))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply", "--auto-approve")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "No changes.") {
		t.Errorf("got stdout %q, want No changes.", stdout)
	}
	if stderr != "" {
		t.Errorf("got stderr %q, want no auto-approval notice", stderr)
	}
	if got := server.Methods(); !slices.Equal(got, []string{http.MethodGet}) {
		t.Errorf("got requests %v, want the observation GET only", got)
	}
}

// cancelingWriter は、書き込みを受けたら cancel を呼び、書き込みには成功する出力先。
type cancelingWriter struct{ cancel context.CancelFunc }

func (w cancelingWriter) Write(p []byte) (int, error) {
	w.cancel()
	return len(p), nil
}

// TestApply_AutoApproveInterruptedBeforeNoticeWritesNoNotice は、変更計画の提示中に中断を受けた --auto-approve の apply が、
// 承認したと伝える通知を書かず、更新要求を送らないことを確かめる。
//
//trace:checks FR-009 INV-003
func TestApply_AutoApproveInterruptedBeforeNoticeWritesNoNotice(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var stderr bytes.Buffer
	env := Environment{
		Stdout: cancelingWriter{cancel: cancel}, Stderr: &stderr, WorkDir: workDir,
		Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: true,
	}
	if code := execute(ctx, []string{"apply", "--auto-approve"}, env, dependencies{after: elapsedAtOnce, githubOptions: opts}); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if strings.Contains(stderr.String(), autoApprovalNotice) {
		t.Errorf("got stderr %q, want no auto-approval notice", stderr.String())
	}
	if got := server.Methods(); !slices.Equal(got, []string{http.MethodGet}) {
		t.Errorf("got requests %v, want the observation GET only", got)
	}
}

// TestApply_JSON_AutoApproved は、--auto-approve --format json の apply が、人が読む変更計画と通知を stderr に、
// 一つの JSON オブジェクトだけを stdout に書き、承認方法を自動承認と示すことを確かめる。
//
//trace:checks FR-009 FR-013 FR-014 INV-003 QR-002
func TestApply_JSON_AutoApproved(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredAllActions)
	server, opts := newAllActionsServer(t)

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: false}
	code, stdout, stderr := runExecute(t, env, opts, "apply", "--auto-approve", "--format", "json")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	result := decodeSingleJSONObject(t, stdout)
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
		t.Errorf("stdout does not conform to the schema: %v", err)
	}
	if want := map[string]any{"method": "automatic", "result": "approved"}; result["status"] != "succeeded" || !reflect.DeepEqual(result["approval"], want) {
		t.Errorf("got status %v approval %v, want succeeded %v", result["status"], result["approval"], want)
	}
	for _, want := range []string{"Repository: owner/repo", "Side effect:", autoApprovalNotice} {
		if !strings.Contains(stderr, want) {
			t.Errorf("got stderr %q, want it to contain %q", stderr, want)
		}
	}
	if strings.Index(stderr, "Repository: owner/repo") > strings.Index(stderr, autoApprovalNotice) {
		t.Errorf("got stderr %q, want the change plan before the notice", stderr)
	}
	if !slices.Contains(server.RequestLines(), "PUT /repos/owner/repo/actions/permissions") {
		t.Errorf("got requests %v, want the update", server.RequestLines())
	}
}

// TestApply_JSON_InteractiveApproval は、JSON モードでも対話承認を標準入力から受け付け、承認プロンプトを stderr に書き、承認方法を対話承認と示すことを確かめる。
//
//trace:checks FR-009 FR-014 INV-003
func TestApply_JSON_InteractiveApproval(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredAllActions)
	_, opts := newAllActionsServer(t)

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true}
	code, stdout, stderr := runExecute(t, env, opts, "apply", "--format", "json")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	result := decodeSingleJSONObject(t, stdout)
	if want := map[string]any{"method": "interactive", "result": "approved"}; !reflect.DeepEqual(result["approval"], want) {
		t.Errorf("got approval %v, want %v", result["approval"], want)
	}
	if !strings.HasSuffix(stderr, approvalPrompt) {
		t.Errorf("got stderr %q, want the change plan followed by the approval prompt", stderr)
	}
}

// TestApply_JSON_NotApproved は、JSON モードで承認が成立しなかった実行が、更新要求を送らず、default と同じ終了コードで、
// 承認の結果と承認が得られない形を示すことを確かめる。
//
//trace:checks FR-009 FR-014 INV-003
func TestApply_JSON_NotApproved(t *testing.T) {
	cases := []struct {
		name       string
		stdin      io.Reader
		terminal   bool
		wantReason string
	}{
		{name: "declined", stdin: strings.NewReader("n\n"), terminal: true, wantReason: "declined"},
		{name: "standard input that is not a terminal", stdin: strings.NewReader("y\n"), terminal: false, wantReason: "terminal_unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name+" is not_approved with "+tc.wantReason, func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: tc.stdin, StdinIsTerminal: tc.terminal}
			code, stdout, stderr := runExecute(t, env, opts, "apply", "--format", "json")
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			result := decodeSingleJSONObject(t, stdout)
			if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
				t.Errorf("stdout does not conform to the schema: %v", err)
			}
			want := map[string]any{"method": "interactive", "result": "not_approved", "reason": tc.wantReason}
			if result["status"] != "not_approved" || !reflect.DeepEqual(result["approval"], want) {
				t.Errorf("got status %v approval %v, want not_approved %v", result["status"], result["approval"], want)
			}
			i := strings.Index(stderr, `{"time"`)
			if i < 0 || !strings.Contains(stderr[:i], "general.allow_auto_merge: false -> true") {
				t.Fatalf("got stderr %q, want the change plan followed by the error record", stderr)
			}
			if records := errorRecords(t, stderr[i:]); len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Errorf("got error records %v, want one command failed", records)
			}
			if got := server.Methods(); slices.Contains(got, http.MethodPatch) {
				t.Errorf("got requests %v, want no PATCH", got)
			}
		})
	}
}

// TestApply_JSON_CanceledWhileWaitingForApproval は、承認待ちの中断が、失敗結果ではなく承認の結果 (不成立、中断) として書かれることを確かめる。
//
//trace:checks FR-014 INV-003
func TestApply_JSON_CanceledWhileWaitingForApproval(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })

	var stdout, stderr bytes.Buffer
	env := Environment{
		Stdout: &stdout, Stderr: &stderr, WorkDir: workDir,
		Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: blockingReader{cancel: cancel, done: done}, StdinIsTerminal: true,
	}
	if code := execute(ctx, []string{"apply", "--format", "json"}, env, dependencies{after: elapsedAtOnce, githubOptions: opts}); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout.String())
	if want := map[string]any{"method": "interactive", "result": "not_approved", "reason": "interrupted"}; result["status"] != "not_approved" || !reflect.DeepEqual(result["approval"], want) {
		t.Errorf("got status %v approval %v, want not_approved %v", result["status"], result["approval"], want)
	}
	if got := server.Methods(); slices.Contains(got, http.MethodPatch) {
		t.Errorf("got requests %v, want no PATCH", got)
	}
}

// TestApply_JSON_PresentationFailure は、stderr に変更計画を書けない JSON モードの apply が、更新要求を送らず、
// presentation_failed の失敗結果を stdout に書くことを確かめる。
//
//trace:checks FR-014 INV-003
func TestApply_JSON_PresentationFailure(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredRepository)
	server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

	var stdout bytes.Buffer
	env := Environment{
		Stdout: &stdout, Stderr: failingWriter{err: errors.New("stderr closed")}, WorkDir: workDir,
		Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}, StdinIsTerminal: true,
	}
	if code := execute(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, testDependencies(opts)); code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout.String())
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
		t.Errorf("stdout does not conform to the schema: %v", err)
	}
	if detail, _ := result["error"].(map[string]any); result["status"] != "errored" || detail["code"] != "presentation_failed" {
		t.Errorf("got status %v error %v, want errored with presentation_failed", result["status"], result["error"])
	}
	if got := server.Methods(); !slices.Equal(got, []string{http.MethodGet}) {
		t.Errorf("got requests %v, want the observation GET only", got)
	}
}

// TestApply_FormatDefaultIsUnchanged は、--format default が、オプションを省いた apply と同じ stdout、stderr、終了コードになることを確かめる。
//
//trace:checks FR-014
func TestApply_FormatDefaultIsUnchanged(t *testing.T) {
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredAllActions)
	run := func(args ...string) (int, string, string) {
		_, opts := newAllActionsServer(t)
		env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: strings.NewReader("y\n"), StdinIsTerminal: true}
		return runExecute(t, env, opts, args...)
	}

	omittedCode, omittedStdout, omittedStderr := run("apply")
	code, stdout, stderr := run("apply", "--format", "default")
	if code != omittedCode || stdout != omittedStdout || stderr != omittedStderr {
		t.Errorf("--format default got (%d, %q, %q), want the same as the omitted option (%d, %q, %q)", code, stdout, stderr, omittedCode, omittedStdout, omittedStderr)
	}
}

// applyAgreementCase は、default と JSON の apply を同じ応答で突き合わせる場面。
type applyAgreementCase struct {
	name string
	// newServer は、場面の応答を返す GitHub の stub を、実行ごとに新しく立てる。
	newServer func(t *testing.T) (*githubtest.Server, []github.Option)
}

// TestApply_JSONAgreesWithDefault は、同じ設定宣言と同じ応答に対し、default と JSON が、同じ更新要求の列と終了コードになり、
// 対象リポジトリの結果区分が食い違わないことを確かめる。結果区分の規則は同じ記録から導くため、片方だけを変えたときに検出する。
//
//trace:checks FR-013 FR-014
func TestApply_JSONAgreesWithDefault(t *testing.T) {
	cases := []applyAgreementCase{
		{name: "completed", newServer: newAllActionsServer},
		{name: "rejected update", newServer: func(t *testing.T) (*githubtest.Server, []github.Option) {
			return newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET /repos/owner/repo":                                      githubtest.OK(repositoryBody),
				"GET /repos/owner/repo/actions/permissions":                  githubtest.OK(actionsPermissionsBody),
				"GET /repos/owner/repo/actions/permissions/selected-actions": githubtest.OK(selectedActionsBody),
				"GET /repos/owner/repo/code-scanning/default-setup":          githubtest.OK(notConfiguredDefaultSetupBody),
				"PUT /repos/owner/repo/actions/permissions":                  {Status: http.StatusForbidden, Body: `{"message": "Forbidden"}`},
			}))
		}},
	}
	resultLine := regexp.MustCompile(`(?m)^  owner/repo: (completed|failed|not attempted|no change needed)$`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredAllActions)
			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue}), Stdin: unreadableReader{t}}

			shownServer, shownOpts := tc.newServer(t)
			shownCode, shown, _ := runExecute(t, env, shownOpts, "apply", "--auto-approve")
			writtenServer, writtenOpts := tc.newServer(t)
			writtenCode, written, _ := runExecute(t, env, writtenOpts, "apply", "--auto-approve", "--format", "json")

			if writtenCode != shownCode {
				t.Errorf("exit code: JSON %d, default %d", writtenCode, shownCode)
			}
			if !slices.Equal(writtenServer.RequestLines(), shownServer.RequestLines()) || !reflect.DeepEqual(writtenServer.Bodies(), shownServer.Bodies()) {
				t.Errorf("requests: JSON %v, default %v", writtenServer.RequestLines(), shownServer.RequestLines())
			}
			m := resultLine.FindStringSubmatch(shown)
			if m == nil {
				t.Fatalf("the default format %q has no result line of owner/repo", shown)
			}
			result := decodeSingleJSONObject(t, written)
			repositories, _ := result["repositories"].([]any)
			if len(repositories) != 1 {
				t.Fatalf("got repositories %v, want one", result["repositories"])
			}
			changes, _ := repositories[0].(map[string]any)["logical_changes"].([]any)
			if len(changes) != 1 {
				t.Fatalf("got logical changes %v, want one", changes)
			}
			if got := changes[0].(map[string]any)["result"]; strings.ReplaceAll(fmt.Sprint(got), "_", " ") != m[1] {
				t.Errorf("result: JSON %v, default %q", got, m[1])
			}
			if (result["status"] == "succeeded") != strings.Contains(shown, "Apply complete.") {
				t.Errorf("JSON status %v, default %q", result["status"], shown)
			}
		})
	}
}

// TestApply_JSON_DoesNotShowSecrets は、目印の文字列をトークンにし、GitHub の拒否の応答が目印を返す実行で、JSON に目印が現れないことを確かめる。
// JSON は論理的な設定変更ごとのエラーの文を出さないため、GitHub の応答の文は stdout に届かない。
//
//trace:checks QR-001
func TestApply_JSON_DoesNotShowSecrets(t *testing.T) {
	const tokenMarker, responseMarker = "marker-token-value", "marker-response-value"
	workDir := t.TempDir()
	writeConfig(t, workDir, "reco.yaml", declaredAllActions)
	_, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/repo":                                      githubtest.OK(repositoryBody),
		"GET /repos/owner/repo/actions/permissions":                  githubtest.OK(actionsPermissionsBody),
		"GET /repos/owner/repo/actions/permissions/selected-actions": githubtest.OK(selectedActionsBody),
		"GET /repos/owner/repo/code-scanning/default-setup":          githubtest.OK(notConfiguredDefaultSetupBody),
		"PUT /repos/owner/repo/actions/permissions":                  {Status: http.StatusUnprocessableEntity, Body: `{"message": "` + responseMarker + `"}`},
	}))

	env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": tokenMarker}), Stdin: unreadableReader{t}}
	code, stdout, stderr := runExecute(t, env, opts, "apply", "--auto-approve", "--format", "json")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if result := decodeSingleJSONObject(t, stdout); result["status"] != "not_completed" {
		t.Errorf("got status %v, want not_completed", result["status"])
	}
	for _, marker := range []string{tokenMarker, responseMarker} {
		if strings.Contains(stdout, marker) {
			t.Errorf("got stdout containing %q", marker)
		}
	}
	if strings.Contains(stderr, tokenMarker) {
		t.Errorf("got stderr containing the token")
	}
}
