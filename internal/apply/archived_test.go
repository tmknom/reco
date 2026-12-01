package apply

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
)

// archivedRepository は、アーカイブ状態と has_issues と has_wiki だけを指定した、admin のアクセスを持つ公開のリポジトリの取得の正常応答。
// Secret scanning と push protection は無効で、push protection はアーカイブのあいだ観測不能になる。
func archivedRepository(archived, hasIssues, hasWiki bool) response {
	return okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Archived: archived, HasIssues: hasIssues, HasWiki: hasWiki})
}

// forbiddenArchivedUpdate は、アーカイブ済みのリポジトリへの更新を GitHub が拒否する応答。
func forbiddenArchivedUpdate() response {
	return response{status: http.StatusForbidden, body: `{"message": "Repository was archived so is read-only."}`}
}

// TestRun_Unarchive は、アーカイブの解除を、そのリポジトリの最初の論理的な設定変更として archived だけを送って実行し、
// 完了を確かめてからほかの変更に進むことを確かめる (General の設計の論理的な設定変更と更新操作、更新方式)。
//
//trace:checks FR-010 FR-011 FR-012 INV-001 INV-005
func TestRun_Unarchive(t *testing.T) {
	const source = "repositories:\n  - name: owner/repo\n    general:\n      has_issues: true\n      archived: false\n"

	t.Run("unarchiving sends only archived first and the other change follows after it completes", func(t *testing.T) {
		out, _, server, err := runApproved(t, source, &delayRecorder{},
			[]response{archivedRepository(true, false, false)},
			[]response{archivedRepository(true, false, false), archivedRepository(false, false, false), archivedRepository(false, false, false)},
			[]response{archivedRepository(false, false, false), archivedRepository(false, true, false), archivedRepository(false, true, false)})
		if err != nil {
			t.Fatalf("Run() error = %v\n%s", err, out.String())
		}
		want := []string{getRepository, getRepository, patchRepository, getRepository, getRepository, patchRepository, getRepository}
		if !slices.Equal(server.RequestLines(), want) {
			t.Fatalf("requests = %v, want %v", server.RequestLines(), want)
		}
		bodies := server.Bodies()
		if got, want := []map[string]any{bodies[2], bodies[5]}, []map[string]any{{"archived": false}, {"has_issues": true}}; !reflect.DeepEqual(got, want) {
			t.Errorf("PATCH bodies = %v, want %v", got, want)
		}
		// 解除で観測できるようになった push protection は、予期しない変化に数えない
		if !strings.Contains(out.String(), "owner/repo: updated") || strings.Contains(out.String(), "Other settings:") {
			t.Errorf("Out = %q, want the repository updated without other settings", out.String())
		}
	})

	t.Run("unarchiving rejected by GitHub does not start the other change", func(t *testing.T) {
		out, _, server, err := runApproved(t, source, &delayRecorder{},
			[]response{archivedRepository(true, false, false)},
			[]response{archivedRepository(true, false, false), {status: http.StatusForbidden, body: `{"message": "Must have admin rights to Repository."}`}})
		if err == nil {
			t.Fatal("Run() error = nil, want the failed unarchiving")
		}
		if want := []string{getRepository, getRepository, patchRepository}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v without the has_issues update", server.RequestLines(), want)
		}
		if want := "Stopped: a preceding change did not complete"; !strings.Contains(out.String(), want) {
			t.Errorf("Out = %q, want it to contain %q", out.String(), want)
		}
	})

	t.Run("another setting changed by the unarchiving fails the change", func(t *testing.T) {
		out, _, _, err := runApproved(t, source, &delayRecorder{},
			[]response{archivedRepository(true, false, false)},
			[]response{archivedRepository(true, false, false), archivedRepository(false, false, true), archivedRepository(false, false, true)})
		if err == nil {
			t.Fatal("Run() error = nil, want the unexpected outside change")
		}
		if !strings.Contains(out.String(), "Other settings: general.has_wiki changed false -> true") || !strings.Contains(out.String(), "general.archived: failed") {
			t.Errorf("Out = %q, want the changed has_wiki and the failed change", out.String())
		}
	})
}

// TestRun_Archive は、アーカイブを、そのリポジトリの最後の論理的な設定変更として archived だけを送って実行し、
// ほかの変更が完了しなければ開始しないことを確かめる (General の設計の論理的な設定変更と更新操作、更新方式)。
//
//trace:checks FR-010 FR-011 FR-012 INV-001 INV-005
func TestRun_Archive(t *testing.T) {
	const source = "repositories:\n  - name: owner/repo\n    general:\n      has_issues: true\n      archived: true\n"
	// アーカイブする宣言は、止まる設定の計画時の観測値を示すため Dependabot の領域も読む
	observation := func(archived, hasIssues bool) []response {
		return []response{archivedRepository(archived, hasIssues, false), dependabotAlerts(false), okSecurityUpdates(false, false)}
	}
	reads := []string{getRepository, getDependabotAlerts, getSecurityUpdates}

	t.Run("archiving sends only archived after the other change", func(t *testing.T) {
		out, _, server, err := runApproved(t, source, &delayRecorder{},
			observation(false, false),
			[]response{archivedRepository(false, false, false), archivedRepository(false, true, false), archivedRepository(false, true, false)},
			observation(false, true), []response{archivedRepository(true, true, false), archivedRepository(true, true, false)})
		if err != nil {
			t.Fatalf("Run() error = %v\n%s", err, out.String())
		}
		want := slices.Concat(reads, []string{getRepository, patchRepository, getRepository}, reads, []string{patchRepository, getRepository})
		if !slices.Equal(server.RequestLines(), want) {
			t.Fatalf("requests = %v, want %v", server.RequestLines(), want)
		}
		bodies := server.Bodies()
		if got, want := []map[string]any{bodies[4], bodies[9]}, []map[string]any{{"has_issues": true}, {"archived": true}}; !reflect.DeepEqual(got, want) {
			t.Errorf("PATCH bodies = %v, want %v", got, want)
		}
		// アーカイブで観測不能になった push protection は、予期しない変化に数えない
		if !strings.Contains(out.String(), "owner/repo: updated") || strings.Contains(out.String(), "Other settings:") {
			t.Errorf("Out = %q, want the repository updated without other settings", out.String())
		}
	})

	t.Run("archiving is not started when the other change does not complete", func(t *testing.T) {
		out, _, server, err := runApproved(t, source, &delayRecorder{},
			observation(false, false),
			[]response{archivedRepository(false, false, false), forbiddenArchivedUpdate()})
		if err == nil {
			t.Fatal("Run() error = nil, want the failed has_issues update")
		}
		if want := slices.Concat(reads, []string{getRepository, patchRepository}); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v without the archiving", server.RequestLines(), want)
		}
		if want := "Stopped: a preceding change did not complete"; !strings.Contains(out.String(), want) {
			t.Errorf("Out = %q, want it to contain %q", out.String(), want)
		}
	})
}

// TestRun_ArchivedAfterApproval は、承認のあとに外部主体がアーカイブしたリポジトリへ、ほかの設定の更新要求を送らないことを確かめる。
//
//trace:checks FR-010 INV-004
func TestRun_ArchivedAfterApproval(t *testing.T) {
	const source = "repositories:\n  - name: owner/repo\n    general:\n      has_issues: true\n"
	out, _, server, err := runApproved(t, source, &delayRecorder{},
		[]response{archivedRepository(false, false, false)},
		[]response{archivedRepository(true, false, false)})
	if err == nil {
		t.Fatal("Run() error = nil, want the precondition failure")
	}
	if want := []string{getRepository, getRepository}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want %v without the PATCH", server.RequestLines(), want)
	}
	if want := "Precondition: general.archived changed since approval"; !strings.Contains(out.String(), want) {
		t.Errorf("Out = %q, want it to contain %q", out.String(), want)
	}
}
