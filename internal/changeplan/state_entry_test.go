package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestStateEntries は、変更予定が入れる状態の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki の期待値が Actions の有効を含む。比較不能の理由は観測が作れる上位の設定 (Actions の有効状態と Default setup の状態) で作る。
func TestStateEntries(t *testing.T) {
	enabled := setting.BoolValue(true)
	definitions := settingdef.Definitions{ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasWiki, Implied: setting.ActionsEnabled, Value: enabled}}}
	wiki := setting.RepositorySettingUnit(setting.HasWiki)
	unavailable := func(reason observation.UnavailableReason) observation.SettingObservation[setting.Value] {
		return observation.Unavailable[setting.Value](reason)
	}
	actionsDisabled := unavailable(observation.UpperSettingState(setting.ActionsEnabled))
	cases := []struct {
		name     string
		result   ReconciliationResult
		observed observation.SettingObservation[setting.Value]
		want     []stateEntry
	}{
		{
			name: "mismatch enters its own setting with its desired value", result: Mismatch, observed: observation.Observed(setting.BoolValue(false)),
			want: []stateEntry{{key: setting.HasWiki, value: enabled, before: observation.Observed(setting.BoolValue(false))}},
		},
		{
			name: "not comparable because of the implied upper setting enters the upper setting with the implied value", result: NotComparable, observed: actionsDisabled,
			want: []stateEntry{{key: setting.ActionsEnabled, value: enabled, before: actionsDisabled}},
		},
		{name: "not comparable because of another upper setting enters nothing", result: NotComparable, observed: unavailable(observation.UpperSettingState(setting.DefaultSetupState))},
		{name: "not comparable for an unverifiable reason enters nothing", result: NotComparable, observed: unavailable(observation.UnverifiableUnknownValue)},
		{name: "match enters nothing", result: Match, observed: observation.Observed(enabled)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stateEntries(wiki, tc.result, tc.observed, enabled, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("stateEntries() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestStateEntry_WasOutside は、入る前に状態を満たしていなかったかを、自身の不一致では計画時の観測値で、
// 期待値が含む状態による入りでは、上位の設定の状態の取得条件で比較不能だったことから決めることを確かめる。
func TestStateEntry_WasOutside(t *testing.T) {
	required := settingdef.RequiresValue(setting.BoolValue(true))
	cases := []struct {
		name  string
		entry stateEntry
		want  bool
	}{
		{name: "observed value not satisfying the state was outside", entry: stateEntry{before: observation.Observed(setting.BoolValue(false))}, want: true},
		{name: "observed value satisfying the state was inside", entry: stateEntry{before: observation.Observed(setting.BoolValue(true))}},
		{name: "unavailable because of the upper setting state was outside", entry: stateEntry{before: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.entry.wasOutside(required); got != tc.want {
				t.Errorf("wasOutside() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestRestoredSideEffectsOf は、状態の入りが戻す副作用を、起こす設定を戻すと戻る副作用で、入る値が保たれる状態を満たし、
// 入る前は保たれる状態の外だったものに限ることを、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki が有効の状態を離れると Issues と Projects を無効にし、Issues の副作用だけが Wiki を戻すと戻る。
func TestRestoredSideEffectsOf(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	kept := settingdef.RequiresValue(enabled)
	restored := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasWiki, kept, setting.HasIssues, disabled).RestoredOnReturn()
	notRestored := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasWiki, kept, setting.HasProjects, disabled)
	definitions := settingdef.Definitions{ValueSideEffects: []settingdef.ValueSideEffect{restored, notRestored}}
	cases := []struct {
		name  string
		entry stateEntry
		want  []settingdef.ValueSideEffect
	}{
		{
			name:  "entering the kept state from outside restores only the side effect restored on return",
			entry: stateEntry{key: setting.HasWiki, value: enabled, before: observation.Observed(disabled)},
			want:  []settingdef.ValueSideEffect{restored},
		},
		{name: "entering a value outside the kept state restores nothing", entry: stateEntry{key: setting.HasWiki, value: disabled, before: observation.Observed(disabled)}},
		{name: "entering from inside the kept state restores nothing", entry: stateEntry{key: setting.HasWiki, value: enabled, before: observation.Observed(enabled)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := restoredSideEffectsOf(tc.entry, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("restoredSideEffectsOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
