package githubtest

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// noMergeMethodMessage は、GitHub リポジトリ API 仕様 4章の実際の動作の確認「3つのマージ方式をすべて無効にする要求」が記録する 422 の本文の文言である。
const noMergeMethodMessage = "Sorry, you need to allow at least one merge strategy. (no_merge_method)"

func TestFake_UpdateRepository(t *testing.T) {
	// 根拠は、GitHub リポジトリ API 仕様 4章の実際の動作の確認。
	// 「省略したフィールドの保持」「4項目の保持と反映」「リポジトリの機能と web_commit_signoff_required」「200 の応答本文」
	accepted := []struct {
		name   string
		change func(*RepositoryState)
		body   string
		want   RepositoryState
	}{
		{
			name: "delete_branch_on_merge alone changes only that field",
			body: `{"delete_branch_on_merge": true}`,
			want: RepositoryState{DeleteBranchOnMerge: true, HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true},
		},
		{
			name: "has_issues alone changes only that field",
			body: `{"has_issues": false}`,
			want: RepositoryState{HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true},
		},
		{
			name: "has_projects alone changes only that field",
			body: `{"has_projects": false}`,
			want: RepositoryState{HasIssues: true, AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true},
		},
		{
			name: "web_commit_signoff_required alone changes only that field",
			body: `{"web_commit_signoff_required": true}`,
			want: RepositoryState{WebCommitSignoffRequired: true, HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true},
		},
		{
			name: "allow_squash_merge alone changes only that field",
			body: `{"allow_squash_merge": false}`,
			want: RepositoryState{HasIssues: true, HasProjects: true, AllowMergeCommit: true, AllowRebaseMerge: true},
		},
		{
			name: "allow_merge_commit alone changes only that field",
			body: `{"allow_merge_commit": false}`,
			want: RepositoryState{HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowRebaseMerge: true},
		},
		{
			name: "allow_rebase_merge alone changes only that field",
			body: `{"allow_rebase_merge": false}`,
			want: RepositoryState{HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true},
		},
		{
			// 「3つのマージ方式をすべて無効にする要求」：2方式を無効にした状態は受け付ける
			name: "two merge methods are disabled in one request while the third stays enabled",
			body: `{"allow_squash_merge": false, "allow_merge_commit": false}`,
			want: RepositoryState{HasIssues: true, HasProjects: true, AllowRebaseMerge: true},
		},
		{
			// 「有効な方式の入れ替え」：検証は、要求を反映したあとの状態に対して行う
			name: "the only enabled merge method is swapped for another in one request",
			change: func(s *RepositoryState) {
				s.AllowSquashMerge, s.AllowRebaseMerge = false, false
			},
			body: `{"allow_merge_commit": false, "allow_squash_merge": true}`,
			want: RepositoryState{HasIssues: true, HasProjects: true, AllowSquashMerge: true},
		},
	}
	for _, tc := range accepted {
		t.Run(tc.name+" and the response body and the next GET show the state after the update", func(t *testing.T) {
			fake := NewFake(t)
			repo := fake.AddPublicRepository("owner", "repo")
			if tc.change != nil {
				repo.Change(tc.change)
			}
			s := NewServer(t, fake)

			status, body := send(t, s, http.MethodPatch, "/repos/owner/repo", tc.body)

			if status != http.StatusOK {
				t.Fatalf("PATCH got %d %s, want 200", status, body)
			}
			if got := repo.State(); got != tc.want {
				t.Errorf("State() = %+v, want %+v", got, tc.want)
			}
			want := RepositoryBody{
				ID: 1, DeleteBranchOnMerge: tc.want.DeleteBranchOnMerge, HasIssues: tc.want.HasIssues, HasProjects: tc.want.HasProjects,
				WebCommitSignoffRequired: tc.want.WebCommitSignoffRequired,
				AllowSquashMerge:         tc.want.AllowSquashMerge, AllowMergeCommit: tc.want.AllowMergeCommit, AllowRebaseMerge: tc.want.AllowRebaseMerge,
				HasWiki: true, HasPullRequests: true, Admin: true,
			}.JSON()
			if body != want {
				t.Errorf("PATCH body = %s, want %s", body, want)
			}
			if _, got := send(t, s, http.MethodGet, "/repos/owner/repo", ""); got != want {
				t.Errorf("GET body = %s, want %s", got, want)
			}
		})
	}

	// 根拠は、GitHub リポジトリ API 仕様 4章の実際の動作の確認「3つのマージ方式をすべて無効にする要求」。
	// どの要求も 422 で、送ったフィールドはどれも変わらない
	rejected := []struct {
		name   string
		change func(*RepositoryState)
		body   string
	}{
		{
			name: "disabling the last enabled merge method",
			change: func(s *RepositoryState) {
				s.AllowSquashMerge, s.AllowRebaseMerge = false, false
			},
			body: `{"allow_merge_commit": false, "delete_branch_on_merge": true}`,
		},
		{
			name: "disabling the two remaining merge methods in one request",
			change: func(s *RepositoryState) {
				s.AllowSquashMerge = false
			},
			body: `{"allow_merge_commit": false, "allow_rebase_merge": false}`,
		},
		{
			name: "disabling the three merge methods in one request",
			body: `{"allow_squash_merge": false, "allow_merge_commit": false, "allow_rebase_merge": false}`,
		},
	}
	for _, tc := range rejected {
		t.Run(tc.name+" returns 422 naming no_merge_method and changes nothing", func(t *testing.T) {
			fake := NewFake(t)
			repo := fake.AddPublicRepository("owner", "repo")
			if tc.change != nil {
				repo.Change(tc.change)
			}
			before := repo.State()
			s := NewServer(t, fake)

			status, body := send(t, s, http.MethodPatch, "/repos/owner/repo", tc.body)

			if status != http.StatusUnprocessableEntity {
				t.Errorf("PATCH got %d, want 422", status)
			}
			var payload struct {
				Message string `json:"message"`
				Errors  []struct {
					Message  string `json:"message"`
					Resource string `json:"resource"`
					Field    string `json:"field"`
					Code     string `json:"code"`
				} `json:"errors"`
			}
			if err := json.Unmarshal([]byte(body), &payload); err != nil {
				t.Fatalf("Unmarshal(%s) error = %v", body, err)
			}
			if payload.Message != "Validation Failed" || len(payload.Errors) != 1 {
				t.Fatalf("PATCH body = %s, want Validation Failed with one error", body)
			}
			if got := payload.Errors[0]; got.Message != noMergeMethodMessage || got.Resource != "Repository" || got.Field != "merge_commit_allowed" || got.Code != "invalid" {
				t.Errorf("errors[0] = %+v, want the no_merge_method error on merge_commit_allowed", got)
			}
			if got := repo.State(); got != before {
				t.Errorf("State() = %+v, want unchanged %+v", got, before)
			}
		})
	}

	// 根拠は、GitHub のテストダブルの仕様 4.4節。対応しない項目と値は、黙って受け付けずにテストを失敗させる
	unsupported := []struct {
		name string
		body string
	}{
		{name: "field the fake does not support", body: `{"delete_branch_on_merge": true, "allow_auto_merge": true}`},
		{name: "value that is not a boolean", body: `{"delete_branch_on_merge": "true"}`},
		{name: "body without a field", body: `{}`},
	}
	for _, tc := range unsupported {
		t.Run(tc.name+" returns 500, is reported as a test failure, and changes nothing", func(t *testing.T) {
			spy := &spyTB{TB: t}
			fake := NewFake(spy)
			repo := fake.AddPublicRepository("owner", "repo")
			before := repo.State()
			s := NewServer(t, fake)

			status, _ := send(t, s, http.MethodPatch, "/repos/owner/repo", tc.body)

			if status != http.StatusInternalServerError {
				t.Errorf("PATCH got %d, want 500", status)
			}
			if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], "PATCH /repos/owner/repo") {
				t.Errorf("reported failures = %q, want one naming the request", got)
			}
			if got := repo.State(); got != before {
				t.Errorf("State() = %+v, want unchanged %+v", got, before)
			}
		})
	}
}

// 根拠は、GitHub のテストダブルの仕様 4.2節。裏口からの書き込みも、更新要求と同じ検証を通す
func TestFakeRepository_Change(t *testing.T) {
	t.Run("change is reflected in the state and the next GET", func(t *testing.T) {
		fake := NewFake(t)
		repo := fake.AddPublicRepository("owner", "repo")
		s := NewServer(t, fake)

		repo.Change(func(s *RepositoryState) {
			s.DeleteBranchOnMerge = true
			s.AllowRebaseMerge = false
		})

		want := RepositoryState{DeleteBranchOnMerge: true, HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true}
		if got := repo.State(); got != want {
			t.Errorf("State() = %+v, want %+v", got, want)
		}
		wantBody := RepositoryBody{
			ID: 1, DeleteBranchOnMerge: true, HasIssues: true, HasProjects: true, AllowSquashMerge: true, AllowMergeCommit: true,
			HasWiki: true, HasPullRequests: true, Admin: true,
		}.JSON()
		if _, got := send(t, s, http.MethodGet, "/repos/owner/repo", ""); got != wantBody {
			t.Errorf("GET body = %s, want %s", got, wantBody)
		}
	})

	t.Run("change that GitHub rejects is reported as a test failure and changes nothing", func(t *testing.T) {
		spy := &spyTB{TB: t}
		repo := NewFake(spy).AddPublicRepository("owner", "repo")
		before := repo.State()

		repo.Change(func(s *RepositoryState) {
			s.DeleteBranchOnMerge = true
			s.AllowSquashMerge, s.AllowMergeCommit, s.AllowRebaseMerge = false, false, false
		})

		if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], "no_merge_method") {
			t.Errorf("reported failures = %q, want one naming no_merge_method", got)
		}
		if got := repo.State(); got != before {
			t.Errorf("State() = %+v, want unchanged %+v", got, before)
		}
	})
}
