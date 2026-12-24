package e2e

import (
	"context"
	"reflect"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-014
func TestApply_DefaultAndJSONFormats_EndWithSameExitCodeStateAndRequests(t *testing.T) {
	type outcome struct {
		code     int
		state    githubtest.RepositoryState
		requests []githubtest.Request
	}
	outcomes := map[string]outcome{}
	for _, format := range []string{"default", "json"} {
		fake := githubtest.NewFake(t)
		repo := fake.AddPublicRepository("owner", "repo")
		repo.Change(func(s *githubtest.RepositoryState) {
			s.DeleteBranchOnMerge = false
			s.HasProjects = true
		})
		server := githubtest.NewServer(t, fake)
		workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
`)

		code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", format}, environment(t, workDir, unreadStdin{t}), dependencies(server))

		outcomes[format] = outcome{code: code, state: repo.State(), requests: server.Requests()}
	}

	byDefault, byJSON := outcomes["default"], outcomes["json"]
	// 二つの形式が同じ失敗で揃う場合を除くため、片方が宣言どおりに変えたことを基準にする
	if state := byDefault.state; byDefault.code != 0 || !state.DeleteBranchOnMerge || state.HasProjects {
		t.Errorf("got exit code %d and state %+v with the default format, want 0 and the declared state", byDefault.code, state)
	}
	if byJSON.code != byDefault.code {
		t.Errorf("got exit code %d with json, want %d as with the default format", byJSON.code, byDefault.code)
	}
	if byJSON.state != byDefault.state {
		t.Errorf("got state %+v with json, want %+v as with the default format", byJSON.state, byDefault.state)
	}
	if !reflect.DeepEqual(byJSON.requests, byDefault.requests) {
		t.Errorf("got requests %+v with json, want %+v as with the default format", byJSON.requests, byDefault.requests)
	}
}
