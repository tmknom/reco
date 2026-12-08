package observationtest

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestDefaultSetup は、CodeQL Default setup の4設定を、GitHub Access のデコードと同じ組で作ることを確かめる（Security の設計の観測）。
// 未構成なら下位の3設定は状態を理由とする観測不能、状態が観測不能なら4つとも同じ理由になる。
func TestDefaultSetup(t *testing.T) {
	byState := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState))
	private := observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate))
	cases := []struct {
		name   string
		option Option
		want   [4]observation.SettingObservation[setting.Value]
	}{
		{
			name:   "not configured makes the three settings under the state unavailable by the state",
			option: DefaultSetupNotConfigured(),
			want: [4]observation.SettingObservation[setting.Value]{
				observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)), byState, byState, byState,
			},
		},
		{
			name: "configured has the three settings as given",
			option: DefaultSetupConfigured(
				observation.Observed([]string{"go", "actions"}),
				observation.Observed(setting.CodeScanningQuerySuiteExtended),
				observation.Unavailable[setting.CodeScanningThreatModel](observation.UnverifiableNotReturned),
			),
			want: [4]observation.SettingObservation[setting.Value]{
				observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
				observation.Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"})),
				observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended)),
				observation.Unavailable[setting.Value](observation.UnverifiableNotReturned),
			},
		},
		{
			name:   "an unavailable state makes all four unavailable with the same reason",
			option: DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want:   [4]observation.SettingObservation[setting.Value]{private, private, private, private},
		},
	}
	keys := [4]setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := ResultOf(tc.option)
			for i, key := range keys {
				if got := observed.Setting(setting.RepositorySettingUnit(key)); !reflect.DeepEqual(got, tc.want[i]) {
					t.Errorf("Setting(%s) = %+v, want %+v", key, got, tc.want[i])
				}
			}
		})
	}
}
