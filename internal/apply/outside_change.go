package apply

import (
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// unexpectedOutsideChange は、変更対象外の設定の予期しない変化。どの設定かと、更新直前と更新後の観測結果を持つ。
type unexpectedOutsideChange struct {
	setting       outsideSetting
	before, after outsideObservation
}

// outsideSetting は、更新の前後で比べた変更対象外の設定の識別。
type outsideSetting struct {
	unit setting.Unit
	// item は、unit の設定グループの省略した項目だけを比べたときの、その項目。値の全体か方式を比べたときは空。
	item setting.OptionalItem
}

// outsideObservation は、予期しない変化とした設定の、一つの観測の時点の観測結果。観測値か、知らない値のどちらか。
// ほかの理由の観測不能を含む組は変化にならず記録に現れないため、理由を持つ観測結果の型 (github.SettingObservation) を使わない。
type outsideObservation struct {
	value    outsideValue
	observed bool
}

// outsideValue は、変更対象外の設定として比べた値。設定の値か、デプロイ元制限の方式のどちらか一方を持つ。
// 方式を setting.DeploymentBranchPolicyValue で持たないのは、方式が selected のとき個別パターンが一つもない値と区別できなくなるため。
// どちらを持つかは mode が空でないかで決まる。空の方式は定義されていないため。settingOutsideValue と modeOutsideValue でだけ作る。
type outsideValue struct {
	value setting.Value
	mode  setting.DeploymentBranchPolicyMode
}

// unexpectedOutsideChanges は、change の変更対象外の設定について、更新後の観測 after での予期しない変化を返す。
// before は、開始した更新操作の分だけの直前の観測である。
// ドメインモデルの観測の時点の定めに従い、更新エンドポイントごとに、それへ送った最初の更新操作の直前と比べる。
// 更新エンドポイントを引けない更新操作 (changeplan.UpdateOperation.Endpoint) は、そこで観測するものが変更対象外の設定にならないため比べない。
// 比べる範囲はアーキテクチャ設計の未管理設定を保全する更新方式と、設定ごとの設計の更新方式に従う。
func unexpectedOutsideChanges(change changeplan.LogicalChange, before []github.ObservationResult, after github.ObservationResult) []unexpectedOutsideChange {
	var changes []unexpectedOutsideChange
	var compared []github.UpdateEndpoint
	for i, b := range before {
		operation := change.Operations[i]
		endpoint, ok := operation.Endpoint()
		if !ok || slices.ContainsFunc(compared, endpoint.Same) {
			continue
		}
		compared = append(compared, endpoint)
		changes = append(changes, outsideChangesAt(endpoint, change.ExcludedFromOutsideSettings(), b, after)...)
		changes = append(changes, omittedItemChanges(operation, b, after)...)
	}
	return changes
}

// outsideChangesAt は、更新要求を送った endpoint で観測する設定のうち、変更対象外の設定から除く excluded に含まれないものについて、
// 更新直前と更新後の観測値の差を、endpoint で観測する設定の並びで返す。
// 観測は設定の領域の単位で読むが、同じ設定の領域でも別の更新エンドポイントの設定は更新操作の影響を受けないため比べない。
// 片方でも観測不能な設定の比べ方は observationChange に従う。
func outsideChangesAt(endpoint github.UpdateEndpoint, excluded []setting.Unit, before, after github.ObservationResult) []unexpectedOutsideChange {
	var changes []unexpectedOutsideChange
	for _, observed := range endpoint.ObservedSettings() {
		unit := observed.Unit()
		if slices.ContainsFunc(excluded, unit.Same) {
			continue
		}
		if b, a, changed := observedSettingChange(observed, before, after); changed {
			changes = append(changes, unexpectedOutsideChange{setting: outsideSetting{unit: unit}, before: b, after: a})
		}
	}
	return changes
}

// observedSettingChange は、更新エンドポイントで観測する設定 observed の、更新直前 before と更新後 after の観測結果を、観測する部分で比べる。
// デプロイ元制限の方式は、個別パターンの観測の可否によらず読めるため、値の全体の観測結果からではなく方式の観測結果から比べる。
func observedSettingChange(observed github.EndpointObservedSetting, before, after github.ObservationResult) (outsideObservation, outsideObservation, bool) {
	unit := observed.Unit()
	switch observed.Part() {
	case github.ObservedWholeValue:
		return observationChange(before.Setting(unit), after.Setting(unit), setting.Value.Equal, settingOutsideValue)
	case github.ObservedDeploymentBranchPolicyMode:
		return observationChange(
			before.Environments.Lookup(unit.Environment()).DeploymentBranchPolicyMode(), after.Environments.Lookup(unit.Environment()).DeploymentBranchPolicyMode(),
			func(a, b setting.DeploymentBranchPolicyMode) bool { return a == b }, modeOutsideValue,
		)
	}
	return invariant.UnhandledCase[outsideObservation](observed.Part()), outsideObservation{}, false
}

// omittedItemChanges は、更新操作の値が省略した設定グループの項目について、更新直前と更新後の観測値の差を返す。
// 省略した項目は更新要求で送らず GitHub が保持する値に任せるため、期待状態の確認は比べない。そのため、更新操作の影響を受けていない保証をここで与える。
// 値が宣言した項目は、期待状態の確認が比べるため返さない。
// どちらかの観測で値が返らなければ比べず、省略した項目を GitHub が保持した確認結果を保全の根拠にする (Actions の設計の更新方式)。
func omittedItemChanges(operation changeplan.UpdateOperation, before, after github.ObservationResult) []unexpectedOutsideChange {
	omitted := operation.Value.OmittedItems()
	if len(omitted) == 0 {
		return nil
	}
	beforeValue, beforeOK := before.Setting(operation.Unit).Value()
	afterValue, afterOK := after.Setting(operation.Unit).Value()
	if !beforeOK || !afterOK {
		return nil
	}
	var changes []unexpectedOutsideChange
	for _, item := range omitted {
		b, a := beforeValue.Item(item), afterValue.Item(item)
		if b.Equal(a) {
			continue
		}
		changes = append(changes, unexpectedOutsideChange{
			setting: outsideSetting{unit: operation.Unit, item: item},
			before:  observedOutside(b), after: observedOutside(a),
		})
	}
	return changes
}

// observationChange は、変更対象外の設定の更新直前 before と更新後 after の観測結果が予期しない変化かを判定し、変化なら両側の観測結果と真を返す。
// 両方が観測値なら equal で比べ、value で比べた値に写す。片方が知らない値で、もう片方が観測値なら、知らない値は reco の知るどの値とも異なり、値が変わったことは確かなため変化とする。
// 上位の設定から理由を引き継いだ観測不能は、その設定の値が知らない値とは限らないため、比べる設定に含めない。
// それ以外の観測不能を含む組は、比べる値がなく変化としない。知らない値どうしも、同じ値かを判断できないため比べない。
func observationChange[T any](before, after github.SettingObservation[T], equal func(T, T) bool, value func(T) outsideValue) (outsideObservation, outsideObservation, bool) {
	b, beforeOK := before.Value()
	a, afterOK := after.Value()
	switch {
	case beforeOK && afterOK:
		return outsideObservation{value: value(b), observed: true}, outsideObservation{value: value(a), observed: true}, !equal(b, a)
	case beforeOK && after.HasUnknownValue():
		return outsideObservation{value: value(b), observed: true}, outsideObservation{}, true
	case afterOK && before.HasUnknownValue():
		return outsideObservation{}, outsideObservation{value: value(a), observed: true}, true
	}
	return outsideObservation{}, outsideObservation{}, false
}

// observedOutside は、設定の値 v を観測値とする観測結果を返す。
func observedOutside(v setting.Value) outsideObservation {
	return outsideObservation{value: settingOutsideValue(v), observed: true}
}

// settingOutsideValue は、設定の値 v を比べた値に写す。
func settingOutsideValue(v setting.Value) outsideValue {
	return outsideValue{value: v}
}

// modeOutsideValue は、デプロイ元制限の方式 mode を比べた値に写す。
func modeOutsideValue(mode setting.DeploymentBranchPolicyMode) outsideValue {
	return outsideValue{mode: mode}
}
