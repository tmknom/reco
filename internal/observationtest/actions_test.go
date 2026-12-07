package observationtest

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestActions は、Actions の実行許可の4設定を、GitHub Access のデコードと同じ組で作ることを確かめる（Actions の設計の観測）。
// Actions が無効なら下位の3設定は Actions の有効状態を理由とする観測不能、選択方式の許可条件は方式が selected でなければ許可ポリシーを理由とする観測不能、
// 許可ポリシーが観測不能なら同じ理由になる。
func TestActions(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"b/*", "a/*"}}
	byActions := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	byPolicy := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions))
	notReturned := observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)
	unknown := observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)
	enabled := observation.Observed(setting.BoolValue(true))
	cases := []struct {
		name   string
		option Option
		want   [4]observation.SettingObservation[setting.Value]
	}{
		{
			name:   "disabled actions make the three settings under it unavailable by the actions state",
			option: ActionsDisabled(),
			want:   [4]observation.SettingObservation[setting.Value]{observation.Observed(setting.BoolValue(false)), byActions, byActions, byActions},
		},
		{
			name:   "allowing all actions makes selected actions unavailable by the policy",
			option: ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(true)),
			want: [4]observation.SettingObservation[setting.Value]{
				enabled, observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), byPolicy, observation.Observed(setting.BoolValue(true)),
			},
		},
		{
			name:   "an unknown policy makes selected actions unavailable with the same reason",
			option: ActionsAllowing(observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue), observation.Observed(false)),
			want:   [4]observation.SettingObservation[setting.Value]{enabled, unknown, unknown, observation.Observed(setting.BoolValue(false))},
		},
		{
			name:   "selecting actions has the criteria",
			option: ActionsSelecting(observation.Observed(criteria), observation.Unavailable[bool](observation.UnverifiableNotReturned)),
			want: [4]observation.SettingObservation[setting.Value]{
				enabled, observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)), observation.Observed(setting.SelectedActionsCriteriaValue(criteria)), notReturned,
			},
		},
	}
	keys := [4]setting.Key{setting.ActionsEnabled, setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired}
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

	// selected の許可ポリシーは許可条件を伴うため、ActionsSelecting でだけ作る
	t.Run("allowing an observed selected policy stops", func(t *testing.T) {
		assertStops(t, func() {
			ActionsAllowing(observation.Observed(setting.AllowedActionsSelected), observation.Observed(true))
		})
	})
}
