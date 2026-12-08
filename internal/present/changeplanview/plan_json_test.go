package changeplanview

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestWritePlanJSON は、適用不能な変更予定の有無を status にし、適用不能でも変更計画の全体を書くことを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestWritePlanJSON(t *testing.T) {
	planOf := func(settings ...changeplan.SettingPlan) changeplan.Plan {
		return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}}}
	}
	applicable := changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
	notApplicable := changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: changeplan.NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
	}
	strict := jsonoutputtest.Strict(t, schemaPath, nil)
	cases := []struct {
		name       string
		plan       changeplan.Plan
		wantStatus string
	}{
		{name: "a plan whose planned changes are all applicable is succeeded", plan: planOf(applicable), wantStatus: "succeeded"},
		{name: "a plan with a planned change that is not applicable is written in full as not_applicable", plan: planOf(applicable, notApplicable), wantStatus: "not_applicable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer

			if err := WritePlanJSON(&out, tc.plan); err != nil {
				t.Fatalf("WritePlanJSON() error = %v", err)
			}

			var got map[string]any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("got %q, want one JSON value: %v", out.String(), err)
			}
			if got["status"] != tc.wantStatus {
				t.Errorf("got status %v, want %q", got["status"], tc.wantStatus)
			}
			if want := jsonValue(t, RepositoryPlans(tc.plan)); !reflect.DeepEqual(got["repositories"], want) {
				t.Errorf("got repositories %v, want %v", got["repositories"], want)
			}
			if err := strict.Validate(any(got)); err != nil {
				t.Errorf("the result does not conform to the schema: %v", err)
			}
		})
	}
}
