package githubtest

import (
	"net/http"
	"strings"
	"testing"
)

// 根拠は、GitHub のテストダブルの仕様 4.5節。
func TestSaboteur_Fail(t *testing.T) {
	t.Run("substituted request gets the status with an empty body and does not reach the fake", func(t *testing.T) {
		fake := NewFake(t)
		repo := fake.AddPublicRepository("owner", "repo")
		before := repo.State()
		saboteur := NewSaboteur(t, fake)
		saboteur.Fail(http.MethodPatch, "/repos/owner/repo", http.StatusForbidden)
		s := NewServer(t, saboteur)

		status, body := send(t, s, http.MethodPatch, "/repos/owner/repo", `{"delete_branch_on_merge": true}`)

		if status != http.StatusForbidden || body != "" {
			t.Errorf("PATCH got %d %q, want 403 with an empty body", status, body)
		}
		if got := repo.State(); got != before {
			t.Errorf("State() = %+v, want unchanged %+v", got, before)
		}
	})

	t.Run("substitution is used once, and the next request to the same operation reaches the fake", func(t *testing.T) {
		fake := NewFake(t)
		repo := fake.AddPublicRepository("owner", "repo")
		saboteur := NewSaboteur(t, fake)
		saboteur.Fail(http.MethodPatch, "/repos/owner/repo", http.StatusForbidden)
		s := NewServer(t, saboteur)
		send(t, s, http.MethodPatch, "/repos/owner/repo", `{"delete_branch_on_merge": true}`)

		status, _ := send(t, s, http.MethodPatch, "/repos/owner/repo", `{"delete_branch_on_merge": true}`)

		if status != http.StatusOK {
			t.Errorf("second PATCH got %d, want 200", status)
		}
		if got := repo.State(); !got.DeleteBranchOnMerge {
			t.Errorf("State() = %+v, want delete_branch_on_merge updated by the second request", got)
		}
	})

	others := []struct {
		name   string
		method string
		path   string
	}{
		{name: "request of another method to the same path reaches the fake", method: http.MethodGet, path: "/repos/owner/repo"},
		{name: "request of the same method to another path reaches the fake", method: http.MethodPatch, path: "/repos/owner/other"},
	}
	for _, tc := range others {
		t.Run(tc.name, func(t *testing.T) {
			fake := NewFake(t)
			fake.AddPublicRepository("owner", "repo")
			fake.AddPublicRepository("owner", "other")
			saboteur := NewSaboteur(t, fake)
			saboteur.Fail(http.MethodPatch, "/repos/owner/repo", http.StatusForbidden)
			s := NewServer(t, saboteur)

			status, _ := send(t, s, tc.method, tc.path, `{"delete_branch_on_merge": true}`)

			if status != http.StatusOK {
				t.Errorf("%s %s got %d, want 200", tc.method, tc.path, status)
			}
			// 差し替えを使い、テストの終わりの報告を避ける
			send(t, s, http.MethodPatch, "/repos/owner/repo", `{"delete_branch_on_merge": true}`)
		})
	}
}

// 根拠は、GitHub のテストダブルの仕様 4.5節と、GitHub リポジトリ API 仕様 4章の実際の動作の確認「反映されない更新」。
func TestSaboteur_AcceptRepositoryUpdateWithoutEffect(t *testing.T) {
	fake := NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	before := repo.State()
	saboteur := NewSaboteur(t, fake)
	saboteur.AcceptRepositoryUpdateWithoutEffect("owner", "repo")
	s := NewServer(t, saboteur)
	_, want := send(t, s, http.MethodGet, "/repos/owner/repo", "")

	status, body := send(t, s, http.MethodPatch, "/repos/owner/repo", `{"delete_branch_on_merge": true}`)

	if status != http.StatusOK || body != want {
		t.Errorf("PATCH got %d %s, want 200 %s", status, body, want)
	}
	if got := repo.State(); got != before {
		t.Errorf("State() = %+v, want unchanged %+v", got, before)
	}
}

func TestSaboteur_UnusedSubstitution(t *testing.T) {
	// 報告はテストの終わりに行われるため、部品を持つテストを subtest として終わらせてから確かめる
	spy := &spyTB{}
	t.Run("unused substitution is reported as a test failure and the used one is not", func(t *testing.T) {
		spy.TB = t
		fake := NewFake(spy)
		fake.AddPublicRepository("owner", "repo")
		saboteur := NewSaboteur(spy, fake)
		saboteur.Fail(http.MethodGet, "/repos/owner/repo", http.StatusForbidden)
		saboteur.AcceptRepositoryUpdateWithoutEffect("owner", "repo")
		s := NewServer(t, saboteur)

		send(t, s, http.MethodGet, "/repos/owner/repo", "")
	})

	if got := spy.reported(); len(got) != 1 || !strings.Contains(got[0], "PATCH /repos/owner/repo") {
		t.Errorf("reported failures = %q, want one naming the unused substitution", got)
	}
}
