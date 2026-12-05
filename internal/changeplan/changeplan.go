// Package changeplan は、設定宣言と観測結果を照合し、変更計画を生成する。
package changeplan

import (
	"context"
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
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
	// 並びは表示仕様が定める変更予定の表示順。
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
	Observed github.SettingObservation[setting.Value]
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
	// ResumedSettings は、Actions を有効にする変更予定に添える再開する設定のうち、GitHub が必ず値を残している Actions の設定。当たらなければ nil。
	ResumedSettings []setting.Key
	// ResumesDefaultSetup は、Actions を有効にする変更予定で、無効にする前に構成済みだった Default setup が再開し得ることを添えるか。
	// 構成が残っているかを観測できないため、ResumedSettings と分けて持つ。
	ResumesDefaultSetup bool
	// EnvironmentDeletionLoss は、失われる値の全体を示せる Environment の削除の変更予定でだけ持つ。ほかの計画では nil。
	EnvironmentDeletionLoss *EnvironmentDeletionLoss
}

// Generate は、targets の変更計画を生成する。
// 観測操作の失敗は、文言が対象名を含むため文言を変えずに返し、比較不能にはしない。
func Generate(ctx context.Context, client *github.Client, targets Targets) (Plan, error) {
	repositories := make([]RepositoryPlan, 0, len(targets.repositories))
	for _, target := range targets.repositories {
		r, err := generateRepositoryPlan(ctx, client, target)
		if err != nil {
			return Plan{}, err
		}
		repositories = append(repositories, r)
	}
	return Plan{Repositories: repositories}, nil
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

// EnablesActionsByPolicy は、この変更予定が Actions 許可ポリシーの変更として GitHub Actions を有効にするかを返す。
func (s SettingPlan) EnablesActionsByPolicy() bool {
	return enablesActionsByPolicy(s.Unit, s.Judgment.Result(), s.Observed)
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

// generateRepositoryPlan は、一つの対象リポジトリを計画時に観測し、リポジトリの計画を生成する。
func generateRepositoryPlan(ctx context.Context, client *github.Client, target configuration.RepositoryDeclaration) (RepositoryPlan, error) {
	observed, err := client.Observe(ctx, target.Reference, planScope(target.DesiredState))
	if err != nil {
		return RepositoryPlan{}, err
	}
	reconciled := reconcile(target.DesiredState, observed)
	var settings []SettingPlan
	for _, s := range reconciled {
		settings = append(settings, planSetting(s, reconciled, observed))
	}
	return RepositoryPlan{Target: target.Reference, RepositoryID: observed.RepositoryID, Settings: settings}, nil
}

// planSetting は、照合した管理設定 s に、適用可能性の判断と、副作用、再開する設定を添えて、管理設定の計画にする。
// settings は s と同じリポジトリの照合した管理設定で、observed は計画時の観測結果である。
func planSetting(s reconciledSetting, settings []reconciledSetting, observed github.ObservationResult) SettingPlan {
	effects, unaffected := sideEffects(s, observed, settings)
	return SettingPlan{
		Unit: s.Unit, Observed: s.Observed, EnvironmentIdentityBasis: s.EnvironmentIdentityBasis, RulesetIdentityBasis: s.RulesetIdentityBasis, Desired: s.Desired,
		Judgment:    judge(s, settings, observed),
		SideEffects: effects, SettingsExpectedUnaffected: unaffected,
		ResumedSettings: resumedSettings(s, settings), ResumesDefaultSetup: resumesDefaultSetup(s, settings, observed),
		EnvironmentDeletionLoss: s.EnvironmentDeletionLoss,
	}
}

// declaresEnvironmentAbsent は、管理の単位 unit と期待値 desired が、存在しないことを宣言した Environment そのものかを返す。
// 判定を呼び出し元ごとに組み立てて食い違わせないため、判定をここだけに置く。
func declaresEnvironmentAbsent(unit setting.Unit, desired setting.Value) bool {
	return unit.Key() == setting.EnvironmentResource && desired.Equal(setting.Absent())
}
