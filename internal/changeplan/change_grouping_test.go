package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// groupingOf は、設定の定義のうち、member が属する変更予定のまとめ方を返す。
func groupingOf(t *testing.T, member setting.Key) settingdef.ChangeGrouping {
	t.Helper()
	g, ok := settingdef.All().GroupingOf(member)
	if !ok {
		t.Fatalf("GroupingOf(%s) found no grouping", member)
	}
	return g
}

// TestGroupedChange は、一つの要求で送るまとめ方のメンバーの変更予定を、計画の並びで一つの論理的な設定変更にまとめ、
// 変更予定のメンバーだけを、メンバーの更新エンドポイントへの一つの更新操作で送ることを確かめる。基準は、まとめた各変更予定の計画時の観測結果とその副作用の設定である。
// テスト用のまとめ方は、現行のまとめ方に依存しない General の設定の組である。
//
//trace:checks INV-001 INV-004 FR-010 FR-012
func TestGroupedChange(t *testing.T) {
	grouping := settingdef.ChangeGrouping{Members: []setting.Key{setting.HasIssues, setting.HasProjects}, Requests: settingdef.GroupedInOneRequest}
	plan := func(key setting.Key, observed, desired bool) SettingPlan {
		judgment := MismatchJudgment(Applicable())
		if observed == desired {
			judgment = MatchJudgment()
		}
		return SettingPlan{Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Judgment: judgment}
	}
	issues, projects, wiki := plan(setting.HasIssues, false, true), plan(setting.HasProjects, true, false), plan(setting.HasWiki, false, true)
	managed := []configuration.ManagedSetting{{Unit: issues.Unit, Desired: issues.Desired}, {Unit: projects.Unit, Desired: projects.Desired}}
	want := LogicalChange{
		ManagedSettings: managed,
		Operations: []UpdateOperation{{
			Endpoint:   settingdef.All().UpdateEndpointOf(setting.HasIssues),
			SentValues: []settingdef.SentValue{settingdef.SendValue(issues.Unit, issues.Desired), settingdef.SendValue(projects.Unit, projects.Desired)},
			PreconditionBases: []PreconditionBasis{
				{Unit: issues.Unit, AnticipatedValue: AnticipateUnchanged(issues.Observed)},
				{Unit: projects.Unit, AnticipatedValue: AnticipateUnchanged(projects.Observed)},
			},
		}},
	}
	if got := groupedChange(grouping, []SettingPlan{wiki, issues, projects}, settingdef.All()); !reflect.DeepEqual(got, want) {
		t.Errorf("groupedChange() =\n%+v\nwant\n%+v", got, want)
	}

	panics := []struct {
		name     string
		grouping settingdef.ChangeGrouping
		settings []SettingPlan
	}{
		{name: "grouping without a planned change of its members panics", grouping: grouping, settings: []SettingPlan{plan(setting.HasIssues, true, true), wiki}},
		{
			name:     "grouping sent in sequential requests panics because it is not one update",
			grouping: settingdef.ChangeGrouping{Members: []setting.Key{setting.HasIssues}, Requests: settingdef.GroupedInSequentialRequests},
			settings: []SettingPlan{issues},
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			// 空の期待状態を引いた runtime error ではなく、不変条件の破れとして止まることを確かめる
			defer func() {
				if _, ok := recover().(string); !ok {
					t.Error("groupedChange() did not panic as a broken invariant")
				}
			}()
			_ = groupedChange(tc.grouping, tc.settings, settingdef.All())
		})
	}
}

// TestGroupedChange_DefaultSetup は、Default setup の変更予定を一つの論理的な設定変更にまとめ、
// 変更予定の設定だけを一つの更新操作で送ることを確かめる。基準は、まとめた設定それぞれの計画時の観測結果と、未構成にする変更の副作用の3設定である (Security の設計の論理的な設定変更と更新操作)。
//
//trace:checks FR-011 INV-004
func TestGroupedChange_DefaultSetup(t *testing.T) {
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
			{Kind: settingdef.SideEffectDefaultSetupLanguagesDiscarded, Observed: languages},
			{Kind: settingdef.SideEffectDefaultSetupQuerySuiteDiscarded, Observed: querySuite},
			{Kind: settingdef.SideEffectDefaultSetupThreatModelDiscarded, Observed: threatModel},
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
	// operation は、管理設定 sent を Default setup の更新エンドポイントへ送り、bases を基準にする更新操作。
	operation := func(sent []configuration.ManagedSetting, bases ...PreconditionBasis) UpdateOperation {
		return UpdateOperation{Endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultSetupThreatModel), SentValues: sentValuesFrom(sent), PreconditionBases: bases}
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
				Operations: []UpdateOperation{operation(managed(configure, languagesNotComparable, querySuiteNotComparable),
					PreconditionBasis{Unit: configure.Unit, AnticipatedValue: AnticipateUnchanged(configure.Observed)},
					PreconditionBasis{Unit: languagesNotComparable.Unit, AnticipatedValue: AnticipateUnchanged(unconfiguredSetting)},
					PreconditionBasis{Unit: querySuiteNotComparable.Unit, AnticipatedValue: AnticipateUnchanged(unconfiguredSetting)},
				)},
			},
		},
		{
			name:     "a configured state that matches is neither sent nor a basis",
			settings: []SettingPlan{keepConfigured, languagesMismatch, querySuiteMatch},
			want: LogicalChange{
				ManagedSettings: managed(languagesMismatch),
				Operations:      []UpdateOperation{operation(managed(languagesMismatch), PreconditionBasis{Unit: languagesMismatch.Unit, AnticipatedValue: AnticipateUnchanged(languages)})},
			},
		},
		{
			name:     "not configuring sends only the state with the discarded settings as bases and side effects",
			settings: []SettingPlan{autoMerge, unconfigure},
			want: LogicalChange{
				ManagedSettings: managed(unconfigure),
				Operations: []UpdateOperation{operation(managed(unconfigure),
					PreconditionBasis{Unit: unconfigure.Unit, AnticipatedValue: AnticipateUnchanged(unconfigure.Observed)},
					PreconditionBasis{Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), AnticipatedValue: AnticipateUnchanged(languages)},
					PreconditionBasis{Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), AnticipatedValue: AnticipateUnchanged(querySuite)},
					PreconditionBasis{Unit: setting.RepositorySettingUnit(setting.DefaultSetupThreatModel), AnticipatedValue: AnticipateUnchanged(threatModel)},
				)},
				SideEffectSettings: []setting.Unit{setting.RepositorySettingUnit(setting.DefaultSetupLanguages), setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), setting.RepositorySettingUnit(setting.DefaultSetupThreatModel)},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := groupedChange(groupingOf(t, setting.DefaultSetupState), tc.settings, settingdef.All()); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("groupedChange() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestFollowerOf は、順に要求を送るまとめ方の先頭のメンバーの変更予定に続けて送る後続のメンバーを、
// 先頭の期待値が後続の更新の前提を成り立たせ、後続が同じ計画で比較不能なときに限って返すことを確かめる。
// テスト用の事実は、Issues のあとに Wiki を送り、Wiki の更新は Issues が有効であることを前提とする。
func TestFollowerOf(t *testing.T) {
	definitions := settingdef.Definitions{
		UpdatePrerequisites: []settingdef.UpdatePrerequisite{settingdef.RejectedWithout(setting.HasWiki, setting.HasIssues, settingdef.RequiresValue(setting.BoolValue(true)), 422)},
		ChangeGroupings:     []settingdef.ChangeGrouping{{Members: []setting.Key{setting.HasIssues, setting.HasWiki}, Requests: settingdef.GroupedInSequentialRequests}},
	}
	plan := func(key setting.Key, desired bool, judgment Judgment) SettingPlan {
		return SettingPlan{Unit: setting.RepositorySettingUnit(key), Desired: setting.BoolValue(desired), Judgment: judgment}
	}
	enablingIssues := plan(setting.HasIssues, true, MismatchJudgment(Applicable()))
	disablingIssues := plan(setting.HasIssues, false, MismatchJudgment(Applicable()))
	wikiNotComparable := plan(setting.HasWiki, true, NotComparableJudgment(Applicable()))
	wikiMismatch := plan(setting.HasWiki, true, MismatchJudgment(Applicable()))
	cases := []struct {
		name         string
		leader       SettingPlan
		settings     []SettingPlan
		wantFollower bool
		wantRequired bool
	}{
		{name: "leader enabling the prerequisite is followed by the not comparable follower", leader: enablingIssues, settings: []SettingPlan{enablingIssues, wikiNotComparable}, wantFollower: true, wantRequired: true},
		{name: "leader enabling the prerequisite without the follower has no follower but requires one", leader: enablingIssues, settings: []SettingPlan{enablingIssues}, wantRequired: true},
		{name: "leader enabling the prerequisite with a mismatched follower has no follower", leader: enablingIssues, settings: []SettingPlan{enablingIssues, wikiMismatch}, wantRequired: true},
		{name: "leader not enabling the prerequisite has no follower", leader: disablingIssues, settings: []SettingPlan{disablingIssues, wikiNotComparable}},
		{name: "leader that matches has no follower", leader: plan(setting.HasIssues, true, MatchJudgment()), settings: []SettingPlan{wikiNotComparable}, wantRequired: true},
		{name: "member other than the leader has no follower", leader: wikiNotComparable, settings: []SettingPlan{enablingIssues, wikiNotComparable}},
		{name: "setting outside groupings has no follower", leader: plan(setting.HasProjects, true, MismatchJudgment(Applicable())), settings: []SettingPlan{wikiNotComparable}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := followerOf(tc.leader, tc.settings, definitions)
			if ok != tc.wantFollower || (ok && !got.Unit.Same(wikiNotComparable.Unit)) {
				t.Errorf("followerOf() = %+v, %t, want the follower %t", got, ok, tc.wantFollower)
			}
			if got := requiresFollower(tc.leader, definitions); got != tc.wantRequired {
				t.Errorf("requiresFollower() = %t, want %t", got, tc.wantRequired)
			}
		})
	}

	t.Run("grouping sent in one request has no follower", func(t *testing.T) {
		oneRequest := definitions
		oneRequest.ChangeGroupings = []settingdef.ChangeGrouping{{Members: []setting.Key{setting.HasIssues, setting.HasWiki}, Requests: settingdef.GroupedInOneRequest}}
		if _, ok := followerOf(enablingIssues, []SettingPlan{enablingIssues, wikiNotComparable}, oneRequest); ok {
			t.Error("followerOf() found a follower of a grouping sent in one request")
		}
		if requiresFollower(enablingIssues, oneRequest) {
			t.Error("requiresFollower() = true for a grouping sent in one request")
		}
	})
}
