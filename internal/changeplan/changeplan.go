// Package changeplan は、設定宣言と観測結果を照合し、変更計画を生成する。
package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// Plan は変更計画。
type Plan struct {
	// Repositories は、選択した対象リポジトリごとのリポジトリの計画。一つ以上を持ち、並びは設定宣言の並び。
	Repositories []RepositoryPlan
}

// RepositoryPlan は、一つの対象リポジトリについてのリポジトリの計画。
type RepositoryPlan struct {
	// Target は宣言の name。
	Target repository.Reference
	// RepositoryID は計画時の観測で得た、Target が指す実体の ID。承認されると、変更前提の同一性の基準になる。
	RepositoryID repository.ID
	// Settings は一致した設定も含む。変更予定とは IsPlannedChange で区別する。
	// 並び (reconcile) は実行の順序の基本になる計画の事実で、表示仕様の変更予定の表示順もこの並びに従う。
	Settings []SettingPlan
}

// SettingPlan は、一つの管理設定についての計画。
// Judgment の照合結果は Observed と Desired から決まる。判定は照合結果で行い、Observed は値と理由の取り出しに使う。
type SettingPlan struct {
	// Unit は、この計画の管理の単位。Environment と Ruleset の名前の綴りは宣言のまま。
	Unit setting.Unit
	// Observed は計画時の設定の観測結果。リポジトリリソースそのものの計画では、存在の観測結果である。
	// 観測不能のときだけ比較不能になり、その理由が比較できない理由になる。
	// 省略しても GitHub が値を保持する項目を省略した管理設定では、その項目を除いた値である。
	Observed observation.SettingObservation[setting.Value]
	// EnvironmentIdentityBasis は、Environment そのものの計画で、計画時に存在を観測した Environment の ID。承認されると変更前提の同一性の基準になる。
	// ほかの計画と、存在しない Environment の計画ではゼロ値。
	EnvironmentIdentityBasis EnvironmentIdentityBasis
	// RulesetIdentityBasis は、Ruleset そのものの計画で、計画時に存在を観測した Ruleset の ID。承認されると変更前提の同一性の基準になる。
	// ほかの計画と、存在しない Ruleset の計画ではゼロ値。
	RulesetIdentityBasis RulesetIdentityBasis
	Desired              setting.Value
	Judgment             Judgment
	// SideEffects は変更予定に伴う副作用。副作用がなければ nil。
	SideEffects []SideEffect
	// SettingsExpectedUnaffected は、副作用を示さなかった設定。変更前提にだけ含める。当たらなければ nil。
	SettingsExpectedUnaffected []SettingExpectedUnaffected
	// ResumedSettings は、変更予定に添える再開する設定を、必ず残るもの、残っていれば戻るものの順に持つ。当たらなければ nil。
	ResumedSettings []ResumedSetting
	// EnvironmentDeletionLoss は、失われる値の全体を示せる Environment の削除の変更予定でだけ持つ。ほかの計画では nil。
	EnvironmentDeletionLoss *EnvironmentDeletionLoss
	// Notes は、変更予定に添える変更予定の注記。当たらなければ nil。
	Notes []PlannedChangeNote
}

// Generate は、計画時の観測を終えた対象リポジトリ observed から、その並びで変更計画を生成する。GitHub とは通信しない。
func Generate(observed []ObservedTarget) Plan {
	definitions := settingdef.All()
	repositories := make([]RepositoryPlan, 0, len(observed))
	for _, target := range observed {
		repositories = append(repositories, generateRepositoryPlan(target, definitions))
	}
	return Plan{Repositories: repositories}
}

// HasPlannedChanges は、変更計画が変更予定を一つでも持つかを返す。
func (p Plan) HasPlannedChanges() bool {
	return slices.ContainsFunc(p.Repositories, RepositoryPlan.HasPlannedChanges)
}

// Count は、照合結果が result の設定の数を返す。
func (r RepositoryPlan) Count(result ReconciliationResult) int {
	n := 0
	for _, s := range r.Settings {
		if s.Judgment.Result() == result {
			n++
		}
	}
	return n
}

// HasPlannedChanges は、変更予定があるかを返す。
func (r RepositoryPlan) HasPlannedChanges() bool {
	return slices.ContainsFunc(r.Settings, SettingPlan.IsPlannedChange)
}

// NotApplicableChanges は、適用不能な変更予定を計画の並びで返す。なければ nil を返す。
// 適用不能な変更予定を挙げる処理ごとに走査を組み立てると挙げる対象が食い違うため、挙げるときはここで取り出す。
func (r RepositoryPlan) NotApplicableChanges() []SettingPlan {
	var found []SettingPlan
	for _, s := range r.Settings {
		if a, ok := s.Judgment.Applicability(); ok && !a.IsApplicable() {
			found = append(found, s)
		}
	}
	return found
}

// ImpliedChange は、変更予定の期待値が含む状態のうち、その変更予定が変える設定と、変えたあとの値。
type ImpliedChange struct {
	Unit  setting.Unit
	Value setting.Value
}

// ImpliedChanges は、この変更予定の期待値が含む状態のうち、この変更予定が変えるものを、設定の定義の事実の並びで返す。なければ nil を返す。
// 計画の値と設定の定義だけで決まるため、フィールドに持たず導く。
func (s SettingPlan) ImpliedChanges() []ImpliedChange {
	return impliedChangesOf(s, settingdef.All())
}

// impliedChangesOf は、変更予定 s の期待値が含む状態のうち、s が変えるもの (期待値が含む状態による入り) を、設定の定義 d の事実から返す。
// 入りは比較不能な変更予定にだけある (stateEntries)。
func impliedChangesOf(s SettingPlan, d settingdef.Definitions) []ImpliedChange {
	if s.Judgment.Result() != NotComparable {
		return nil
	}
	var changes []ImpliedChange
	for _, entry := range impliedStateEntries(s.Unit, s.Observed, d) {
		changes = append(changes, ImpliedChange{Unit: relatedUnit(s.Unit, entry.key), Value: entry.value})
	}
	return changes
}

// IsConfirmedCreation は、この変更予定が確認済みの差分の作成 (存在しないと確かめたリポジトリリソースの不一致) かを返す。
func (s SettingPlan) IsConfirmedCreation() bool {
	return isConfirmedCreation(s.Judgment.Result(), s.Observed)
}

// IsEnvironmentCreation は、この変更予定が Environment の作成かを返す。
func (s SettingPlan) IsEnvironmentCreation() bool {
	return isEnvironmentCreation(s.Unit, s.Judgment.Result(), s.Observed)
}

// IsDeletion は、この変更予定が削除 (存在しないことを宣言し、存在を観測したリポジトリリソースの不一致) かを返す。
func (s SettingPlan) IsDeletion() bool {
	return isDeletion(s.Judgment.Result(), s.Desired)
}

// IsEnvironmentDeletion は、この変更予定が Environment の削除かを返す。
func (s SettingPlan) IsEnvironmentDeletion() bool {
	return isEnvironmentDeletion(s.Unit, s.Judgment.Result(), s.Desired)
}

// IsPlannedChange は、この管理設定が変更予定 (不一致か比較不能の管理設定) かを返す。
// 変更予定かどうかの定義は、適用可能性を持つかとして Judgment が持つ。読む処理ごとに条件を組み立てると定義が食い違うため。
// 照合結果のない計画は、変更不要とも変更予定とも決められないため止まる。
func (s SettingPlan) IsPlannedChange() bool {
	if s.Judgment.Result() == 0 {
		return invariant.Violated[bool]("changeplan: %q has no reconciliation result", s.Unit.Key())
	}
	_, ok := s.Judgment.Applicability()
	return ok
}

// RelatedUnit は、この管理設定が関わる設定の形 key (適用不能の理由が伴う前提の設定など) を、設定の識別にして返す。
// 計画が関わる設定を指すのと同じ規則で指し、表示が規則を写さずに済むようにする。
func (s SettingPlan) RelatedUnit(key setting.Key) setting.Unit {
	return relatedUnit(s.Unit, key)
}

// generateRepositoryPlan は、計画時の観測を終えた一つの対象リポジトリ target から、設定の定義 definitions の事実を使ってリポジトリの計画を生成する。
func generateRepositoryPlan(target ObservedTarget, definitions settingdef.Definitions) RepositoryPlan {
	declaration, observed := target.declaration, target.observed
	reconciled := reconcile(declaration.DesiredState, observed)
	var settings []SettingPlan
	for _, s := range reconciled {
		settings = append(settings, planSetting(s, reconciled, observed, definitions))
	}
	// 注記を求める時点はアーキテクチャ設計の変更計画と実行単位に従う。
	for i := range settings {
		settings[i].Notes = notesOf(settings[i], settings, observed, definitions)
	}
	return RepositoryPlan{Target: declaration.Reference, RepositoryID: observed.RepositoryID(), Settings: settings}
}

// planSetting は、照合した管理設定 s に、適用可能性の判断と、副作用、再開する設定を添えて、管理設定の計画にする。
// 再開する設定は、副作用として示した設定を除くため、副作用のあとに求める。
// settings は s と同じリポジトリの照合した管理設定で、observed は計画時の観測結果、definitions は設定の定義である。
func planSetting(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions) SettingPlan {
	effects, unaffected := sideEffects(s, observed, settings, definitions)
	return SettingPlan{
		Unit: s.Unit, Observed: s.Observed, EnvironmentIdentityBasis: s.EnvironmentIdentityBasis, RulesetIdentityBasis: s.RulesetIdentityBasis, Desired: s.Desired,
		Judgment:    judge(s, settings, observed, definitions),
		SideEffects: effects, SettingsExpectedUnaffected: unaffected,
		ResumedSettings:         resumedSettings(s, settings, effects, observed, definitions),
		EnvironmentDeletionLoss: s.EnvironmentDeletionLoss,
	}
}

// relatedUnit は、管理の単位 unit の設定が関わる設定の形 key を、設定の識別 (setting.Unit) にして返す。その変更計画で宣言されていない設定も指す。
// Environment の名前を含む形は、unit と同じ Environment の中の設定を指す。
func relatedUnit(unit setting.Unit, key setting.Key) setting.Unit {
	if key.HasEnvironmentName() {
		return setting.EnvironmentSettingUnit(key, unit.Environment())
	}
	return setting.RepositorySettingUnit(key)
}

// settingPlanIn は、管理設定の計画 settings から、管理の単位 unit の計画を返す。なければ偽を返す。
func settingPlanIn(settings []SettingPlan, unit setting.Unit) (SettingPlan, bool) {
	for _, s := range settings {
		if s.Unit.Same(unit) {
			return s, true
		}
	}
	return SettingPlan{}, false
}
