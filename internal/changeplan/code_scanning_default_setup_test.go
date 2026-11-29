package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestDefaultSetupChange は、Default setup の変更予定を一つの論理的な設定変更にまとめ、
// 変更予定の設定だけを一つの更新操作で送ることを確かめる。基準は、まとめた設定それぞれの計画時の観測結果と、未構成にする変更の副作用の3設定である (Security の設計の論理的な設定変更と更新操作)。
//
//trace:checks FR-011 INV-004
func TestDefaultSetupChange(t *testing.T) {
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	notConfigured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)
	unconfiguredSetting := github.Unavailable[setting.Value](github.UnavailableDefaultSetupNotConfigured)
	languages := github.Observed(setting.CodeScanningLanguagesValue([]string{"go"}))
	querySuite := github.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))
	threatModel := github.Unavailable[setting.Value](github.UnavailableUnknownValue)

	configure := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupState}, Observed: github.Observed(notConfigured), Desired: configured, Result: Mismatch, Applicability: Applicable()}
	keepConfigured := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupState}, Observed: github.Observed(configured), Desired: configured, Result: Match}
	unconfigure := SettingPlan{
		Unit: setting.Unit{Key: setting.DefaultSetupState}, Observed: github.Observed(configured), Desired: notConfigured, Result: Mismatch, Applicability: Applicable(),
		SideEffects: []SideEffect{
			{Kind: SideEffectDefaultSetupLanguagesDiscarded, Observed: languages},
			{Kind: SideEffectDefaultSetupQuerySuiteDiscarded, Observed: querySuite},
			{Kind: SideEffectDefaultSetupThreatModelDiscarded, Observed: threatModel},
		},
	}
	languagesNotComparable := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupLanguages}, Observed: unconfiguredSetting, Desired: setting.CodeScanningLanguagesValue([]string{"go"}), Result: NotComparable, Applicability: Applicable()}
	querySuiteNotComparable := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupQuerySuite}, Observed: unconfiguredSetting, Desired: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), Result: NotComparable, Applicability: Applicable()}
	languagesMismatch := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupLanguages}, Observed: languages, Desired: setting.CodeScanningLanguagesValue([]string{"actions", "go"}), Result: Mismatch, Applicability: Applicable()}
	querySuiteMatch := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupQuerySuite}, Observed: querySuite, Desired: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), Result: Match}
	autoMerge := SettingPlan{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch, Applicability: Applicable()}

	managed := func(plans ...SettingPlan) []configuration.ManagedSetting {
		var settings []configuration.ManagedSetting
		for _, s := range plans {
			settings = append(settings, configuration.ManagedSetting{Unit: s.Unit, Desired: s.Desired})
		}
		return settings
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     LogicalChange
	}{
		{
			name:     "configuring with languages and a query suite sends the state and the settings in one operation",
			settings: []SettingPlan{configure, languagesNotComparable, querySuiteNotComparable},
			want: LogicalChange{
				DesiredState: managed(configure, languagesNotComparable, querySuiteNotComparable),
				Operations: []UpdateOperation{{Kind: DefaultSetupUpdate, Unit: configure.Unit, Settings: managed(configure, languagesNotComparable, querySuiteNotComparable), PreconditionBases: []PreconditionBasis{
					{Unit: configure.Unit, AnticipatedValue: AnticipateUnchanged(configure.Observed)},
					{Unit: languagesNotComparable.Unit, AnticipatedValue: AnticipateUnchanged(unconfiguredSetting)},
					{Unit: querySuiteNotComparable.Unit, AnticipatedValue: AnticipateUnchanged(unconfiguredSetting)},
				}}},
			},
		},
		{
			name:     "a configured state that matches is neither sent nor a basis",
			settings: []SettingPlan{keepConfigured, languagesMismatch, querySuiteMatch},
			want: LogicalChange{
				DesiredState: managed(languagesMismatch),
				Operations: []UpdateOperation{{Kind: DefaultSetupUpdate, Unit: languagesMismatch.Unit, Settings: managed(languagesMismatch), PreconditionBases: []PreconditionBasis{
					{Unit: languagesMismatch.Unit, AnticipatedValue: AnticipateUnchanged(languages)},
				}}},
			},
		},
		{
			name:     "not configuring sends only the state with the discarded settings as bases and side effects",
			settings: []SettingPlan{autoMerge, unconfigure},
			want: LogicalChange{
				DesiredState: managed(unconfigure),
				Operations: []UpdateOperation{{Kind: DefaultSetupUpdate, Unit: unconfigure.Unit, Settings: managed(unconfigure), PreconditionBases: []PreconditionBasis{
					{Unit: unconfigure.Unit, AnticipatedValue: AnticipateUnchanged(unconfigure.Observed)},
					{Unit: setting.Unit{Key: setting.DefaultSetupLanguages}, AnticipatedValue: AnticipateUnchanged(languages)},
					{Unit: setting.Unit{Key: setting.DefaultSetupQuerySuite}, AnticipatedValue: AnticipateUnchanged(querySuite)},
					{Unit: setting.Unit{Key: setting.DefaultSetupThreatModel}, AnticipatedValue: AnticipateUnchanged(threatModel)},
				}}},
				SideEffectSettings: []setting.Unit{{Key: setting.DefaultSetupLanguages}, {Key: setting.DefaultSetupQuerySuite}, {Key: setting.DefaultSetupThreatModel}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := defaultSetupChange(tc.settings); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("defaultSetupChange() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDefaultSetupChangeWithoutPlannedChangePanics は、Default setup の変更予定がない計画からは送るものがなく、不変条件の破れとして止まることを確かめる。
func TestDefaultSetupChangeWithoutPlannedChangePanics(t *testing.T) {
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	match := SettingPlan{Unit: setting.Unit{Key: setting.DefaultSetupState}, Observed: github.Observed(configured), Desired: configured, Result: Match}
	defer func() {
		if recover() == nil {
			t.Error("defaultSetupChange() did not panic")
		}
	}()
	_ = defaultSetupChange([]SettingPlan{match})
}
