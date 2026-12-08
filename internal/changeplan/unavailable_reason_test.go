package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestUpperSettingStateReason は、上位の設定の状態の取得条件による観測不能だけから、その取得条件を返すことを確かめる。
func TestUpperSettingStateReason(t *testing.T) {
	upper := observation.UpperSettingState(setting.ActionsEnabled)
	cases := []struct {
		name   string
		o      observation.SettingObservation[setting.Value]
		want   observation.UpperSettingStateCondition
		wantOK bool
	}{
		{name: "unavailable because of the upper setting state returns the condition", o: observation.Unavailable[setting.Value](upper), want: upper, wantOK: true},
		{name: "unavailable for another reason returns false", o: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)},
		{name: "observed value returns false", o: observation.Observed(setting.BoolValue(true))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := upperSettingStateReason(tc.o)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("upperSettingStateReason() = (%+v, %t), want (%+v, %t)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestIsUnavailableForVisibility は、公開範囲の取得条件による観測不能だけを、公開範囲による観測不能とすることを確かめる。
func TestIsUnavailableForVisibility(t *testing.T) {
	cases := []struct {
		name string
		o    observation.SettingObservation[setting.Value]
		want bool
	}{
		{name: "unavailable because of the visibility is true", o: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), want: true},
		{name: "unavailable because of the upper setting state is false", o: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))},
		{name: "observed value is false", o: observation.Observed(setting.BoolValue(true))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isUnavailableForVisibility(tc.o); got != tc.want {
				t.Errorf("isUnavailableForVisibility() = %t, want %t", got, tc.want)
			}
		})
	}
}
