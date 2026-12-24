package e2e

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-004 FR-008 INV-002
func TestApply_SecondRepositoryObservationFailed_UpdatesNoRepository(t *testing.T) {
	fake := githubtest.NewFake(t)
	first := fake.AddPublicRepository("owner", "first")
	first.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	// 二つ目は登録のないリポジトリで、観測は失敗する
	workDir := writeDeclaration(t, `repositories:
  - name: owner/first
    general:
      delete_branch_on_merge: true
  - name: owner/missing
    general:
      delete_branch_on_merge: true
`)
	before := first.State()
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if got := first.State(); got != before {
		t.Errorf("got state %+v of the first repository after apply, want it unchanged from %+v", got, before)
	}
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
	if got := decodeResult(t, &stdout); got.Status != "errored" || got.Error.Code != "observation_failed" {
		t.Errorf("got status %q and error code %q, want errored and observation_failed", got.Status, got.Error.Code)
	}
}

//trace:checks QR-002
func TestPlan_JSON_DistinguishesUnobservableSettingFromObservationFailure(t *testing.T) {
	fake := githubtest.NewFake(t)
	fake.AddPublicRepository("owner", "repo")
	server := githubtest.NewServer(t, fake)
	// access_level は、公開リポジトリでは GitHub が値を返さない
	const declaration = `repositories:
  - name: %s
    actions:
      access:
        access_level: none
`

	t.Run("setting unobservable by the condition of the read is shown as a planned change without a current value", func(t *testing.T) {
		var stdout bytes.Buffer
		env := environment(t, writeDeclaration(t, fmt.Sprintf(declaration, "owner/repo")), unreadStdin{t})
		env.Stdout = &stdout

		cmd.ExecuteWith(context.Background(), []string{"plan", "--format", "json"}, env, dependencies(server))

		got := decodeResult(t, &stdout)
		if got.Status == "errored" || got.Error.Code != "" {
			t.Errorf("got status %q and error code %q, want a result that is not a failure", got.Status, got.Error.Code)
		}
		if len(got.Repositories) != 1 || len(got.Repositories[0].Changes) != 1 {
			t.Fatalf("got repositories %+v, want one repository with one planned change", got.Repositories)
		}
		if change := got.Repositories[0].Changes[0]; change.Key != "actions.access.access_level" || change.Current.UnavailableReason != "public_repository" {
			t.Errorf("got planned change %+v, want actions.access.access_level unavailable for public_repository", change)
		}
	})

	t.Run("failed observation is shown as a failure without a change plan", func(t *testing.T) {
		var stdout bytes.Buffer
		env := environment(t, writeDeclaration(t, fmt.Sprintf(declaration, "owner/missing")), unreadStdin{t})
		env.Stdout = &stdout

		cmd.ExecuteWith(context.Background(), []string{"plan", "--format", "json"}, env, dependencies(server))

		got := decodeResult(t, &stdout)
		if got.Status != "errored" || got.Error.Code != "observation_failed" {
			t.Errorf("got status %q and error code %q, want errored and observation_failed", got.Status, got.Error.Code)
		}
		if len(got.Repositories) != 0 {
			t.Errorf("got repositories %+v, want no change plan", got.Repositories)
		}
	})
}
