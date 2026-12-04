package changeplan

import (
	"cmp"
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// ReconciliationResult は、期待値と観測結果の照合結果。
type ReconciliationResult int

// ゼロ値を一致と取り違えないよう 1 から始める。一致は計画時の観測で確かめた事実で、照合していない計画を変更不要として消さないため。
const (
	Match ReconciliationResult = iota + 1
	Mismatch
	NotComparable
)

// ReconcileSetting は、一つの管理設定の期待値 desired と設定の観測結果 observed を照合する。観測不能なら Equal に渡さずに比較不能とする。
// 計画時の照合と、更新後の観測での期待状態の確認が、同じ判定を使うため公開する。
func ReconcileSetting(desired setting.Value, observed github.SettingObservation[setting.Value]) ReconciliationResult {
	v, ok := observed.Value()
	if !ok {
		return NotComparable
	}
	if v.Equal(desired) {
		return Match
	}
	return Mismatch
}

// reconcile は、管理範囲の管理設定 (期待値が明示された管理の単位) だけを観測結果と照合する。
// 期待値が省略された設定は管理範囲外のため、照合結果を作らず、観測値も読まない。
// 並びは設定の領域の並び (YAML 設定仕様の章の並び) で、同じ領域の中では管理設定の列挙の並び (configuration.DesiredState.ManagedSettings) である。
// Environment Variable は、設定の領域の並びではなく、属する Environment の計画の直後に宣言の並びで置く (planOrderArea)。
// 宣言に名前のない Repository Variable、Environment、Environment Variable、Ruleset は、観測結果にあっても計画に現れない。
func reconcile(desired configuration.DesiredState, observed github.ObservationResult) []SettingPlan {
	var settings []SettingPlan
	for _, managed := range desired.ManagedSettings() {
		plan := newSettingPlan(managed.Unit, observed.Setting(managed.Unit), managed.Desired)
		plan.EnvironmentIdentityBasis = environmentIdentityBasisOf(managed.Unit, observed)
		plan.RulesetIdentityBasis = rulesetIdentityBasisOf(managed.Unit, observed)
		plan.UninterpretedParts = uninterpretedPartsOf(managed.Unit, managed.Desired, observed)
		plan.EnvironmentDeletionLoss = environmentDeletionLossOf(managed.Unit, managed.Desired, observed)
		settings = append(settings, plan)
	}
	slices.SortStableFunc(settings, func(a, b SettingPlan) int { return cmp.Compare(planOrderArea(a.Unit.Key), planOrderArea(b.Unit.Key)) })
	return settings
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
// reconcile と同じ管理設定の列挙から作るため、照合で引く設定とリポジトリリソースは必ず観測される。
// 存在を宣言した Ruleset のどれかが required_deployments に Environment の名前を持つときは、Environments の領域を加える。
// その名前の Environment が存在するかを適用可能性で判断するためで、environments を宣言していないリポジトリでも読む (Rulesets の設計の観測)。
// Actions の有効状態か Actions 許可ポリシーを宣言したときは、CodeQL Default setup の領域を加える。
// Actions を無効にする変更予定の副作用と、有効にする変更予定の再開する設定を判断するためで、code_scanning_default_setup を宣言していなくても読む (Actions の設計の観測)。
// 存在しないことを宣言した Environment は削除で失われるものまで読み、宣言したデフォルトブランチは存在を読む。
func planScope(desired configuration.DesiredState) github.ObservationScope {
	var units []setting.Unit
	for _, managed := range desired.ManagedSettings() {
		units = append(units, managed.Unit)
	}
	scope := github.ScopeOf(units)
	if slices.ContainsFunc(desired.Rulesets, requiresDeploymentEnvironments) {
		scope = scope.WithAreas(setting.AreaEnvironments)
	}
	if desired.ActionsPermissions.Enabled != nil || desired.ActionsPermissions.AllowedActions != nil {
		scope = scope.WithAreas(setting.AreaCodeScanningDefaultSetup)
	}
	return scope.WithEnvironmentDeletionLosses(environmentsDeclaredAbsent(desired)...).WithBranch(declaredDefaultBranch(desired))
}

// requiresDeploymentEnvironments は、Ruleset の宣言 r が、存在することを宣言し、required_deployments に Environment の名前を持つかを返す。
func requiresDeploymentEnvironments(r configuration.RulesetDeclaration) bool {
	return !r.Desired.Equal(setting.Absent()) && len(r.Desired.Ruleset().RequiredDeploymentEnvironments()) > 0
}

// declaredDefaultBranch は、宣言したデフォルトブランチの名前を返す。宣言していなければ、どのブランチも名指さない空文字列を返す。
func declaredDefaultBranch(desired configuration.DesiredState) string {
	if name := desired.General.DefaultBranch; name != nil {
		return *name
	}
	return ""
}

// environmentsDeclaredAbsent は、管理範囲内の管理設定のうち、存在しないことを期待値にした Environment の名前を、管理設定の列挙の並びで返す。
// reconcile と同じ管理設定の列挙から決めるため、削除で失われるもの (environmentDeletionLossOf) を作る Environment は必ず変数と Secret まで読まれる。
func environmentsDeclaredAbsent(desired configuration.DesiredState) []setting.EnvironmentName {
	var names []setting.EnvironmentName
	for _, managed := range desired.ManagedSettings() {
		if declaresEnvironmentAbsent(managed.Unit, managed.Desired) {
			names = append(names, managed.Unit.Environment)
		}
	}
	return names
}

// newSettingPlan は、観測値があるときは、期待値が宣言した項目に限った値で Observed を組み立て直す。
// 省略した項目を、表示の現在値にも、Observed から作る変更前提の基準にも持ち込まないため。
func newSettingPlan(unit setting.Unit, observed github.SettingObservation[setting.Value], desired setting.Value) SettingPlan {
	result := ReconcileSetting(desired, observed)
	if v, ok := observed.Value(); ok {
		observed = github.Observed(v.WithItemsDeclaredIn(desired))
	}
	return SettingPlan{Unit: unit, Observed: observed, Desired: desired, Result: result}
}

// environmentIdentityBasisOf は、Environment そのものの管理の単位 unit について、計画時に存在を観測した Environment の ID を同一性の基準にして返す。
// ほかの管理の単位と、存在すると観測しなかった Environment では、基準がないゼロ値を返す。
func environmentIdentityBasisOf(unit setting.Unit, observed github.ObservationResult) EnvironmentIdentityBasis {
	if unit.Key != setting.EnvironmentResource {
		return EnvironmentIdentityBasis{}
	}
	environment, ok := observed.Environments.Lookup(unit.Environment).Existing()
	if !ok {
		return EnvironmentIdentityBasis{}
	}
	return ObservedEnvironmentIdentityBasis(environment.ID)
}

// rulesetIdentityBasisOf は、Ruleset そのものの管理の単位 unit について、計画時に存在を観測した Ruleset の ID を同一性の基準にして返す。
// 解釈しない部分を含む Ruleset も、存在すれば基準を持つ。
// ほかの管理の単位と、存在すると観測しなかった Ruleset では、基準がないゼロ値を返す。
func rulesetIdentityBasisOf(unit setting.Unit, observed github.ObservationResult) RulesetIdentityBasis {
	if unit.Key != setting.RulesetResource {
		return RulesetIdentityBasis{}
	}
	ruleset, ok := observed.Rulesets.Lookup(unit.Ruleset).Existing()
	if !ok {
		return RulesetIdentityBasis{}
	}
	return ObservedRulesetIdentityBasis(ruleset.ID)
}

// uninterpretedPartsOf は、管理の単位 unit の計画が持つ解釈しなかったものを、観測の並びで返す。
// Ruleset そのものの管理の単位では、値が解釈しない部分を含むときだけ、その解釈しなかったものを返す。
// 比較できない理由と同じ観測結果から読むため、理由が解釈しない部分を含むことである計画だけが解釈しなかったものを持つ。
// 存在しないことを期待値 desired にした Environment そのものの管理の単位では、存在を観測した Environment の知らない種類の保護ルールを返す。
// 削除はその保護ルールも消し、削除で失われる値を示せない理由をこれで決めるためである (unshowableDeletedValue)。
// 存在の宣言の照合と更新はその保護ルールに触れないため、存在の宣言では返さない。
// ほかの管理の単位では nil を返す。
func uninterpretedPartsOf(unit setting.Unit, desired setting.Value, observed github.ObservationResult) []github.UninterpretedPart {
	if unit.Key == setting.RulesetResource {
		return observed.Rulesets.Lookup(unit.Ruleset).UninterpretedParts()
	}
	if !declaresEnvironmentAbsent(unit, desired) {
		return nil
	}
	environment, _ := observed.Environments.Lookup(unit.Environment).Existing()
	return environment.UninterpretedProtectionRules
}
