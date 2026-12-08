package changeplan

import (
	"cmp"
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// ReconciliationResult は、期待値と観測結果の照合結果。
type ReconciliationResult int

// ゼロ値を一致と取り違えないよう 1 から始める。一致は計画時の観測で確かめた事実で、照合していない計画を変更不要として消さないため。
const (
	Match ReconciliationResult = iota + 1
	Mismatch
	NotComparable
)

// ReconcileSetting は、一つの管理設定の期待値 desired と設定の観測結果 observed を照合する。観測値が期待値を充足すれば一致とし、観測不能なら値を比べずに比較不能とする。
// 計画時の照合と、更新後の観測での期待状態の確認が、同じ判定を使うため公開する。
func ReconcileSetting(desired setting.Value, observed observation.SettingObservation[setting.Value]) ReconciliationResult {
	v, ok := observed.Value()
	if !ok {
		return NotComparable
	}
	if desired.SatisfiedBy(v) {
		return Match
	}
	return Mismatch
}

// reconcile は、管理範囲の管理設定 (期待値が明示された管理の単位) だけを観測結果と照合する。
// 期待値が省略された設定は管理範囲外のため、照合結果を作らず、観測値も読まない。
// 並びは設定の領域の並び (YAML 設定仕様の章の並び) で、同じ領域の中では管理設定の列挙の並び (configuration.DesiredState.ManagedSettings) である。
// Environment Variable は、設定の領域の並びではなく、属する Environment の計画の直後に宣言の並びで置く (planOrderArea)。
// 宣言に名前のない Repository Variable、Environment、Environment Variable、Ruleset は、観測結果にあっても計画に現れない。
func reconcile(desired configuration.DesiredState, observed observation.Result) []reconciledSetting {
	var settings []reconciledSetting
	for _, managed := range desired.ManagedSettings() {
		switch managed.Unit.Key() {
		case setting.RulesetResource:
			settings = append(settings, reconcileRuleset(managed, observed.Rulesets().Lookup(managed.Unit.Ruleset())))
		case setting.EnvironmentResource:
			settings = append(settings, reconcileEnvironment(managed, observed.Environments().Lookup(managed.Unit.Environment())))
		default:
			settings = append(settings, newReconciledSetting(managed.Unit, observed.Setting(managed.Unit), managed.Desired))
		}
	}
	slices.SortStableFunc(settings, func(a, b reconciledSetting) int {
		return cmp.Compare(planOrderArea(a.Unit.Key()), planOrderArea(b.Unit.Key()))
	})
	return settings
}

// reconcileRuleset は、Ruleset そのものの管理設定 managed を、その名前で一度だけ引いた観測結果 lookup と照合する。
// 観測結果、ID の基準、解釈しなかったものを同じ引き当てから読み、互いに食い違わないようにする。
// 解釈しない部分を含む Ruleset も、存在すれば ID の基準を持つ。解釈しなかったものは、値が解釈しない部分を含むときだけ持つ。
func reconcileRuleset(managed configuration.ManagedSetting, lookup observation.RulesetObservation) reconciledSetting {
	reconciled := newReconciledSetting(managed.Unit, lookup.SettingObservation(), managed.Desired)
	if ruleset, ok := lookup.Existing(); ok {
		reconciled.RulesetIdentityBasis = ObservedRulesetIdentityBasis(ruleset.ID)
	}
	reconciled.UninterpretedParts = lookup.UninterpretedParts()
	return reconciled
}

// reconcileEnvironment は、Environment そのものの管理設定 managed を、その名前で一度だけ引いた観測結果 lookup と照合する。
// 観測結果、ID の基準、削除で失われるものか解釈しなかったものを同じ引き当てから読み、互いに食い違わないようにする。
// 存在すれば ID の基準を持つ。削除で失われるものか解釈しなかったものは、存在しないことを宣言したときだけ、どちらか一方を持つ。
// 存在の宣言の照合と更新は知らない種類の保護ルールに触れないため、存在の宣言では解釈しなかったものを持たない。
func reconcileEnvironment(managed configuration.ManagedSetting, lookup observation.EnvironmentObservation) reconciledSetting {
	reconciled := newReconciledSetting(managed.Unit, lookup.SettingObservation(), managed.Desired)
	environment, ok := lookup.Existing()
	if !ok {
		return reconciled
	}
	reconciled.EnvironmentIdentityBasis = ObservedEnvironmentIdentityBasis(environment.ID)
	if declaresEnvironmentAbsent(managed.Unit, managed.Desired) {
		reconciled.EnvironmentDeletionLoss, reconciled.DeletedValueUnavailableReason, reconciled.UninterpretedParts = environmentDeletionLossOf(environment)
	}
	return reconciled
}

// planOrderArea は、変更計画の並びで key の管理の単位を置く設定の領域を返す。
// Environment Variable は Environments の領域に置き、管理設定の列挙が並べる Environment ごとの並びを保つ。
// 並びの理由は Environments の設計の論理的な設定変更と更新操作に従う。
func planOrderArea(key setting.Key) setting.Area {
	if key == setting.EnvironmentVariable {
		return setting.AreaEnvironments
	}
	return key.Area()
}

// planScope は、計画時の観測の範囲を返す。管理範囲内の管理設定の単位から作る範囲に、計画の判断に要るものを加える。
// reconcile と同じ管理設定の列挙から作るため、照合で引く設定とリポジトリリソースは必ずこの範囲に含まれる。
// 照合はこの範囲で観測した観測結果を前提にし、範囲の外を引くと止まる。
// 存在を宣言した管理設定の期待値が参照するもの (references) の存在を適用可能性で判断するため、参照先がブランチなら名指して存在を読み、
// Environment なら名前を一つ以上持つときに Environments の領域を加える。Environment は environments を宣言していないリポジトリでも読む (Rulesets の設計の観測)。
// 値を変える副作用の起こす設定か、起こす設定を含む状態に持つ設定を宣言したときは、受ける設定の領域を加える。
// 起こす設定を保たれる状態の外にする変更予定の副作用と、保たれる状態に戻す変更予定の再開する設定を判断するためで、受ける設定を宣言していなくても読む
// (Actions を宣言したときの CodeQL Default setup。Actions の設計の観測)。
// 存在しないことを宣言した Environment は削除で失われるものまで読む。
func planScope(desired configuration.DesiredState, definitions settingdef.Definitions) observation.Scope {
	var units []setting.Unit
	for _, managed := range desired.ManagedSettings() {
		units = append(units, managed.Unit)
	}
	scope := observation.ScopeOf(units)
	for _, managed := range desired.ManagedSettings() {
		if managed.Desired.Equal(setting.Absent()) {
			continue
		}
		for _, r := range definitions.ReferencesOf(managed.Unit.Key()) {
			scope = withReference(scope, r, r.Names(managed.Desired))
		}
	}
	for _, managed := range desired.ManagedSettings() {
		scope = scope.WithAreas(affectedAreasOf(managed.Unit.Key(), definitions)...)
	}
	return scope.WithEnvironmentDeletionLosses(environmentsDeclaredAbsent(desired)...)
}

// affectedAreasOf は、key の設定か、key の期待値が含む状態の設定が起こす、値を変える副作用の受ける設定の領域を返す。
func affectedAreasOf(key setting.Key, definitions settingdef.Definitions) []setting.Area {
	causes := []setting.Key{key}
	for _, implied := range definitions.ImpliedStatesOf(key) {
		causes = append(causes, implied.Implied)
	}
	var areas []setting.Area
	for _, cause := range causes {
		for _, e := range definitions.ValueSideEffectsCausedBy(cause) {
			areas = append(areas, e.Affected().Area())
		}
	}
	return areas
}

// withReference は、観測の範囲 scope に、参照 r が名指すもの names の存在を読むものを加えて返す。
func withReference(scope observation.Scope, r settingdef.Reference, names []string) observation.Scope {
	switch r.Target() {
	case settingdef.ReferenceBranch:
		for _, name := range names {
			scope = scope.WithBranch(name)
		}
		return scope
	case settingdef.ReferenceEnvironment:
		if len(names) > 0 {
			scope = scope.WithAreas(setting.AreaEnvironments)
		}
		return scope
	}
	return invariant.UnhandledCase[observation.Scope](r.Target())
}

// environmentsDeclaredAbsent は、管理範囲内の管理設定のうち、存在しないことを期待値にした Environment の名前を、管理設定の列挙の並びで返す。
// reconcile と同じ管理設定の列挙から決めるため、削除で失われるもの (reconcileEnvironment) を作る Environment は必ず変数と Secret まで読む範囲に含まれる。
func environmentsDeclaredAbsent(desired configuration.DesiredState) []setting.EnvironmentName {
	var names []setting.EnvironmentName
	for _, managed := range desired.ManagedSettings() {
		if declaresEnvironmentAbsent(managed.Unit, managed.Desired) {
			names = append(names, managed.Unit.Environment())
		}
	}
	return names
}
