package e2e

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-003
func TestApply_NoTokenAvailable_FailsWithoutSendingAnyRequest(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
`)
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout
	env.Getenv = func(string) string { return "" }

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if requests := server.RequestLines(); len(requests) != 0 {
		t.Errorf("got requests %v, want none", requests)
	}
	got := decodeResult(t, &stdout)
	if got.Status != "errored" || got.Error.Code != "credentials_unavailable" {
		t.Errorf("got status %q and error code %q, want errored and credentials_unavailable", got.Status, got.Error.Code)
	}
}

//trace:checks QR-001
func TestApply_DebugLog_DoesNotWriteTokenToStdoutOrStderr(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		wantCode    int
	}{
		{
			name: "changes applied",
			declaration: `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
`,
			wantCode: 0,
		},
		{
			// 登録のないリポジトリの観測は失敗する
			name: "observation failed",
			declaration: `repositories:
  - name: owner/missing
    general:
      delete_branch_on_merge: true
`,
			wantCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := githubtest.NewFake(t)
			repo := fake.AddPublicRepository("owner", "repo")
			repo.Change(func(s *githubtest.RepositoryState) {
				s.DeleteBranchOnMerge = false
			})
			server := githubtest.NewServer(t, fake)
			var stdout, stderr bytes.Buffer
			env := environment(t, writeDeclaration(t, tt.declaration), unreadStdin{t})
			env.Stdout = &stdout
			env.Stderr = &stderr

			code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--log-level", "debug"}, env, dependencies(server))

			if code != tt.wantCode {
				t.Errorf("got exit code %d, want %d", code, tt.wantCode)
			}
			requests := server.Requests()
			if len(requests) == 0 {
				t.Error("got no requests, want the token to be sent to GitHub")
			}
			for _, request := range requests {
				if !strings.Contains(request.Authorization, token) {
					t.Errorf("got request %s %s without the token, want the token to be sent to GitHub", request.Method, request.Path)
				}
			}
			if strings.Contains(stdout.String(), token) {
				t.Error("got the token in stdout, want it never written")
			}
			if strings.Contains(stderr.String(), token) {
				t.Error("got the token in stderr, want it never written")
			}
		})
	}
}
