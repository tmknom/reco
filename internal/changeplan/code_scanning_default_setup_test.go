package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestDefaultSetupChange は、Default setup の変更予定を一つの論理的な設定変更にまとめ、
// 変更予定の設定だけを一つの更新操作で送ることを確かめる。基準は、まとめた設定それぞれの計画時の観測結果と、未構成にする変更の副作用の3設定である (Security の設計の論理的な設定変更と更新操作)。
//
//trace:checks FR-011 INV-004
func TestDefaultSetupChange(t *testing.T) {
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	notConfigured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)
	unconfiguredSetting := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState))
	languages := observation.Observed(setting.CodeScanningLanguagesValue([]string{"go"}))
	querySuite := observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))
	threatModel := observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)

	configure := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(notConfigured), Desired: configured, Judgment: MismatchJudgment(Applicable())}
	keepConfigured := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(configured), Desired: configured, Judgment: MatchJudgment()}
	unconfigure := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(configured), Desired: notConfigured, Judgment: MismatchJudgment(Applicable()),
		SideEffects: []SideEffect{
			{Kind: SideEffectDefaultSetupLanguagesDiscarded, Observed: languages},
			{Kind: SideEffectDefaultSetupQuerySuiteDiscarded, Observed: querySuite},
			{Kind: SideEffectDefaultSetupThreatModelDiscarded, Observed: threatModel},
		},
	}
	languagesNotComparable := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Observed: unconfiguredSetting, Desired: setting.CodeScanningLanguagesValue([]string{"go"}), Judgment: NotComparableJudgment(Applicable())}
	querySuiteNotComparable := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Observed: unconfiguredSetting, Desired: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), Judgment: NotComparableJudgment(Applicable())}
	languagesMismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Observed: languages, Desired: setting.CodeScanningLanguagesValue([]string{"actions", "go"}), Judgment: MismatchJudgment(Applicable())}
	querySuiteMatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Observed: querySuite, Desired: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), Judgment: MatchJudgment()}
	autoMerge := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}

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
				ManagedSettings: managed(configure, languagesNotComparable, querySuiteNotComparable),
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
				ManagedSettings: managed(languagesMismatch),
				Operations: []UpdateOperation{{Kind: DefaultSetupUpdate, Unit: languagesMismatch.Unit, Settings: managed(languagesMismatch), PreconditionBases: []PreconditionBasis{
					{Unit: languagesMismatch.Unit, AnticipatedValue: AnticipateUnchanged(languages)},
				}}},
			},
		},
		{
			name:     "not configuring sends only the state with the discarded settings as bases and side effects",
			settings: []SettingPlan{autoMerge, unconfigure},
			want: LogicalChange{
				ManagedSettings: managed(unconfigure),
				Operations: []UpdateOperation{{Kind: DefaultSetupUpdate, Unit: unconfigure.Unit, Settings: managed(unconfigure), PreconditionBases: []PreconditionBasis{
					{Unit: unconfigure.Unit, AnticipatedValue: AnticipateUnchanged(unconfigure.Observed)},
					{Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), AnticipatedValue: AnticipateUnchanged(languages)},
					{Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), AnticipatedValue: AnticipateUnchanged(querySuite)},
					{Unit: setting.RepositorySettingUnit(setting.DefaultSetupThreatModel), AnticipatedValue: AnticipateUnchanged(threatModel)},
				}}},
				SideEffectSettings: []setting.Unit{setting.RepositorySettingUnit(setting.DefaultSetupLanguages), setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), setting.RepositorySettingUnit(setting.DefaultSetupThreatModel)},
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
	match := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(configured), Desired: configured, Judgment: MatchJudgment()}
	defer func() {
		if recover() == nil {
			t.Error("defaultSetupChange() did not panic")
		}
	}()
	_ = defaultSetupChange([]SettingPlan{match})
}
