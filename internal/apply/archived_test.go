package apply

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/setting"
)

// TestArchivedStateChangeError は、アーカイブ状態を変える更新操作を持つ対象リポジトリと設定を、宣言の順にすべて挙げることを確かめる。
// アーカイブ状態を変えない計画では止めない (General の設計の更新方式)。
//
//trace:checks INV-002
func TestArchivedStateChangeError(t *testing.T) {
	archivedChange := changeplan.LogicalChange{Operations: []changeplan.UpdateOperation{{Kind: changeplan.SettingUpdate, Unit: setting.Unit{Key: setting.Archived}}}}
	otherChange := changeplan.LogicalChange{Operations: []changeplan.UpdateOperation{{Kind: changeplan.SettingUpdate, Unit: setting.Unit{Key: setting.HasIssues}}}}

	t.Run("archived state changes of every repository are listed in the declared order", func(t *testing.T) {
		repositories := []repositoryChanges{
			{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/zeta")}, changes: []changeplan.LogicalChange{otherChange, archivedChange}},
			{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/beta")}, changes: []changeplan.LogicalChange{otherChange}},
			{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/alpha")}, changes: []changeplan.LogicalChange{archivedChange}},
		}
		want := "apply cannot change the archived state yet: owner/zeta: general.archived; owner/alpha: general.archived"
		if err := archivedStateChangeError(repositories); err == nil || err.Error() != want {
			t.Errorf("archivedStateChangeError() = %v, want %q", err, want)
		}
	})

	t.Run("changes of other settings only return nil", func(t *testing.T) {
		repositories := []repositoryChanges{{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/repo")}, changes: []changeplan.LogicalChange{otherChange}}}
		if err := archivedStateChangeError(repositories); err != nil {
			t.Errorf("archivedStateChangeError() = %v, want nil", err)
		}
	})
}

// TestRun_ArchivedStateChangeStopsBeforeApproval は、アーカイブ状態の変更予定を含む変更計画で、変更計画を示したあと、
// 承認を求めず、ほかの適用可能な変更も含めて更新要求を一つも送らずにエラーで終わることを確かめる。
//
//trace:checks INV-002 INV-003
func TestRun_ArchivedStateChangeStopsBeforeApproval(t *testing.T) {
	const source = "repositories:\n  - name: owner/repo\n    general:\n      allow_auto_merge: true\n      archived: false\n"
	observation := []response{{status: http.StatusOK, body: githubtest.RepositoryBody{ID: 1, Admin: true, Archived: true}.JSON()}}
	out, shown, server, err := runApproved(t, source, &delayRecorder{}, observation)
	if err == nil || !strings.HasSuffix(err.Error(), "; no changes made") {
		t.Errorf("Run() error = %v, want an error ending with ; no changes made", err)
	}
	if shown != "" {
		t.Errorf("Run() asked for approval with %q, want no approval", shown)
	}
	if want := "  general.archived: true -> false\n"; !strings.Contains(out.String(), want) {
		t.Errorf("Out = %q, want it to contain %q", out.String(), want)
	}
	if want := []string{"GET /repos/owner/repo"}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want only the observation %v", server.RequestLines(), want)
	}
}

//trace:checks INV-002
func TestApplyPlan_ArchivedStateChangeWriteFailure(t *testing.T) {
	archive := changeplan.SettingPlan{
		Unit:     setting.Unit{Key: setting.Archived},
		Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
		Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
	}
	approved := false
	approve := func(context.Context) error {
		approved = true
		return nil
	}
	err := applyPlan(context.Background(), Config{Out: failingWriter{}, Approve: approve}, nil, newPlan(t, archive))

	if !errors.Is(err, errWrite) {
		t.Errorf("applyPlan() error = %v, want %v", err, errWrite)
	}
	if approved {
		t.Error("applyPlan() asked for approval, want none")
	}
}
