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

// TestDefaultSetupStateChangeError は、Default setup の状態を変える更新操作を持つ対象リポジトリと設定を、宣言の順にすべて挙げることを確かめる。
// 状態を変えない計画では止めない (Security の設計の更新方式)。
//
//trace:checks INV-002
func TestDefaultSetupStateChangeError(t *testing.T) {
	stateChange := changeplan.LogicalChange{Operations: []changeplan.UpdateOperation{{Kind: changeplan.SettingUpdate, Unit: setting.Unit{Key: setting.DefaultSetupState}}}}
	otherChange := changeplan.LogicalChange{Operations: []changeplan.UpdateOperation{{Kind: changeplan.SettingUpdate, Unit: setting.Unit{Key: setting.PrivateVulnerabilityReportingEnabled}}}}

	t.Run("state changes of every repository are listed in the declared order", func(t *testing.T) {
		repositories := []repositoryChanges{
			{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/zeta")}, changes: []changeplan.LogicalChange{otherChange, stateChange}},
			{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/beta")}, changes: []changeplan.LogicalChange{otherChange}},
			{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/alpha")}, changes: []changeplan.LogicalChange{stateChange}},
		}
		want := "apply cannot change the CodeQL default setup state yet: " +
			"owner/zeta: security.code_scanning_default_setup.state; owner/alpha: security.code_scanning_default_setup.state"
		if err := defaultSetupStateChangeError(repositories); err == nil || err.Error() != want {
			t.Errorf("defaultSetupStateChangeError() = %v, want %q", err, want)
		}
	})

	t.Run("changes of other settings only return nil", func(t *testing.T) {
		repositories := []repositoryChanges{{plan: changeplan.RepositoryPlan{Target: mustReference(t, "owner/repo")}, changes: []changeplan.LogicalChange{otherChange}}}
		if err := defaultSetupStateChangeError(repositories); err != nil {
			t.Errorf("defaultSetupStateChangeError() = %v, want nil", err)
		}
	})
}

// TestRun_DefaultSetupStateChangeStopsBeforeApproval は、Default setup の状態の変更予定を含む変更計画で、変更計画を示したあと、
// 承認を求めず、ほかの適用可能な変更も含めて更新要求を一つも送らずにエラーで終わることを確かめる。
//
//trace:checks INV-002 INV-003
func TestRun_DefaultSetupStateChangeStopsBeforeApproval(t *testing.T) {
	const getCodeScanningDefaultSetup = "GET /repos/owner/repo/code-scanning/default-setup"
	observation := []response{
		okRepository(1, false, false),
		{status: http.StatusOK, body: githubtest.PrivateVulnerabilityReportingBody{}.JSON()},
		{status: http.StatusOK, body: githubtest.CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"go"}}.JSON()},
	}
	source := securityConfigPrefix + "      private_vulnerability_reporting: true\n      code_scanning_default_setup:\n        state: configured\n"
	out, shown, server, err := runSecurity(t, source, &delayRecorder{}, observation)
	if err == nil || !strings.Contains(err.Error(), "security.code_scanning_default_setup.state") || !strings.HasSuffix(err.Error(), "; no changes made") {
		t.Errorf("Run() error = %v, want an error naming the state and ending with ; no changes made", err)
	}
	if shown != "" {
		t.Errorf("Run() asked for approval with %q, want no approval", shown)
	}
	if want := "  security.code_scanning_default_setup.state: not-configured -> configured\n"; !strings.Contains(out.String(), want) {
		t.Errorf("Out = %q, want it to contain %q", out.String(), want)
	}
	if want := []string{getRepository, getPrivateVulnerabilityReporting, getCodeScanningDefaultSetup}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want only the observation %v", server.RequestLines(), want)
	}
}

//trace:checks INV-002
func TestApplyPlan_DefaultSetupStateChangeWriteFailure(t *testing.T) {
	stateMismatch := changeplan.SettingPlan{
		Unit:     setting.Unit{Key: setting.DefaultSetupState},
		Observed: github.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)),
		Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured),
		Result:   changeplan.Mismatch, Applicability: changeplan.Applicable(),
	}
	approved := false
	approve := func(context.Context) error {
		approved = true
		return nil
	}
	err := applyPlan(context.Background(), Config{Out: failingWriter{}, Approve: approve}, nil, newPlan(t, stateMismatch))

	if !errors.Is(err, errWrite) {
		t.Errorf("applyPlan() error = %v, want %v", err, errWrite)
	}
	if approved {
		t.Error("applyPlan() asked for approval, want none")
	}
}
