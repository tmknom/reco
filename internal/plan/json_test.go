package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplanjson"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/setting"
)

// TestWriteJSON は、承認の対象を導いた終わり方を status にし、succeeded と書いたあとに error を返す経路がないことを確かめる。
// 適用不能でも変更計画の全体を書き、適用不能でない理由で導けなければ何も書かない。
//
//trace:checks FR-007 FR-014 QR-002
func TestWriteJSON(t *testing.T) {
	planOf := func(settings ...changeplan.SettingPlan) changeplan.Plan {
		return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}}}
	}
	mismatch := func(applicability changeplan.Applicability) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Result: changeplan.Mismatch, Applicability: applicability,
		}
	}
	match := changeplan.SettingPlan{Unit: setting.Unit{Key: setting.HasWiki}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: changeplan.Match}
	notApplicable := changeplan.SettingPlan{
		Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: setting.BoolValue(true),
		Result: changeplan.NotComparable, Applicability: changeplan.NotApplicable(changeplan.NotApplicableActionsDisabled),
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

	// 適用可能性の判断がない変更予定は、適用不能として挙がらず、承認の対象の導出で error になる。Change Planning の不変条件が破れたときにしか生じない
	notJudged := mismatch(changeplan.Applicability{})
	notDerivable := []struct {
		name string
		plan changeplan.Plan
	}{
		{name: "a plan whose changes to approve cannot be derived", plan: planOf(notJudged)},
		{name: "a plan with a change that is not applicable and one without an applicability judgment", plan: planOf(notApplicable, notJudged)},
	}
	for _, tc := range notDerivable {
		t.Run(tc.name+" is not written and returns the error", func(t *testing.T) {
			var out bytes.Buffer

			err := writeJSON(&out, tc.plan)

			if err == nil || errors.Is(err, changeplan.ErrNotApplicable) {
				t.Errorf("writeJSON() error = %v, want an error other than %v", err, changeplan.ErrNotApplicable)
			}
			if out.Len() != 0 {
				t.Errorf("got Out %q, want empty", out.String())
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
