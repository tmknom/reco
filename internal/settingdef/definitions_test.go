package settingdef

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// testDefinitions は、現行の設定の関係に依存しない、引くメソッドのテスト用の事実。
// 取得条件は HasWiki を上位、HasIssues をその下位、HasProjects を HasIssues の下位とする連なりと、HasWiki の下位の IsTemplate である。
func testDefinitions() Definitions {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	return Definitions{
		UpperStateRetrievals: []RetrievalUnderUpperState{
			KeptOutside(setting.HasIssues, setting.HasWiki, RequiresValue(enabled)),
			DiscardedOutside(setting.HasProjects, setting.HasIssues, RequiresValue(enabled), SideEffectSelectedActionsDiscarded),
			KeptOutside(setting.IsTemplate, setting.HasWiki, RequiresValue(enabled)),
		},
		VisibilityRetrievals: []RetrievalInVisibility{
			{Setting: setting.HasWiki, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
			{Setting: setting.AllowAutoMerge, UnavailableIn: repository.VisibilityPublic, Meaning: VisibilityNotAppliedByGitHub},
		},
		ParentRetrievals: []RetrievalUnderParent{{Setting: setting.EnvironmentWaitTimer, Parent: setting.EnvironmentResource}},
		ImpliedStates:    []ImpliedState{{Setting: setting.Topics, Implied: setting.HasWiki, Value: enabled}},
		ValueSideEffects: []ValueSideEffect{
			ValueChangedOutside(SideEffectPreventSelfReviewDiscarded, setting.HasWiki, RequiresValue(enabled), setting.AllowRebaseMerge, disabled).RestoredOnReturn(),
			ValueChangedOutside(SideEffectDefaultSetupTreatedAsNotConfigured, setting.HasIssues, RequiresValue(enabled), setting.AllowUpdateBranch, disabled),
		},
		UnobservedSideEffects: []UnobservedSideEffect{{Kind: SideEffectDependencyGraphEnabled, Cause: setting.HasIssues, Desired: enabled}},
		TransitionNotes: []TransitionNote{
			NoteOnEveryChange(setting.Description, NoteDefaultBranchChanged),
			NoteWhen(setting.Description, NoteOIDCSubjectChanged, func(observed, desired setting.Value) bool { return !observed.Bool() && desired.Bool() }),
		},
		UnknownValueNotations: []UnknownValueNotation{{Setting: setting.Homepage, Notation: "enabled: false with paused: true"}},
		Dependencies:          []Dependency{{Prerequisite: setting.HasIssues, Dependent: setting.HasWiki, DisabledDependent: disabled, DisabledKind: SideEffectPushProtectionDisabled}},
		UpdatePrerequisites: []UpdatePrerequisite{
			RejectedWithout(setting.HasWiki, setting.HasIssues, RequiresValue(enabled), http.StatusUnprocessableEntity),
			UnchangedWithout(setting.HasWiki, setting.HasProjects, enabled),
		},
		CombinationConstraints: []CombinationConstraint{{Members: []setting.Key{setting.HasIssues, setting.HasProjects}}},
		ValueRanges:            []ValueRange{{Setting: setting.RetentionDays, Magnitude: setting.Value.RetentionDays}},
		References:             []Reference{ReferenceToBranch(setting.DefaultBranch, setting.Value.DefaultBranch)},
		ChangeGroupings:        []ChangeGrouping{{Members: []setting.Key{setting.HasIssues, setting.HasProjects}, Requests: GroupedInOneRequest}},
	}
}

func TestDefinitions_PrerequisitesOf(t *testing.T) {
	d := testDefinitions()
	if got := d.PrerequisitesOf(setting.HasWiki); len(got) != 2 || got[0].Prerequisite() != setting.HasIssues || got[1].Prerequisite() != setting.HasProjects {
		t.Errorf("PrerequisitesOf(%s) = %+v, want the two prerequisites in order", setting.HasWiki, got)
	}
	if got := d.PrerequisitesOf(setting.HasIssues); got != nil {
		t.Errorf("PrerequisitesOf(%s) = %+v, want nil", setting.HasIssues, got)
	}
}

func TestDefinitions_DependencyOn(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.DependencyOn(setting.HasIssues); !ok || got.Dependent != setting.HasWiki {
		t.Errorf("DependencyOn(%s) = (%+v, %v), want the dependency of %s", setting.HasIssues, got, ok, setting.HasWiki)
	}
	if _, ok := d.DependencyOn(setting.HasWiki); ok {
		t.Errorf("DependencyOn(%s) found a dependency, want none", setting.HasWiki)
	}
}

func TestDefinitions_CombinationConstraintOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.CombinationConstraintOf(setting.HasProjects); !ok || !slices.Equal(got.Members, []setting.Key{setting.HasIssues, setting.HasProjects}) {
		t.Errorf("CombinationConstraintOf(%s) = (%+v, %v), want the constraint", setting.HasProjects, got, ok)
	}
	if _, ok := d.CombinationConstraintOf(setting.HasWiki); ok {
		t.Errorf("CombinationConstraintOf(%s) found a constraint, want none", setting.HasWiki)
	}
}

func TestDefinitions_ValueRangeOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.ValueRangeOf(setting.RetentionDays); !ok || got.Magnitude(setting.RetentionDaysValue(30)) != 30 {
		t.Errorf("ValueRangeOf(%s) = (%+v, %v), want the range", setting.RetentionDays, got, ok)
	}
	if _, ok := d.ValueRangeOf(setting.HasWiki); ok {
		t.Errorf("ValueRangeOf(%s) found a range, want none", setting.HasWiki)
	}
}

func TestDefinitions_ReferencesOf(t *testing.T) {
	d := testDefinitions()
	if got := d.ReferencesOf(setting.DefaultBranch); len(got) != 1 || got[0].Target() != ReferenceBranch {
		t.Errorf("ReferencesOf(%s) = %+v, want the branch reference", setting.DefaultBranch, got)
	}
	if got := d.ReferencesOf(setting.HasWiki); got != nil {
		t.Errorf("ReferencesOf(%s) = %+v, want nil", setting.HasWiki, got)
	}
}

func TestDefinitions_GroupingOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.GroupingOf(setting.HasProjects); !ok || !slices.Equal(got.Members, []setting.Key{setting.HasIssues, setting.HasProjects}) {
		t.Errorf("GroupingOf(%s) = (%+v, %v), want the grouping", setting.HasProjects, got, ok)
	}
	if _, ok := d.GroupingOf(setting.HasWiki); ok {
		t.Errorf("GroupingOf(%s) found a grouping, want none", setting.HasWiki)
	}
}

func TestDefinitions_UpperStateRetrievalOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.UpperStateRetrievalOf(setting.HasProjects); !ok || got.Lower() != setting.HasProjects || got.Upper() != setting.HasIssues {
		t.Errorf("UpperStateRetrievalOf(%s) = (%+v, %v), want the condition under %s", setting.HasProjects, got, ok, setting.HasIssues)
	}
	if _, ok := d.UpperStateRetrievalOf(setting.HasWiki); ok {
		t.Errorf("UpperStateRetrievalOf(%s) found a condition, want none", setting.HasWiki)
	}
}

func TestDefinitions_UpperStateRetrievalExplaining(t *testing.T) {
	cases := []struct {
		name      string
		lower     setting.Key
		upper     setting.Key
		wantLower setting.Key
		wantOK    bool
	}{
		{name: "the direct upper returns the condition of the setting", lower: setting.HasProjects, upper: setting.HasIssues, wantLower: setting.HasProjects, wantOK: true},
		{name: "an upper two levels up returns the condition of the setting under it", lower: setting.HasProjects, upper: setting.HasWiki, wantLower: setting.HasIssues, wantOK: true},
		{name: "an upper outside the chain is not found", lower: setting.IsTemplate, upper: setting.HasIssues},
	}
	d := testDefinitions()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := d.UpperStateRetrievalExplaining(tc.lower, tc.upper)
			if ok != tc.wantOK || (ok && (got.Lower() != tc.wantLower || got.Upper() != tc.upper)) {
				t.Errorf("UpperStateRetrievalExplaining(%s, %s) = (%+v, %v), want the condition of %s under %s (%v)", tc.lower, tc.upper, got, ok, tc.wantLower, tc.upper, tc.wantOK)
			}
		})
	}
}

func TestDefinitions_UpperStateRetrievalsUnder(t *testing.T) {
	d := testDefinitions()
	got := d.UpperStateRetrievalsUnder(setting.HasWiki)
	if len(got) != 2 || got[0].Lower() != setting.HasIssues || got[1].Lower() != setting.IsTemplate {
		t.Errorf("UpperStateRetrievalsUnder(%s) = %+v, want the conditions of %s and %s in order", setting.HasWiki, got, setting.HasIssues, setting.IsTemplate)
	}
	if got := d.UpperStateRetrievalsUnder(setting.HasProjects); got != nil {
		t.Errorf("UpperStateRetrievalsUnder(%s) = %+v, want nil", setting.HasProjects, got)
	}
}

func TestDefinitions_LowerSettingsOf(t *testing.T) {
	d := testDefinitions()
	if got, want := d.LowerSettingsOf(setting.HasWiki), []setting.Key{setting.HasIssues, setting.IsTemplate}; !slices.Equal(got, want) {
		t.Errorf("LowerSettingsOf(%s) = %v, want %v", setting.HasWiki, got, want)
	}
	if got := d.LowerSettingsOf(setting.HasProjects); got != nil {
		t.Errorf("LowerSettingsOf(%s) = %v, want nil", setting.HasProjects, got)
	}
}

// TestDefinitions_DescendantsOf は、下位の設定に下位の下位を含めることを確かめる。並びは使う側が管理の単位の並びにするため、比べない。
func TestDefinitions_DescendantsOf(t *testing.T) {
	d := testDefinitions()
	got := slices.Sorted(slices.Values(d.DescendantsOf(setting.HasWiki)))
	if want := slices.Sorted(slices.Values([]setting.Key{setting.HasIssues, setting.HasProjects, setting.IsTemplate})); !slices.Equal(got, want) {
		t.Errorf("DescendantsOf(%s) = %v, want %v", setting.HasWiki, got, want)
	}
	if got := d.DescendantsOf(setting.HasProjects); got != nil {
		t.Errorf("DescendantsOf(%s) = %v, want nil", setting.HasProjects, got)
	}
}

func TestDefinitions_VisibilityRetrievalOf(t *testing.T) {
	cases := []struct {
		name              string
		key               setting.Key
		wantOwner         setting.Key
		wantFound         bool
		wantUnavailableIn repository.Visibility
	}{
		{name: "a setting with its own fact returns it", key: setting.AllowAutoMerge, wantOwner: setting.AllowAutoMerge, wantFound: true, wantUnavailableIn: repository.VisibilityPublic},
		{name: "a lower setting returns the fact of its upper", key: setting.HasIssues, wantOwner: setting.HasWiki, wantFound: true, wantUnavailableIn: repository.VisibilityPrivate},
		{name: "a setting two levels down returns the fact of the top", key: setting.HasProjects, wantOwner: setting.HasWiki, wantFound: true, wantUnavailableIn: repository.VisibilityPrivate},
		{name: "a setting without any fact in its chain is not found", key: setting.DeleteBranchOnMerge},
	}
	d := testDefinitions()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := d.VisibilityRetrievalOf(tc.key)
			if ok != tc.wantFound || (ok && (got.Setting != tc.wantOwner || got.UnavailableIn != tc.wantUnavailableIn)) {
				t.Errorf("VisibilityRetrievalOf(%s) = (%+v, %v), want the fact of %s (%v)", tc.key, got, ok, tc.wantOwner, tc.wantFound)
			}
		})
	}
}

func TestDefinitions_ImpliedStatesOf(t *testing.T) {
	d := testDefinitions()
	if got := d.ImpliedStatesOf(setting.Topics); len(got) != 1 || got[0].Implied != setting.HasWiki {
		t.Errorf("ImpliedStatesOf(%s) = %+v, want the state of %s", setting.Topics, got, setting.HasWiki)
	}
	if got := d.ImpliedStatesOf(setting.HasWiki); got != nil {
		t.Errorf("ImpliedStatesOf(%s) = %+v, want nil", setting.HasWiki, got)
	}
}

// TestDefinitions_ValueSideEffectsCausedBy は、設定の依存関係から導いた副作用を、明示した副作用より前に返すことを確かめる。
func TestDefinitions_ValueSideEffectsCausedBy(t *testing.T) {
	d := testDefinitions()
	got := d.ValueSideEffectsCausedBy(setting.HasIssues)
	if len(got) != 2 || got[0].Affected() != setting.HasWiki || got[1].Affected() != setting.AllowUpdateBranch {
		t.Errorf("ValueSideEffectsCausedBy(%s) = %+v, want the effects on %s and %s in order", setting.HasIssues, got, setting.HasWiki, setting.AllowUpdateBranch)
	}
	if got := d.ValueSideEffectsCausedBy(setting.HasProjects); got != nil {
		t.Errorf("ValueSideEffectsCausedBy(%s) = %+v, want nil", setting.HasProjects, got)
	}
}

// TestDefinitions_ValueSideEffectsOn は、設定の依存関係から導いた副作用が、依存関係の属性を持つことを確かめる。
func TestDefinitions_ValueSideEffectsOn(t *testing.T) {
	d := testDefinitions()
	got := d.ValueSideEffectsOn(setting.HasWiki)
	if len(got) != 1 {
		t.Fatalf("ValueSideEffectsOn(%s) = %+v, want the effect derived from the dependency", setting.HasWiki, got)
	}
	e := got[0]
	if e.Kind() != SideEffectPushProtectionDisabled || e.Cause() != setting.HasIssues || !e.Kept().SatisfiedBy(setting.BoolValue(true)) || e.Kept().SatisfiedBy(setting.BoolValue(false)) ||
		!e.After().Equal(setting.BoolValue(false)) || e.IsRestoredOnReturn() {
		t.Errorf("ValueSideEffectsOn(%s) = %+v, want the effect of disabling %s", setting.HasWiki, e, setting.HasIssues)
	}
	if got := d.ValueSideEffectsOn(setting.AllowRebaseMerge); len(got) != 1 || got[0].Cause() != setting.HasWiki || !got[0].IsRestoredOnReturn() {
		t.Errorf("ValueSideEffectsOn(%s) = %+v, want the explicit effect restored on return", setting.AllowRebaseMerge, got)
	}
	if got := d.ValueSideEffectsOn(setting.HasIssues); got != nil {
		t.Errorf("ValueSideEffectsOn(%s) = %+v, want nil", setting.HasIssues, got)
	}
}

func TestDefinitions_UnobservedSideEffectsOf(t *testing.T) {
	d := testDefinitions()
	if got := d.UnobservedSideEffectsOf(setting.HasIssues); len(got) != 1 || got[0].Kind != SideEffectDependencyGraphEnabled {
		t.Errorf("UnobservedSideEffectsOf(%s) = %+v, want the effect on the dependency graph", setting.HasIssues, got)
	}
	if got := d.UnobservedSideEffectsOf(setting.HasWiki); got != nil {
		t.Errorf("UnobservedSideEffectsOf(%s) = %+v, want nil", setting.HasWiki, got)
	}
}

func TestDefinitions_TransitionNotesOf(t *testing.T) {
	d := testDefinitions()
	if got := d.TransitionNotesOf(setting.Description); len(got) != 2 || got[0].Kind() != NoteDefaultBranchChanged || got[1].Kind() != NoteOIDCSubjectChanged {
		t.Errorf("TransitionNotesOf(%s) = %+v, want the two notes in order", setting.Description, got)
	}
	if got := d.TransitionNotesOf(setting.HasWiki); got != nil {
		t.Errorf("TransitionNotesOf(%s) = %+v, want nil", setting.HasWiki, got)
	}
}

func TestDefinitions_UnknownValueNotationOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.UnknownValueNotationOf(setting.Homepage); !ok || got.Notation != "enabled: false with paused: true" {
		t.Errorf("UnknownValueNotationOf(%s) = (%+v, %v), want the notation", setting.Homepage, got, ok)
	}
	if _, ok := d.UnknownValueNotationOf(setting.HasWiki); ok {
		t.Errorf("UnknownValueNotationOf(%s) found a notation, want none", setting.HasWiki)
	}
}

// TestAll_ReturnsNewSlices は、呼び出し側が要素を書き換えても、次の All が変わらないことを確かめる。
func TestAll_ReturnsNewSlices(t *testing.T) {
	first := All()
	first.ChangeGroupings[0].Members[0] = setting.HasWiki
	if got := All().ChangeGroupings[0].Members[0]; got == setting.HasWiki {
		t.Errorf("All() shares the members of a grouping with an earlier call")
	}
}

// TestAll_EveryDependencyHasUpdatePrerequisite は、設定の依存関係のどの組にも、同じ組の更新の前提があることを確かめる。
// 依存関係は前提の設定を無効にすると依存する設定も無効にする関係で、依存する設定の更新もその前提を要するため。
func TestAll_EveryDependencyHasUpdatePrerequisite(t *testing.T) {
	d := All()
	for _, dependency := range d.Dependencies {
		if !slices.ContainsFunc(d.PrerequisitesOf(dependency.Dependent), func(p UpdatePrerequisite) bool { return p.Prerequisite() == dependency.Prerequisite }) {
			t.Errorf("dependency of %s on %s has no update prerequisite", dependency.Dependent, dependency.Prerequisite)
		}
	}
}

// TestAll_PrerequisiteComesFirst は、前提の設定が、管理の単位の並びで依存する設定より前にあり、同じ並びに属することを確かめる。
// 実行の順序は、前提を有効にする変更を依存する設定の変更より後に移さないため、計画の並びがこれを保つ。
func TestAll_PrerequisiteComesFirst(t *testing.T) {
	d := All()
	pairs := make([][2]setting.Key, 0, len(d.Dependencies)+len(d.UpdatePrerequisites))
	for _, dependency := range d.Dependencies {
		pairs = append(pairs, [2]setting.Key{dependency.Prerequisite, dependency.Dependent})
	}
	for _, p := range d.UpdatePrerequisites {
		pairs = append(pairs, [2]setting.Key{p.Prerequisite(), p.Dependent()})
	}
	for _, pair := range pairs {
		order := setting.RepositorySettingUnits()
		if pair[1].HasEnvironmentName() {
			order = setting.EnvironmentSettingUnits()
		}
		prerequisite, dependent := slices.Index(order, pair[0]), slices.Index(order, pair[1])
		if prerequisite < 0 || dependent < 0 || prerequisite >= dependent {
			t.Errorf("prerequisite %s does not come before %s in the same order of management units", pair[0], pair[1])
		}
	}
}

// TestAll_KeysAreManagementUnits は、どの事実のキーも、管理の単位の形であることを確かめる。
func TestAll_KeysAreManagementUnits(t *testing.T) {
	d := All()
	var keys []setting.Key
	for _, dependency := range d.Dependencies {
		keys = append(keys, dependency.Prerequisite, dependency.Dependent)
	}
	for _, p := range d.UpdatePrerequisites {
		keys = append(keys, p.Prerequisite(), p.Dependent())
	}
	for _, c := range d.CombinationConstraints {
		keys = append(keys, c.Members...)
	}
	for _, r := range d.ValueRanges {
		keys = append(keys, r.Setting)
	}
	for _, r := range d.References {
		keys = append(keys, r.Setting())
	}
	for _, g := range d.ChangeGroupings {
		keys = append(keys, g.Members...)
	}
	for _, c := range d.UpperStateRetrievals {
		keys = append(keys, c.Lower(), c.Upper())
	}
	for _, c := range d.VisibilityRetrievals {
		keys = append(keys, c.Setting)
	}
	for _, c := range d.ParentRetrievals {
		keys = append(keys, c.Setting, c.Parent)
	}
	for _, s := range d.ImpliedStates {
		keys = append(keys, s.Setting, s.Implied)
	}
	for _, e := range d.ValueSideEffects {
		keys = append(keys, e.Cause(), e.Affected())
	}
	for _, e := range d.UnobservedSideEffects {
		keys = append(keys, e.Cause)
	}
	for _, n := range d.TransitionNotes {
		keys = append(keys, n.Setting())
	}
	for _, n := range d.UnknownValueNotations {
		keys = append(keys, n.Setting)
	}
	for _, c := range d.MismatchCauses {
		keys = append(keys, c.Setting())
	}
	for _, c := range d.RejectionCauses {
		if c.sending != nil {
			keys = append(keys, *c.sending)
		}
	}
	for _, c := range d.UpdateEndpointContracts {
		keys = append(keys, c.Accepts...)
		keys = append(keys, c.Required...)
		keys = append(keys, c.ProcessedAfterAcceptance...)
		for _, s := range c.Observed {
			keys = append(keys, s.Key)
		}
	}
	for _, key := range keys {
		if !slices.Contains(setting.Keys(), key) {
			t.Errorf("%q is not a management unit", key)
		}
	}
}

// TestAll_SettingBelongsToOneFactOfEachKind は、一つの設定が、二つ以上の組み合わせの制約、値の範囲、まとめ方、
// 下位とする上位の設定の状態の取得条件、公開範囲の取得条件、属する先の取得条件、知らない値になる応答の表記に属さないことを確かめる。
// 引くメソッドは最初の一つだけを返すため。
func TestAll_SettingBelongsToOneFactOfEachKind(t *testing.T) {
	d := All()
	kinds := map[string][][]setting.Key{}
	for _, c := range d.UpperStateRetrievals {
		kinds["upper state retrieval"] = append(kinds["upper state retrieval"], []setting.Key{c.Lower()})
	}
	for _, c := range d.VisibilityRetrievals {
		kinds["visibility retrieval"] = append(kinds["visibility retrieval"], []setting.Key{c.Setting})
	}
	for _, c := range d.ParentRetrievals {
		kinds["parent retrieval"] = append(kinds["parent retrieval"], []setting.Key{c.Setting})
	}
	for _, n := range d.UnknownValueNotations {
		kinds["unknown value notation"] = append(kinds["unknown value notation"], []setting.Key{n.Setting})
	}
	for _, c := range d.CombinationConstraints {
		kinds["combination constraint"] = append(kinds["combination constraint"], c.Members)
	}
	for _, r := range d.ValueRanges {
		kinds["value range"] = append(kinds["value range"], []setting.Key{r.Setting})
	}
	for _, g := range d.ChangeGroupings {
		kinds["change grouping"] = append(kinds["change grouping"], g.Members)
	}
	for kind, memberships := range kinds {
		seen := map[setting.Key]bool{}
		for _, members := range memberships {
			for _, key := range members {
				if seen[key] {
					t.Errorf("%s belongs to two facts of %s", key, kind)
				}
				seen[key] = true
			}
		}
	}
}

// TestAll_CombinationConstraintIsGroupedInOneRequest は、組み合わせの制約のメンバーが、一つの要求で送るまとめ方のメンバーと一致することを確かめる。
// 変更予定ごとに送ると、先に送る要求が組み合わせを満たさずに拒否され得るため。
func TestAll_CombinationConstraintIsGroupedInOneRequest(t *testing.T) {
	d := All()
	for _, c := range d.CombinationConstraints {
		g, ok := d.GroupingOf(c.Members[0])
		if !ok || g.Requests != GroupedInOneRequest || !slices.Equal(slices.Sorted(slices.Values(g.Members)), slices.Sorted(slices.Values(c.Members))) {
			t.Errorf("combination constraint of %v is not grouped in one request with the same members", c.Members)
		}
	}
}

// TestAll_SettingsUnderDefaultSetupStateRequireConfigured は、Default setup の状態の下位の設定のどれにも、構成済みを前提とする更新の前提があることを確かめる。
func TestAll_SettingsUnderDefaultSetupStateRequireConfigured(t *testing.T) {
	d := All()
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	for _, key := range d.LowerSettingsOf(setting.DefaultSetupState) {
		if !slices.ContainsFunc(d.PrerequisitesOf(key), func(p UpdatePrerequisite) bool {
			return p.Prerequisite() == setting.DefaultSetupState && p.Required().SatisfiedBy(configured) && p.RejectsWith(http.StatusUnprocessableEntity)
		}) {
			t.Errorf("%s has no update prerequisite on the configured default setup", key)
		}
	}
}

// TestAll_UpdatePrerequisites は、更新の前提ごとに、前提の設定と満たさないときの応答と前提が要る遷移が、設定ごとの設計の定めるものであることを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストで、属性を書き違えると一般規則の判断が黙って変わるため置く。
func TestAll_UpdatePrerequisites(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	cases := []struct {
		dependent    setting.Key
		prerequisite setting.Key
		response     UnsatisfiedResponse
		rejectedWith int
		satisfiedBy  setting.Value
		appliesTo    []setting.Value
		notAppliesTo []setting.Value
	}{
		{dependent: setting.SquashMergeCommit, prerequisite: setting.AllowSquashMerge, response: ResponseRejected, rejectedWith: http.StatusUnprocessableEntity, satisfiedBy: enabled},
		{dependent: setting.MergeCommit, prerequisite: setting.AllowMergeCommit, response: ResponseRejected, rejectedWith: http.StatusUnprocessableEntity, satisfiedBy: enabled},
		{dependent: setting.SHAPinningRequired, prerequisite: setting.ActionsEnabled, response: ResponseAcceptedChangingPrerequisite, satisfiedBy: enabled, appliesTo: []setting.Value{enabled, disabled}},
		{dependent: setting.SelectedActions, prerequisite: setting.AllowedActions, response: ResponseRejected, rejectedWith: http.StatusConflict, satisfiedBy: setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)},
		{
			dependent: setting.EnvironmentPreventSelfReview, prerequisite: setting.EnvironmentReviewerSet, response: ResponseRejected, rejectedWith: http.StatusUnprocessableEntity,
			satisfiedBy: setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), appliesTo: []setting.Value{enabled, disabled},
		},
		{
			dependent: setting.DependabotSecurityUpdates, prerequisite: setting.DependabotAlerts, response: ResponseRejected, rejectedWith: http.StatusUnprocessableEntity, satisfiedBy: enabled,
			appliesTo: []setting.Value{setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)},
		},
		{dependent: setting.RepositoryPushProtection, prerequisite: setting.SecretScanningEnabled, response: ResponseAcceptedUnchanged, satisfiedBy: enabled, appliesTo: []setting.Value{enabled}, notAppliesTo: []setting.Value{disabled}},
	}
	d := All()
	for _, tc := range cases {
		t.Run(string(tc.dependent), func(t *testing.T) {
			got := d.PrerequisitesOf(tc.dependent)
			if len(got) != 1 {
				t.Fatalf("PrerequisitesOf(%s) = %+v, want one", tc.dependent, got)
			}
			p := got[0]
			if p.Prerequisite() != tc.prerequisite || p.Response() != tc.response || !p.Required().SatisfiedBy(tc.satisfiedBy) {
				t.Errorf("prerequisite of %s = %+v, want %s with response %d satisfied by %v", tc.dependent, p, tc.prerequisite, tc.response, tc.satisfiedBy)
			}
			if tc.rejectedWith != 0 && !p.RejectsWith(tc.rejectedWith) {
				t.Errorf("prerequisite of %s does not reject with %d", tc.dependent, tc.rejectedWith)
			}
			for _, v := range tc.appliesTo {
				if !p.AppliesTo(v) {
					t.Errorf("AppliesTo(%v) = false, want true", v)
				}
			}
			for _, v := range tc.notAppliesTo {
				if p.AppliesTo(v) {
					t.Errorf("AppliesTo(%v) = true, want false", v)
				}
			}
		})
	}
}

// TestAll_CombinationConstraints は、組み合わせの制約がマージ方式の三つだけであることを確かめる。
// Ruleset が許可するマージ方式 (allowed_merge_methods) を General のマージ方式と照らさないことも、ここで確かめる (Rulesets の設計の適用可能性と副作用)。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_CombinationConstraints(t *testing.T) {
	want := []CombinationConstraint{{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}}
	if got := All().CombinationConstraints; !reflect.DeepEqual(got, want) {
		t.Errorf("CombinationConstraints = %+v, want %+v", got, want)
	}
}

// TestAll_ValueRanges は、保持日数の値の範囲が、期待値の日数を上限と比べることを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ValueRanges(t *testing.T) {
	r, ok := All().ValueRangeOf(setting.RetentionDays)
	if !ok || r.Magnitude(setting.RetentionDaysValue(90)) != 90 {
		t.Errorf("ValueRangeOf(%s) = (%+v, %v), want the range read from the days", setting.RetentionDays, r, ok)
	}
}

// TestAll_References は、デフォルトブランチがブランチを、Ruleset が required_deployments の Environment を参照することを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_References(t *testing.T) {
	d := All()
	branch := d.ReferencesOf(setting.DefaultBranch)
	if len(branch) != 1 || branch[0].Target() != ReferenceBranch || !slices.Equal(branch[0].Names(setting.DefaultBranchValue("develop")), []string{"develop"}) {
		t.Errorf("ReferencesOf(%s) = %+v, want the branch of the desired value", setting.DefaultBranch, branch)
	}
	environments := d.ReferencesOf(setting.RulesetResource)
	ruleset := setting.RulesetValue(setting.Ruleset{Rules: []setting.RulesetRule{setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"production", "staging"}})}})
	if len(environments) != 1 || environments[0].Target() != ReferenceEnvironment || !slices.Equal(environments[0].Names(ruleset), []string{"production", "staging"}) {
		t.Errorf("ReferencesOf(%s) = %+v, want the environments of required_deployments", setting.RulesetResource, environments)
	}
	if got, ok := environments[0].NoteWhenTargetDeleted(); !ok || got != NoteEnvironmentStillRequiredByRulesets {
		t.Errorf("NoteWhenTargetDeleted() of %s = (%v, %v), want (%v, true)", setting.RulesetResource, got, ok, NoteEnvironmentStillRequiredByRulesets)
	}
	if got, ok := branch[0].NoteWhenTargetDeleted(); ok {
		t.Errorf("NoteWhenTargetDeleted() of %s = (%v, true), want no note because reco never deletes a branch", setting.DefaultBranch, got)
	}
}

// TestAll_ChangeGroupings は、まとめ方ごとのメンバーと要求の送り方を確かめる。メンバーの並びは要求に入れる並びである。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ChangeGroupings(t *testing.T) {
	cases := []struct {
		members  []setting.Key
		requests GroupingRequests
	}{
		{members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}, requests: GroupedInOneRequest},
		{members: []setting.Key{setting.AllowedActions, setting.SelectedActions}, requests: GroupedInSequentialRequests},
		{
			requests: GroupedInOneRequest,
			members:  []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel},
		},
	}
	d := All()
	for _, tc := range cases {
		g, ok := d.GroupingOf(tc.members[0])
		if !ok || !slices.Equal(g.Members, tc.members) || g.Requests != tc.requests {
			t.Errorf("GroupingOf(%s) = (%+v, %v), want %v with requests %d", tc.members[0], g, ok, tc.members, tc.requests)
		}
	}
}

// TestAll_UpperStateRetrievals は、上位の設定の状態の取得条件ごとに、下位、上位、求める状態と、状態の外で下位の値を捨てるときの副作用の種類を確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストで、事実だけを足す変更もここで失敗させる。
func TestAll_UpperStateRetrievals(t *testing.T) {
	enabled := RequiresValue(setting.BoolValue(true))
	selected := RequiresValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected))
	configured := RequiresValue(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))
	type fact struct {
		lower, upper setting.Key
		required     RequiredState
		// discards は状態の外で下位の値を捨てる形であることで、kind は捨てる形の副作用の種類。
		discards bool
		kind     SideEffectKind
	}
	want := []fact{
		{lower: setting.AllowedActions, upper: setting.ActionsEnabled, required: enabled},
		{lower: setting.SelectedActions, upper: setting.AllowedActions, required: selected, discards: true, kind: SideEffectSelectedActionsDiscarded},
		{lower: setting.SHAPinningRequired, upper: setting.ActionsEnabled, required: enabled},
		{lower: setting.DefaultSetupLanguages, upper: setting.DefaultSetupState, required: configured, discards: true, kind: SideEffectDefaultSetupLanguagesDiscarded},
		{lower: setting.DefaultSetupQuerySuite, upper: setting.DefaultSetupState, required: configured, discards: true, kind: SideEffectDefaultSetupQuerySuiteDiscarded},
		{lower: setting.DefaultSetupThreatModel, upper: setting.DefaultSetupState, required: configured, discards: true, kind: SideEffectDefaultSetupThreatModelDiscarded},
	}
	var got []fact
	for _, c := range All().UpperStateRetrievals {
		kind, discards := c.DiscardedSideEffect()
		got = append(got, fact{lower: c.Lower(), upper: c.Upper(), required: c.Required(), discards: discards, kind: kind})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("UpperStateRetrievals = %+v, want %+v", got, want)
	}
}

// TestAll_VisibilityRetrievals は、公開範囲の取得条件ごとに、設定、観測できない公開範囲、その意味を確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_VisibilityRetrievals(t *testing.T) {
	want := []RetrievalInVisibility{
		{Setting: setting.ActionsAccessLevel, UnavailableIn: repository.VisibilityPublic, Meaning: VisibilityNotAppliedByGitHub},
		{Setting: setting.ForkPullRequestApproval, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotAppliedByGitHub},
		{Setting: setting.PrivateForkPullRequestWorkflows, UnavailableIn: repository.VisibilityPublic, Meaning: VisibilityNotAppliedByGitHub},
		{Setting: setting.SecretScanningEnabled, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
		{Setting: setting.RepositoryPushProtection, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
		{Setting: setting.PrivateVulnerabilityReportingEnabled, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
		{Setting: setting.DefaultSetupState, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
		{Setting: setting.RulesetResource, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
	}
	if got := All().VisibilityRetrievals; !reflect.DeepEqual(got, want) {
		t.Errorf("VisibilityRetrievals = %+v, want %+v", got, want)
	}
}

// TestAll_ParentRetrievals は、Environment の中の設定と Environment Variable が、Environment を属する先とすることを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ParentRetrievals(t *testing.T) {
	var want []RetrievalUnderParent
	for _, key := range append(setting.EnvironmentSettingUnits(), setting.EnvironmentVariable) {
		want = append(want, RetrievalUnderParent{Setting: key, Parent: setting.EnvironmentResource})
	}
	if got := All().ParentRetrievals; !reflect.DeepEqual(got, want) {
		t.Errorf("ParentRetrievals = %+v, want %+v", got, want)
	}
}

// TestAll_ImpliedStates は、Actions 許可ポリシーの期待値が Actions の有効を含むことを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ImpliedStates(t *testing.T) {
	want := []ImpliedState{{Setting: setting.AllowedActions, Implied: setting.ActionsEnabled, Value: setting.BoolValue(true)}}
	if got := All().ImpliedStates; !reflect.DeepEqual(got, want) {
		t.Errorf("ImpliedStates = %+v, want %+v", got, want)
	}
}

// TestAll_ValueSideEffects は、値を変える副作用ごとに、種類、起こす設定、保たれる状態、受ける設定、副作用のあとの値、起こす設定を戻すと戻るかを確かめる。
// 設定の依存関係から導いたものを含め、起こす設定を管理の単位の並びで引く。事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ValueSideEffects(t *testing.T) {
	enabled := RequiresValue(setting.BoolValue(true))
	type fact struct {
		kind             SideEffectKind
		cause            setting.Key
		kept             RequiredState
		affected         setting.Key
		after            setting.Value
		restoredOnReturn bool
	}
	want := []fact{
		{
			kind: SideEffectDefaultSetupTreatedAsNotConfigured, cause: setting.ActionsEnabled, kept: enabled, affected: setting.DefaultSetupState,
			after: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured), restoredOnReturn: true,
		},
		{
			kind: SideEffectDependabotSecurityUpdatesDisabled, cause: setting.DependabotAlerts, kept: enabled, affected: setting.DependabotSecurityUpdates,
			after: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
		},
		{kind: SideEffectPushProtectionDisabled, cause: setting.SecretScanningEnabled, kept: enabled, affected: setting.RepositoryPushProtection, after: setting.BoolValue(false)},
		{
			kind: SideEffectPreventSelfReviewDiscarded, cause: setting.EnvironmentReviewerSet, kept: RequiresReviewers(), affected: setting.EnvironmentPreventSelfReview,
			after: setting.BoolValue(false),
		},
	}
	d := All()
	var got []fact
	for _, cause := range append(setting.RepositorySettingUnits(), setting.EnvironmentSettingUnits()...) {
		for _, e := range d.ValueSideEffectsCausedBy(cause) {
			got = append(got, fact{kind: e.Kind(), cause: e.Cause(), kept: e.Kept(), affected: e.Affected(), after: e.After(), restoredOnReturn: e.IsRestoredOnReturn()})
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value side effects = %+v, want %+v", got, want)
	}
}

// TestAll_UnobservedSideEffects は、Dependabot alerts の期待値ごとに、Dependency graph に起きる変化の種類を確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_UnobservedSideEffects(t *testing.T) {
	want := []UnobservedSideEffect{
		{Kind: SideEffectDependencyGraphEnabled, Cause: setting.DependabotAlerts, Desired: setting.BoolValue(true)},
		{Kind: SideEffectDependencyGraphDisabled, Cause: setting.DependabotAlerts, Desired: setting.BoolValue(false)},
	}
	if got := All().UnobservedSideEffects; !reflect.DeepEqual(got, want) {
		t.Errorf("UnobservedSideEffects = %+v, want %+v", got, want)
	}
}

// TestAll_TransitionNotes は、遷移の注記の事実ごとの設定と種類を、事実の並びで確かめる。並びは同じ設定に添える注記の並びになる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_TransitionNotes(t *testing.T) {
	type fact struct {
		setting setting.Key
		kind    PlannedChangeNoteKind
	}
	want := []fact{
		{setting: setting.DefaultBranch, kind: NoteDefaultBranchChanged},
		{setting: setting.PrivateForkPullRequestWorkflows, kind: NoteWriteTokensSentToForkWorkflows},
		{setting: setting.PrivateForkPullRequestWorkflows, kind: NoteSecretsAndVariablesSentToForkWorkflows},
		{setting: setting.OIDCSubject, kind: NoteOIDCSubjectChanged},
	}
	var got []fact
	for _, n := range All().TransitionNotes {
		got = append(got, fact{setting: n.Setting(), kind: n.Kind()})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TransitionNotes = %+v, want %+v", got, want)
	}
}

// TestAll_TransitionNotesOnEveryChange は、デフォルトブランチと subject のカスタマイズの注記が、向きによらず不一致なら添わることを確かめる。
func TestAll_TransitionNotesOnEveryChange(t *testing.T) {
	d := All()
	cases := []struct {
		key               setting.Key
		observed, desired setting.Value
	}{
		{key: setting.DefaultBranch, observed: setting.DefaultBranchValue("main"), desired: setting.DefaultBranchValue("develop")},
		{key: setting.OIDCSubject, observed: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true}), desired: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{})},
	}
	for _, tc := range cases {
		notes := d.TransitionNotesOf(tc.key)
		if len(notes) != 1 || !notes[0].Applies(tc.observed, tc.desired) || !notes[0].Applies(tc.desired, tc.observed) {
			t.Errorf("notes of %s = %+v, want one note applying in both directions", tc.key, notes)
		}
	}
}

// TestAll_PrivateForkPullRequestWorkflowNotes は、実行条件の注記が、変更前に送っていなかったものを送る変更にだけ添わることを、実行条件の4つの組み合わせで確かめる。
// 変更前に送っていたとは、実行を許可し、かつ送る項目が真であることで、期待値は送る項目だけで比べる。入力検証が、送る宣言が実行の許可を伴うことを保証するため。
func TestAll_PrivateForkPullRequestWorkflowNotes(t *testing.T) {
	conditions := func(run, write, secrets bool) setting.Value {
		return setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
			RunWorkflowsFromForkPullRequests: run, SendWriteTokensToWorkflows: write, SendSecretsAndVariables: secrets,
		})
	}
	cases := []struct {
		name     string
		observed setting.Value
		desired  setting.Value
		want     []PlannedChangeNoteKind
	}{
		{name: "sending both from not running adds both notes", observed: conditions(false, false, false), desired: conditions(true, true, true), want: []PlannedChangeNoteKind{NoteWriteTokensSentToForkWorkflows, NoteSecretsAndVariablesSentToForkWorkflows}},
		{name: "sending both while not running before adds both notes even if the items were true", observed: conditions(false, true, true), desired: conditions(true, true, true), want: []PlannedChangeNoteKind{NoteWriteTokensSentToForkWorkflows, NoteSecretsAndVariablesSentToForkWorkflows}},
		{name: "sending only what was not sent adds only that note", observed: conditions(true, true, false), desired: conditions(true, true, true), want: []PlannedChangeNoteKind{NoteSecretsAndVariablesSentToForkWorkflows}},
		{name: "stopping to send adds no note", observed: conditions(true, true, true), desired: conditions(true, false, false), want: nil},
	}
	notes := All().TransitionNotesOf(setting.PrivateForkPullRequestWorkflows)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []PlannedChangeNoteKind
			for _, n := range notes {
				if n.Applies(tc.observed, tc.desired) {
					got = append(got, n.Kind())
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("applying notes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestAll_UnknownValueNotations は、知らない値になる応答の表記を確かめる。
// 事実の属性を GitHub リポジトリ API 仕様の記述と照合する仕様のテストである。
func TestAll_UnknownValueNotations(t *testing.T) {
	want := []UnknownValueNotation{{Setting: setting.DependabotSecurityUpdates, Notation: "enabled: false with paused: true"}}
	if got := All().UnknownValueNotations; !reflect.DeepEqual(got, want) {
		t.Errorf("UnknownValueNotations = %+v, want %+v", got, want)
	}
}

// TestAll_RetrievalAndPrerequisiteRequireSameState は、取得条件の下位の設定が、同じ上位を前提の設定とする更新の前提を持つなら、
// 求める状態が同じであることを確かめる。食い違うと、観測できる状態と更新を受け付ける状態がずれ、不一致の変更予定が前提を確かめられなくなるため。
func TestAll_RetrievalAndPrerequisiteRequireSameState(t *testing.T) {
	d := All()
	for _, c := range d.UpperStateRetrievals {
		for _, p := range d.PrerequisitesOf(c.Lower()) {
			if p.Prerequisite() == c.Upper() && !reflect.DeepEqual(p.Required(), c.Required()) {
				t.Errorf("%s requires %+v of %s for the retrieval but %+v for the update", c.Lower(), c.Required(), c.Upper(), p.Required())
			}
		}
	}
}

// TestAll_RetrievalStaysInUpperArea は、取得条件の下位の設定が上位と同じ設定の領域にあることを確かめる。
// 計画時の観測は領域ごとに取得するため、上位の観測結果を読む規則が範囲の外を読まないようにする。
func TestAll_RetrievalStaysInUpperArea(t *testing.T) {
	for _, c := range All().UpperStateRetrievals {
		if c.Lower().Area() != c.Upper().Area() {
			t.Errorf("%s is in area %v, but its upper %s is in %v", c.Lower(), c.Lower().Area(), c.Upper(), c.Upper().Area())
		}
	}
}

// TestAll_EverySideEffectKindHasOneSource は、副作用の種類ごとに、それを作る事実 (捨てる形の取得条件、値を変える副作用、設定の依存関係、観測しない設定の副作用) が
// ちょうど一つあるか、Environment の削除の規則が使う種類であることを確かめる。種類を足して事実を足し忘れると、その副作用を示さないまま承認を求めるため。
func TestAll_EverySideEffectKindHasOneSource(t *testing.T) {
	d := All()
	sources := map[SideEffectKind]int{}
	for _, c := range d.UpperStateRetrievals {
		if kind, ok := c.DiscardedSideEffect(); ok {
			sources[kind]++
		}
	}
	for _, e := range d.ValueSideEffects {
		sources[e.Kind()]++
	}
	for _, dependency := range d.Dependencies {
		sources[dependency.DisabledKind]++
	}
	for _, e := range d.UnobservedSideEffects {
		sources[e.Kind]++
	}
	environmentDeletion := []SideEffectKind{SideEffectEnvironmentVariablesDeleted, SideEffectEnvironmentSecretsDeleted}
	for _, kind := range SideEffectKinds() {
		want := 1
		if slices.Contains(environmentDeletion, kind) {
			want = 0
		}
		if sources[kind] != want {
			t.Errorf("side effect kind %d has %d facts, want %d", kind, sources[kind], want)
		}
	}
}

// TestAll_ImpliedStateSatisfiesRetrieval は、期待値が含む状態の値が、含まれる設定を上位とする取得条件の求める状態を満たすことを確かめる。
// 含む状態で取得条件を解消する規則が、この関係を前提にするため。
func TestAll_ImpliedStateSatisfiesRetrieval(t *testing.T) {
	d := All()
	for _, s := range d.ImpliedStates {
		for _, c := range d.UpperStateRetrievalsUnder(s.Implied) {
			if !c.Required().SatisfiedBy(s.Value) {
				t.Errorf("implied state %v of %s does not satisfy the condition of %s", s.Value, s.Implied, c.Lower())
			}
		}
	}
}

// TestAll_RestoredSideEffectKeepsRetrievalState は、起こす設定を戻すと戻る副作用の保たれる状態が、起こす設定を上位とする保つ形の取得条件の求める状態と同じことを確かめる。
// 再開する設定を、同じ状態に入る変更から導くため。
func TestAll_RestoredSideEffectKeepsRetrievalState(t *testing.T) {
	d := All()
	for _, e := range d.ValueSideEffects {
		if !e.IsRestoredOnReturn() {
			continue
		}
		for _, c := range d.UpperStateRetrievalsUnder(e.Cause()) {
			if _, discarded := c.DiscardedSideEffect(); !discarded && !reflect.DeepEqual(c.Required(), e.Kept()) {
				t.Errorf("side effect on %s keeps %+v of %s, but the condition of %s requires %+v", e.Affected(), e.Kept(), e.Cause(), c.Lower(), c.Required())
			}
		}
	}
}

// TestAll_UpdateEndpointContracts は、更新エンドポイントの契約の網羅と、受け付ける設定と観測する設定の関係を確かめる。
//
//trace:checks INV-001 FR-012
func TestAll_UpdateEndpointContracts(t *testing.T) {
	d := All()

	// 契約を書き忘れると、その更新エンドポイントの送り方と比べる設定を引けず、二つ書くと最初の一つだけが引かれる。
	t.Run("every kind of update endpoint has exactly one contract that sends a part", func(t *testing.T) {
		kinds := declaredConstantCount(t, "update_endpoint.go", "UpdateEndpointKind")
		counts := map[UpdateEndpointKind]int{}
		for _, c := range d.UpdateEndpointContracts {
			counts[c.Endpoint]++
			if c.Sends == 0 {
				t.Errorf("contract of %d has no sent part", c.Endpoint)
			}
		}
		for i := range kinds {
			if kind := UpdateEndpointKind(i + 1); counts[kind] != 1 {
				t.Errorf("update endpoint %d has %d contracts, want one", kind, counts[kind])
			}
		}
		if len(d.UpdateEndpointContracts) != kinds {
			t.Errorf("%d contracts for %d kinds of update endpoint", len(d.UpdateEndpointContracts), kinds)
		}
	})

	// 受け付ける更新エンドポイントのない管理の単位は、変える更新操作を導けない。
	t.Run("every shape of management unit is accepted by some contract", func(t *testing.T) {
		for _, key := range setting.Keys() {
			if !slices.ContainsFunc(d.UpdateEndpointContracts, func(c UpdateEndpointContract) bool { return slices.Contains(c.Accepts, key) }) {
				t.Errorf("%s is accepted by no contract", key)
			}
		}
	})

	// 観測する設定に足し忘れると、同じ更新エンドポイントのほかの設定を変えるときに、その設定を変更対象外の設定として比べ漏らす。
	// リポジトリリソースそのものは、論理的な設定変更が変えるか、削除で失われると示したものにしかならないため、観測する設定に挙げない。
	t.Run("every accepted setting other than a repository resource itself is observed by the same contract", func(t *testing.T) {
		for _, c := range d.UpdateEndpointContracts {
			for _, key := range c.Accepts {
				if isRepositoryResource(key) {
					continue
				}
				if !slices.ContainsFunc(c.Observed, func(s ObservedSetting) bool { return s.Key == key }) {
					t.Errorf("contract of %d accepts %s but does not observe it", c.Endpoint, key)
				}
			}
		}
	})

	// リポジトリ設定は名前なしで更新エンドポイントを引くため、二つの契約が受け付けると引く先が一つに決まらない。
	t.Run("every repository setting is accepted by exactly one contract", func(t *testing.T) {
		for _, key := range setting.RepositorySettingUnits() {
			count := 0
			for _, c := range d.UpdateEndpointContracts {
				if slices.Contains(c.Accepts, key) {
					count++
				}
			}
			if count != 1 {
				t.Errorf("%s is accepted by %d contracts, want one", key, count)
			}
		}
	})
}

// TestAll_UpdateEndpointContractFacts は、更新エンドポイントの契約ごとの事実が、設定ごとの設計の更新方式の定めるものであることを確かめる。
// 観測する設定の並びは、変更対象外の設定の変化を示す並びである。事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
//
//trace:checks INV-001 FR-012
func TestAll_UpdateEndpointContractFacts(t *testing.T) {
	repositorySettings := []setting.Key{
		setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch,
		setting.SquashMergeCommit, setting.MergeCommit,
		setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired,
		setting.Description, setting.Homepage, setting.IsTemplate, setting.HasPullRequests, setting.PullRequestCreation, setting.DefaultBranch,
		setting.SecretScanningEnabled, setting.RepositoryPushProtection,
	}
	actionsPermissions := []setting.Key{setting.ActionsEnabled, setting.AllowedActions, setting.SHAPinningRequired}
	defaultSetup := []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel}
	only := func(endpoint UpdateEndpointKind, key setting.Key) UpdateEndpointContract {
		return UpdateEndpointContract{Endpoint: endpoint, Accepts: []setting.Key{key}, Observed: wholeValues(key), Sends: SentWholeValue}
	}
	resource := func(endpoint UpdateEndpointKind, key setting.Key) UpdateEndpointContract {
		return UpdateEndpointContract{Endpoint: endpoint, Accepts: []setting.Key{key}, Sends: SentWholeValue}
	}
	// 削除の要求は本文を持たず、リポジトリリソースそのものに存在しないことを送る。
	deletion := func(endpoint UpdateEndpointKind, key setting.Key) UpdateEndpointContract {
		c := resource(endpoint, key)
		c.Deletes = true
		return c
	}
	pattern := func(endpoint UpdateEndpointKind, sends SentPart) UpdateEndpointContract {
		return UpdateEndpointContract{
			Endpoint: endpoint, Accepts: []setting.Key{setting.EnvironmentDeploymentBranchPolicy},
			Observed: wholeValues(setting.EnvironmentDeploymentBranchPolicy), Sends: sends, RejectsMissingDestination: true,
		}
	}
	rejectingMissing := func(c UpdateEndpointContract) UpdateEndpointContract {
		c.RejectsMissingDestination = true
		return c
	}
	cases := []struct {
		name string
		want UpdateEndpointContract
	}{
		// 一覧に足し忘れると、その設定を変えない更新の前後でその設定が変わっても検出できない。
		{
			name: "repository endpoint accepts and observes the general settings, the merge messages and the secret scanning settings",
			want: UpdateEndpointContract{Endpoint: EndpointRepository, Accepts: repositorySettings, Observed: wholeValues(repositorySettings...), Sends: SentWholeValue},
		},
		// Topics の更新はほかの設定を変えないと確かめたため、更新の前後で比べる変更対象外の設定を持たない。
		{name: "topics endpoint observes only the topics", want: only(EndpointTopics, setting.Topics)},
		// どの更新要求も enabled を送らなければならないため、Actions の有効状態は必須の項目である。
		{
			name: "actions permissions endpoint requires the actions enabled",
			want: UpdateEndpointContract{
				Endpoint: EndpointActionsPermissions, Accepts: actionsPermissions, Observed: wholeValues(actionsPermissions...),
				Required: []setting.Key{setting.ActionsEnabled}, Sends: SentWholeValue,
			},
		},
		{name: "selected actions endpoint observes only the selected actions", want: only(EndpointSelectedActions, setting.SelectedActions)},
		{
			name: "workflow permissions endpoint observes the two workflow permissions",
			want: UpdateEndpointContract{
				Endpoint: EndpointWorkflowPermissions, Accepts: []setting.Key{setting.DefaultWorkflowPermissions, setting.CanApprovePullRequestReviews},
				Observed: wholeValues(setting.DefaultWorkflowPermissions, setting.CanApprovePullRequestReviews), Sends: SentWholeValue,
			},
		},
		{name: "actions access endpoint observes only the access level", want: only(EndpointActionsAccess, setting.ActionsAccessLevel)},
		{name: "fork pull request approval endpoint observes only the approval policy", want: only(EndpointForkPullRequestApproval, setting.ForkPullRequestApproval)},
		// 承認ポリシーは別の更新エンドポイントのため、実行条件を変える更新の前後で比べない。
		{name: "private fork pull request workflows endpoint observes only the execution conditions", want: only(EndpointPrivateForkPullRequestWorkflows, setting.PrivateForkPullRequestWorkflows)},
		// 上限は設定ではないため、保持日数を変える更新の前後で比べる設定に含めない。
		{name: "retention endpoint observes only the retention days", want: only(EndpointRetention, setting.RetentionDays)},
		{name: "oidc subject endpoint observes only the oidc subject", want: only(EndpointOIDCSubject, setting.OIDCSubject)},
		// 更新エンドポイントごとに本文なしの要求を送るため、ほかの設定を観測に含めると、更新後に比べる設定が増えて保全の確認が崩れる。
		{name: "dependabot alerts endpoint observes only its own setting", want: only(EndpointDependabotAlerts, setting.DependabotAlerts)},
		{name: "dependabot security updates endpoint observes only its own setting", want: only(EndpointDependabotSecurityUpdates, setting.DependabotSecurityUpdates)},
		{name: "private vulnerability reporting endpoint observes only its own setting", want: only(EndpointPrivateVulnerabilityReporting, setting.PrivateVulnerabilityReportingEnabled)},
		// 下位の3設定は、構成の検証の実行が終わるまで取得に値を反映しない。状態は直後に反映される。
		{
			name: "default setup endpoint observes the four settings and processes the three lower settings after acceptance",
			want: UpdateEndpointContract{
				Endpoint: EndpointCodeScanningDefaultSetup, Accepts: defaultSetup, Observed: wholeValues(defaultSetup...),
				ProcessedAfterAcceptance: []setting.Key{setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel},
				Sends:                    SentWholeValue,
			},
		},
		// 個別パターンは別の更新エンドポイントの設定のため、デプロイ元制限は方式だけを比べる。
		{
			name: "environment endpoint observes the mode and the protection items of the environment in this order",
			want: UpdateEndpointContract{
				Endpoint: EndpointEnvironment,
				Accepts: []setting.Key{
					setting.EnvironmentResource, setting.EnvironmentDeploymentBranchPolicy, setting.EnvironmentReviewerSet,
					setting.EnvironmentPreventSelfReview, setting.EnvironmentWaitTimer, setting.EnvironmentAdminBypass,
				},
				Observed: []ObservedSetting{
					{Key: setting.EnvironmentDeploymentBranchPolicy, Part: ObservedDeploymentBranchPolicyMode},
					{Key: setting.EnvironmentWaitTimer, Part: ObservedWholeValue},
					{Key: setting.EnvironmentReviewerSet, Part: ObservedWholeValue},
					{Key: setting.EnvironmentPreventSelfReview, Part: ObservedWholeValue},
					{Key: setting.EnvironmentAdminBypass, Part: ObservedWholeValue},
				},
				Sends: SentWholeValue,
			},
		},
		{name: "environment deletion endpoint deletes, observes nothing and rejects a missing destination", want: rejectingMissing(deletion(EndpointEnvironmentDeletion, setting.EnvironmentResource))},
		// 個別パターンを一つずつ加えるか取り除くため、送る部分は要素である。
		{name: "deployment pattern addition endpoint sends an element to add and rejects a missing destination", want: pattern(EndpointDeploymentPatternAddition, SentElementToAdd)},
		{name: "deployment pattern removal endpoint sends an element to remove and rejects a missing destination", want: pattern(EndpointDeploymentPatternRemoval, SentElementToRemove)},
		// 作成の宛先はリポジトリのコレクションのため、リポジトリリソースが消されたことでは拒否されない。Environment Variable の作成だけは、属する Environment を宛先に持つ。
		{name: "repository variable creation endpoint observes nothing", want: resource(EndpointRepositoryVariableCreation, setting.RepositoryVariable)},
		{name: "repository variable value update endpoint observes nothing and rejects a missing destination", want: rejectingMissing(resource(EndpointRepositoryVariableValueUpdate, setting.RepositoryVariable))},
		{name: "repository variable deletion endpoint deletes, observes nothing and rejects a missing destination", want: rejectingMissing(deletion(EndpointRepositoryVariableDeletion, setting.RepositoryVariable))},
		{name: "environment variable creation endpoint observes nothing and rejects a missing destination", want: rejectingMissing(resource(EndpointEnvironmentVariableCreation, setting.EnvironmentVariable))},
		{name: "environment variable value update endpoint observes nothing and rejects a missing destination", want: rejectingMissing(resource(EndpointEnvironmentVariableValueUpdate, setting.EnvironmentVariable))},
		{name: "environment variable deletion endpoint deletes, observes nothing and rejects a missing destination", want: rejectingMissing(deletion(EndpointEnvironmentVariableDeletion, setting.EnvironmentVariable))},
		{name: "ruleset creation endpoint observes nothing", want: resource(EndpointRulesetCreation, setting.RulesetResource)},
		{name: "ruleset value update endpoint observes nothing and rejects a missing destination", want: rejectingMissing(resource(EndpointRulesetValueUpdate, setting.RulesetResource))},
		{name: "ruleset deletion endpoint deletes, observes nothing and rejects a missing destination", want: rejectingMissing(deletion(EndpointRulesetDeletion, setting.RulesetResource))},
	}
	d := All()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := slices.IndexFunc(d.UpdateEndpointContracts, func(c UpdateEndpointContract) bool { return c.Endpoint == tc.want.Endpoint })
			if i < 0 {
				t.Fatalf("no contract of %d", tc.want.Endpoint)
			}
			if got := d.UpdateEndpointContracts[i]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("contract = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestAll_RequiredSettingHasAnticipatedValue は、必須の項目を持つ契約が受け付けるどの設定も、必須の項目に送る値を持つことを確かめる。
// 必須の項目は、自身か、期待値が含む状態か、拒否でない応答の更新の前提が予定した値で送る。どれもなければ、送る値を導けない。
func TestAll_RequiredSettingHasAnticipatedValue(t *testing.T) {
	d := All()
	for _, c := range d.UpdateEndpointContracts {
		for _, required := range c.Required {
			for _, key := range c.Accepts {
				implied := slices.ContainsFunc(d.ImpliedStatesOf(key), func(s ImpliedState) bool { return s.Implied == required })
				anticipated := slices.ContainsFunc(d.PrerequisitesOf(key), func(p UpdatePrerequisite) bool {
					_, ok := p.AnticipatedPrerequisite()
					return p.Prerequisite() == required && ok
				})
				if key != required && !implied && !anticipated {
					t.Errorf("%s has no value to send for the required %s", key, required)
				}
			}
		}
	}
}

// TestAll_ImpliedStateIsAcceptedBySameEndpoint は、期待値が含む状態の設定が、含む側の設定と同じ更新エンドポイントに受け付けられることを確かめる。
// 含む状態の値は、含む側と同じ更新要求で送るため。
func TestAll_ImpliedStateIsAcceptedBySameEndpoint(t *testing.T) {
	d := All()
	for _, s := range d.ImpliedStates {
		if !d.UpdateEndpointOf(s.Implied).Same(d.UpdateEndpointOf(s.Setting)) {
			t.Errorf("implied %s is not accepted by the update endpoint of %s", s.Implied, s.Setting)
		}
	}
}

// TestAll_GroupedInOneRequestSharesEndpoint は、一つの要求で送るまとめ方のメンバーが、同じ更新エンドポイントに受け付けられることを確かめる。
func TestAll_GroupedInOneRequestSharesEndpoint(t *testing.T) {
	d := All()
	for _, g := range d.ChangeGroupings {
		if g.Requests != GroupedInOneRequest {
			continue
		}
		for _, member := range g.Members {
			if !d.UpdateEndpointOf(member).Same(d.UpdateEndpointOf(g.Members[0])) {
				t.Errorf("%s is not accepted by the update endpoint of %s", member, g.Members[0])
			}
		}
	}
}

func TestDefinitions_MismatchCausesOf(t *testing.T) {
	d := Definitions{MismatchCauses: []MismatchCause{
		MismatchedBecause(setting.HasWiki, CauseWikiUnavailable, setting.BoolValue(true)),
		MismatchedBecause(setting.HasWiki, CauseAutoMergeUnavailable, setting.BoolValue(false)),
		MismatchedBecause(setting.AllowAutoMerge, CauseAutoMergeUnavailable, setting.BoolValue(true)),
	}}
	if got := d.MismatchCausesOf(setting.HasWiki); len(got) != 2 || got[0].Kind() != CauseWikiUnavailable || got[1].Kind() != CauseAutoMergeUnavailable {
		t.Errorf("MismatchCausesOf(%s) = %+v, want the two causes in order", setting.HasWiki, got)
	}
	if got := d.MismatchCausesOf(setting.HasIssues); got != nil {
		t.Errorf("MismatchCausesOf(%s) = %+v, want nil", setting.HasIssues, got)
	}
}

func TestDefinitions_RejectionCausesAt(t *testing.T) {
	d := Definitions{RejectionCauses: []RejectionCause{
		RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseNoEligibleReviewer),
		RejectedBecause(EndpointOIDCSubject, http.StatusBadRequest, CauseOIDCClaimKeyNotAccepted),
		RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseAdminBypassHandlingChanged),
	}}
	got := d.RejectionCausesAt(EnvironmentEndpoint(mustEnvironmentName(t, "staging")))
	if len(got) != 2 || got[0].Kind() != CauseNoEligibleReviewer || got[1].Kind() != CauseAdminBypassHandlingChanged {
		t.Errorf("RejectionCausesAt(environment) = %+v, want the two causes of the environment endpoint in order", got)
	}
	if got := d.RejectionCausesAt(UpdateEndpoint{kind: EndpointRetention}); got != nil {
		t.Errorf("RejectionCausesAt(retention) = %+v, want nil", got)
	}
}

// TestAll_MismatchCauses は、不一致の候補の事実が、General の設計、Actions の設計、Environments の設計の更新方式が挙げる候補と一致することを確かめる。
// Default setup の構成の検証が終わっていない候補は、更新エンドポイントの契約の受け付けたあとも処理を続ける設定から導くため、事実に含めない。
func TestAll_MismatchCauses(t *testing.T) {
	type fact struct {
		setting setting.Key
		kind    PossibleCauseKind
	}
	var got []fact
	for _, c := range All().MismatchCauses {
		got = append(got, fact{setting: c.Setting(), kind: c.Kind()})
	}
	want := []fact{
		{setting: setting.AllowAutoMerge, kind: CauseAutoMergeUnavailable},
		{setting: setting.HasWiki, kind: CauseWikiUnavailable},
		{setting: setting.OIDCSubject, kind: CauseImmutableSubjectEnforced},
		{setting: setting.EnvironmentResource, kind: CauseEnvironmentCreatedByWorkflow},
		{setting: setting.EnvironmentReviewerSet, kind: CauseIneligibleReviewersDropped},
	}
	if !slices.Equal(got, want) {
		t.Errorf("All().MismatchCauses = %+v, want %+v", got, want)
	}
	on, off := true, false
	subject := func(immutable *bool) setting.Value {
		return setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: immutable})
	}
	d := All()
	for _, tc := range []struct {
		key      setting.Key
		observed setting.Value
		desired  setting.Value
		want     bool
	}{
		{key: setting.AllowAutoMerge, observed: setting.BoolValue(false), desired: setting.BoolValue(true), want: true},
		{key: setting.HasWiki, observed: setting.BoolValue(false), desired: setting.BoolValue(true), want: true},
		{key: setting.OIDCSubject, observed: subject(&on), desired: subject(&off), want: true},
		{key: setting.EnvironmentResource, observed: setting.Present(), desired: setting.Absent(), want: true},
		{key: setting.EnvironmentReviewerSet, observed: userReviewers(1), desired: userReviewers(1, 2), want: true},
		{key: setting.AllowAutoMerge, observed: setting.BoolValue(true), desired: setting.BoolValue(false), want: false},
		{key: setting.HasWiki, observed: setting.BoolValue(true), desired: setting.BoolValue(false), want: false},
		{key: setting.OIDCSubject, observed: subject(&off), desired: subject(&on), want: false},
		{key: setting.EnvironmentResource, observed: setting.Absent(), desired: setting.Present(), want: false},
		{key: setting.EnvironmentReviewerSet, observed: userReviewers(1, 2, 3), desired: userReviewers(1, 2), want: false},
	} {
		if causes := d.MismatchCausesOf(tc.key); len(causes) != 1 || causes[0].Applies(tc.observed, tc.desired) != tc.want {
			t.Errorf("MismatchCausesOf(%s) = %+v, want one cause whose Applies(%v, %v) is %v", tc.key, causes, tc.observed, tc.desired, tc.want)
		}
	}
}

// TestAll_RejectionCauses は、拒否の候補の事実が、Environments、Actions、Security、Rulesets の設計の更新方式が挙げる候補と一致することを確かめる。
// 前提の設定が求める状態でないことと、宛先が消されたことの候補は、更新の前提と更新エンドポイントの契約から導くため、事実に含めない。
func TestAll_RejectionCauses(t *testing.T) {
	conflict, unprocessable := http.StatusConflict, http.StatusUnprocessableEntity
	want := []RejectionCause{
		RejectedBecause(EndpointRepositoryVariableCreation, conflict, CauseVariableNameTaken),
		RejectedBecause(EndpointRepositoryVariableCreation, unprocessable, CauseVariableLimitReached),
		RejectedBecause(EndpointRepositoryVariableValueUpdate, unprocessable, CauseVariableValueTooLarge),
		RejectedBecause(EndpointOIDCSubject, http.StatusBadRequest, CauseOIDCClaimKeyNotAccepted),
		RejectedBecause(EndpointEnvironment, unprocessable, CauseNoEligibleReviewer).OnlyWhenSendingState(setting.EnvironmentReviewerSet, RequiresReviewers()),
		RejectedBecause(EndpointEnvironment, unprocessable, CauseProtectionRuleUnavailableOnPlan).OnlyWhenSending(setting.EnvironmentReviewerSet),
		RejectedBecause(EndpointEnvironment, unprocessable, CauseProtectionRuleUnavailableOnPlan).OnlyWhenSending(setting.EnvironmentWaitTimer),
		RejectedBecause(EndpointEnvironment, unprocessable, CauseAdminBypassHandlingChanged).OnlyWhenSending(setting.EnvironmentAdminBypass),
		RejectedBecause(EndpointEnvironmentVariableCreation, conflict, CauseVariableNameTaken),
		RejectedBecause(EndpointEnvironmentVariableCreation, unprocessable, CauseVariableLimitReached),
		RejectedBecause(EndpointEnvironmentVariableValueUpdate, unprocessable, CauseVariableValueTooLarge),
		RejectedBecause(EndpointCodeScanningDefaultSetup, unprocessable, CauseDefaultSetupLanguageNotAccepted).OnlyWhenSending(setting.DefaultSetupLanguages),
		RejectedBecause(EndpointCodeScanningDefaultSetup, unprocessable, CauseDefaultSetupNeedsActions),
		RejectedBecause(EndpointCodeScanningDefaultSetup, conflict, CauseDefaultSetupRunInProgress),
		RejectedBecause(EndpointRulesetCreation, unprocessable, CauseRulesetNameTaken),
		RejectedBecause(EndpointRulesetCreation, unprocessable, CauseRulesetValueNotAccepted),
		RejectedBecause(EndpointRulesetValueUpdate, unprocessable, CauseRulesetValueNotAccepted),
	}
	if got := All().RejectionCauses; !reflect.DeepEqual(got, want) {
		t.Errorf("All().RejectionCauses = %+v, want %+v", got, want)
	}
}

// TestAll_RejectionCauseSendsAcceptedSetting は、拒否の候補の事実が条件にする送る設定を、その更新エンドポイントが受け付けることを確かめる。
// 受け付けない設定を条件にすると、その候補はどの拒否にも添えられない。
func TestAll_RejectionCauseSendsAcceptedSetting(t *testing.T) {
	d := All()
	for _, c := range d.RejectionCauses {
		if c.sending == nil {
			continue
		}
		if accepts := d.ContractOf(UpdateEndpoint{kind: c.endpoint}).Accepts; !slices.Contains(accepts, *c.sending) {
			t.Errorf("cause %d of update endpoint %d sends %s, which the endpoint does not accept", c.kind, c.endpoint, *c.sending)
		}
	}
}

// isRepositoryResource は、key がリポジトリリソースそのものの形かを返す。
func isRepositoryResource(key setting.Key) bool {
	return !slices.Contains(setting.RepositorySettingUnits(), key) && !slices.Contains(setting.EnvironmentSettingUnits(), key)
}

// wholeValues は、keys をこの並びで値の全体を観測する設定にして返す。
func wholeValues(keys ...setting.Key) []ObservedSetting {
	settings := make([]ObservedSetting, len(keys))
	for i, key := range keys {
		settings[i] = ObservedSetting{Key: key, Part: ObservedWholeValue}
	}
	return settings
}
