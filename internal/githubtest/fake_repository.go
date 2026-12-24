package githubtest

import (
	"encoding/json"
	"net/http"
)

// FakeRepository は、フェイクに登録したリポジトリである。テストは、reco を通さずに状態を読み書きする裏口として使う。
type FakeRepository struct {
	fake    *Fake
	id      int64
	private bool
	state   RepositoryState
}

// RepositoryState は、リポジトリの設定のうち、フェイクが更新に対応する項目の状態である。
type RepositoryState struct {
	DeleteBranchOnMerge      bool
	HasIssues                bool
	HasProjects              bool
	WebCommitSignoffRequired bool
	AllowSquashMerge         bool
	AllowMergeCommit         bool
	AllowRebaseMerge         bool
}

// noMergeMethodBody は、GitHub が、3つのマージ方式がすべて無効になる更新を拒否する 422 の本文である。
const noMergeMethodBody = `{"message":"Validation Failed","errors":[{"message":"Sorry, you need to allow at least one merge strategy. (no_merge_method)","resource":"Repository","field":"merge_commit_allowed","code":"invalid"}],"documentation_url":"https://docs.github.com/rest/repos/repos#update-a-repository","status":"422"}`

// State は、リポジトリの状態を返す。
func (r *FakeRepository) State() RepositoryState {
	r.fake.mu.Lock()
	defer r.fake.mu.Unlock()
	return r.state
}

// Change は、change が書き換えた状態を、reco 以外の主体による変更としてリポジトリに反映する。
// GitHub が更新要求で拒否する状態は、テストの失敗として報告して反映しない。
// change は、フェイクとそのリポジトリのメソッドを呼ばない。呼ぶと、排他制御を待ち続ける。
func (r *FakeRepository) Change(change func(*RepositoryState)) {
	r.fake.t.Helper()
	r.fake.mu.Lock()
	defer r.fake.mu.Unlock()
	next := r.state
	change(&next)
	if rejection, rejected := next.rejection(); rejected {
		r.fake.t.Errorf("Change() made a state GitHub rejects: %s", rejection.Body)
		return
	}
	r.state = next
}

// Wiki は、GitHub Free の非公開リポジトリで有効にできないため、公開リポジトリだけで有効にする。
func (r *FakeRepository) body() string {
	return RepositoryBody{
		ID:                       r.id,
		DeleteBranchOnMerge:      r.state.DeleteBranchOnMerge,
		AllowSquashMerge:         r.state.AllowSquashMerge,
		AllowMergeCommit:         r.state.AllowMergeCommit,
		AllowRebaseMerge:         r.state.AllowRebaseMerge,
		HasIssues:                r.state.HasIssues,
		HasProjects:              r.state.HasProjects,
		HasWiki:                  !r.private,
		WebCommitSignoffRequired: r.state.WebCommitSignoffRequired,
		HasPullRequests:          true,
		DefaultBranch:            defaultBranch,
		Private:                  r.private,
		Admin:                    true,
	}.JSON()
}

func (f *Fake) updateRepository(repo *FakeRepository, r *http.Request) Response {
	var sent map[string]any
	if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
		return f.unsupported(r, "a body that is not a JSON object")
	}
	if len(sent) == 0 {
		return f.unsupported(r, "a body without a field")
	}
	next := repo.state
	fields := next.updatableFields()
	for name, value := range sent {
		field, supported := fields[name]
		enabled, isBool := value.(bool)
		if !supported || !isBool {
			return f.unsupported(r, "the field "+name+" with the sent value")
		}
		*field = enabled
	}
	if rejection, rejected := next.rejection(); rejected {
		return rejection
	}
	repo.state = next
	return OK(repo.body())
}

func (s *RepositoryState) updatableFields() map[string]*bool {
	return map[string]*bool{
		"delete_branch_on_merge":      &s.DeleteBranchOnMerge,
		"has_issues":                  &s.HasIssues,
		"has_projects":                &s.HasProjects,
		"web_commit_signoff_required": &s.WebCommitSignoffRequired,
		"allow_squash_merge":          &s.AllowSquashMerge,
		"allow_merge_commit":          &s.AllowMergeCommit,
		"allow_rebase_merge":          &s.AllowRebaseMerge,
	}
}

func (s RepositoryState) rejection() (Response, bool) {
	if !s.AllowSquashMerge && !s.AllowMergeCommit && !s.AllowRebaseMerge {
		return Response{Status: http.StatusUnprocessableEntity, Body: noMergeMethodBody}, true
	}
	return Response{}, false
}
