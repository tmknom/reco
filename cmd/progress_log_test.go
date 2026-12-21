package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
)

// TestExecute_ProgressLog は、plan と apply が、計画時の観測の開始を対象リポジトリごとの1行として stderr に出すことを確かめる。
// 行は、出力形式とログレベルによらず同じで、stdout には出ない。
func TestExecute_ProgressLog(t *testing.T) {
	routes := map[string]githubtest.Response{
		"GET /repos/owner/repo":   {Status: http.StatusOK, Body: repositoryBody},
		"GET /repos/owner/second": {Status: http.StatusOK, Body: repositoryBody},
	}
	run := func(t *testing.T, args ...string) (stdout, stderr string) {
		t.Helper()
		workDir := t.TempDir()
		writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
		_, opts := newGitHubServer(t, githubtest.Routes(t, routes))
		code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, args...)
		if code != 0 {
			t.Fatalf("got exit code %d, want 0 (stderr %q)", code, stderr)
		}
		return stdout, stderr
	}

	_, planStderr := run(t, "plan")
	want, rest := cutProgressLog(t, planStderr, "owner/repo", "owner/second")
	if rest != "" {
		t.Fatalf("got stderr %q, want only one line for owner/repo and then one for owner/second", planStderr)
	}

	cases := []struct {
		name string
		args []string
	}{
		{name: "plan in JSON mode", args: []string{"plan", "--format", "json"}},
		{name: "plan with --log-level error", args: []string{"--log-level", "error", "plan"}},
		{name: "plan with --log-level debug", args: []string{"--log-level", "debug", "plan"}},
		{name: "apply in JSON mode", args: []string{"apply", "--auto-approve", "--format", "json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" writes the same lines to stderr only", func(t *testing.T) {
			stdout, stderr := run(t, tc.args...)

			_, withoutDebug := splitDebugRecords(stderr)
			got, _ := cutProgressLog(t, withoutDebug, "owner/repo", "owner/second")
			if !slices.Equal(got, want) {
				t.Errorf("got leading stderr lines %q, want %q", got, want)
			}
			for _, line := range want {
				if strings.Contains(stdout, line) {
					t.Errorf("got stdout %q, want it without the progress log line %q", stdout, line)
				}
			}
		})
	}
}

// TestExecute_NoProgressWithDebugLogLevel は、--no-progress が、--log-level debug の診断ログを止めずに、進行ログだけを止めることを確かめる。
func TestExecute_NoProgressWithDebugLogLevel(t *testing.T) {
	run := func(t *testing.T, args ...string) (debug []map[string]any, rest string) {
		t.Helper()
		workDir := t.TempDir()
		writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
		_, opts := newGitHubServer(t, githubtest.OK(repositoryBody))
		code, _, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, args...)
		if code != 0 {
			t.Fatalf("got exit code %d, want 0 (stderr %q)", code, stderr)
		}
		return splitDebugRecords(stderr)
	}

	wantDebug, shown := run(t, "--log-level", "debug", "plan")
	if len(wantDebug) == 0 || shown == "" {
		t.Fatalf("got %d DEBUG records and the other stderr %q, want both the diagnostic log and the progress log", len(wantDebug), shown)
	}

	debug, rest := run(t, "--log-level", "debug", "plan", "--no-progress")

	if len(debug) != len(wantDebug) {
		t.Errorf("got %d DEBUG records, want %d of the run without --no-progress", len(debug), len(wantDebug))
	}
	if rest != "" {
		t.Errorf("got stderr other than DEBUG records %q, want none", rest)
	}
}

// TestExecute_ProgressLogWriteFailure は、stderr に書けなくても、終了コード、stdout、送る要求が変わらないことを確かめる。
func TestExecute_ProgressLogWriteFailure(t *testing.T) {
	run := func(t *testing.T, stderr io.Writer) (code int, stdout string, requests []string) {
		t.Helper()
		workDir := t.TempDir()
		writeConfig(t, workDir, "reco.yaml", declaredTwoRepositories)
		server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
		var out bytes.Buffer
		env := Environment{Stdout: &out, Stderr: stderr, WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}
		code = execute(context.Background(), []string{"plan"}, env, testDependencies(opts))
		return code, out.String(), server.RequestLines()
	}

	var stderr bytes.Buffer
	wantCode, wantStdout, wantRequests := run(t, &stderr)
	if stderr.Len() == 0 || len(wantRequests) != 2 {
		t.Fatalf("got stderr %q, requests %v, want the progress log and the two observations", stderr.String(), wantRequests)
	}

	code, stdout, requests := run(t, failingWriter{err: errors.New("write failed")})

	if code != wantCode || stdout != wantStdout || !slices.Equal(requests, wantRequests) {
		t.Errorf("got exit code %d, stdout %q, requests %v, want the same as with a writable stderr: %d, %q, %v", code, stdout, requests, wantCode, wantStdout, wantRequests)
	}
}
