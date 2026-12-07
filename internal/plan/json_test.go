package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplanjson"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestWriteJSON は、承認の対象を導いた終わり方を status にし、succeeded と書いたあとに error を返す経路がないことを確かめる。
// 適用不能でも変更計画の全体を書く。
//
//trace:checks FR-007 FR-014 QR-002
func TestWriteJSON(t *testing.T) {
	planOf := func(settings ...changeplan.SettingPlan) changeplan.Plan {
		return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}}}
	}
	mismatch := func(applicability changeplan.Applicability) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Judgment: changeplan.MismatchJudgment(applicability),
		}
	}
	match := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: changeplan.MatchJudgment()}
	notApplicable := changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicable(changeplan.NotApplicableActionsDisabled)),
	}
	strict := jsonoutputtest.Strict(t, schemaPath, nil)

	cases := []struct {
		name       string
		plan       changeplan.Plan
		wantStatus string
		wantErr    error
	}{
		{name: "a plan without planned changes is succeeded", plan: planOf(match), wantStatus: "succeeded"},
		{name: "a plan whose planned changes are all applicable is succeeded", plan: planOf(match, mismatch(changeplan.Applicable())), wantStatus: "succeeded"},
		{
			name: "a plan with a planned change that is not applicable is written in full as not_applicable",
			plan: planOf(mismatch(changeplan.Applicable()), notApplicable), wantStatus: "not_applicable", wantErr: changeplan.ErrNotApplicable,
		},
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
			if want := jsonValue(t, changeplanjson.RepositoryPlans(tc.plan)); !reflect.DeepEqual(got["repositories"], want) {
				t.Errorf("got repositories %v, want %v", got["repositories"], want)
			}
			if err := strict.Validate(any(got)); err != nil {
				t.Errorf("the result does not conform to the schema: %v", err)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		if err := writeJSON(failingWriter{}, planOf(match)); !errors.Is(err, errWrite) {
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

// jsonValue は、v を JSON にして読み戻した値を返す。JSON での形を、Go の型によらずに比べるために使う。
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return decoded
}
