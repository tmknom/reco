package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestWriteJSON は、承認の対象を導けなかった error と書いた status が食い違わず、succeeded と書いたあとに error を返す経路がないことを確かめる。
// status と変更計画の JSON 表現は changeplanview のテストが確かめる。
//
//trace:checks FR-007 FR-014
func TestWriteJSON(t *testing.T) {
	planOf := func(settings ...changeplan.SettingPlan) changeplan.Plan {
		return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}}}
	}
	applicable := changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
	notApplicable := changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: changeplan.NotComparableJudgment(shaPinningUnresolved()),
	}

	cases := []struct {
		name       string
		plan       changeplan.Plan
		wantStatus string
		wantErr    error
	}{
		{name: "an applicable plan is succeeded without an error", plan: planOf(applicable), wantStatus: "succeeded"},
		{name: "a plan that is not applicable is written as not_applicable and returns the reason", plan: planOf(applicable, notApplicable), wantStatus: "not_applicable", wantErr: changeplan.ErrNotApplicable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer

			err := writeJSON(&out, tc.plan)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("writeJSON() error = %v, want %v", err, tc.wantErr)
			}
			var got map[string]any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("got Out %q, want one JSON value: %v", out.String(), err)
			}
			if got["status"] != tc.wantStatus {
				t.Errorf("got status %v, want %q", got["status"], tc.wantStatus)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		if err := writeJSON(failingWriter{}, planOf(applicable)); !errors.Is(err, errWrite) {
			t.Errorf("writeJSON() error = %v, want %v", err, errWrite)
		}
	})

	t.Run("write failure of a plan that is not applicable returns both the write failure and the reason", func(t *testing.T) {
		err := writeJSON(failingWriter{}, planOf(notApplicable))
		if !errors.Is(err, errWrite) || !errors.Is(err, changeplan.ErrNotApplicable) {
			t.Errorf("writeJSON() error = %v, want both %v and %v", err, errWrite, changeplan.ErrNotApplicable)
		}
	})
}
