package execution

import (
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// UnexpectedOutsideChange は、変更対象外の設定の予期しない変化。どの設定かと、更新直前と更新後の観測結果を持つ。
type UnexpectedOutsideChange struct {
	setting       outsideSetting
	before, after OutsideObservation
}

// outsideSetting は、更新の前後で比べた変更対象外の設定の識別。
type outsideSetting struct {
	unit setting.Unit
	// item は、unit の設定グループの省略した項目だけを比べたときの、その項目。値の全体か方式を比べたときは空。
	item setting.OptionalItem
}

// OutsideObservation は、予期しない変化とした設定の、一つの観測の時点の観測結果。観測値か、知らない値のどちらか。ゼロ値は知らない値である。
// ほかの理由の観測不能を含む組は変化にならず記録に現れないため、理由を持つ観測結果の型 (observation.SettingObservation) を使わない。
type OutsideObservation struct {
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

// NewUnexpectedOutsideChange は、変更対象外の設定 unit (省略した項目だけを比べたときは、その項目 item。ほかは空) が、
// 更新直前の観測結果 before から更新後の観測結果 after に変わった予期しない変化を組み立てる。
// 実行は比べた結果から作るため使わない。記録を読む側のテストが、実行を経ずに記録を作るために使う。
func NewUnexpectedOutsideChange(unit setting.Unit, item setting.OptionalItem, before, after OutsideObservation) UnexpectedOutsideChange {
	return UnexpectedOutsideChange{setting: outsideSetting{unit: unit, item: item}, before: before, after: after}
}

// Setting は、比べた変更対象外の設定を返す。
func (c UnexpectedOutsideChange) Setting() setting.Unit {
	return c.setting.unit
}

// Item は、設定グループの省略した項目だけを比べたときの、その項目を返す。値の全体か方式を比べたときは空を返す。
func (c UnexpectedOutsideChange) Item() setting.OptionalItem {
	return c.setting.item
}

// Before は、更新直前の観測結果を返す。
func (c UnexpectedOutsideChange) Before() OutsideObservation {
	return c.before
}

// After は、更新後の観測結果を返す。
func (c UnexpectedOutsideChange) After() OutsideObservation {
	return c.after
}

// ObservedOutsideValue は、設定の値 v を観測値とする観測結果を返す。
func ObservedOutsideValue(v setting.Value) OutsideObservation {
	return OutsideObservation{value: settingOutsideValue(v), observed: true}
}

// ObservedOutsideMode は、デプロイ元制限の方式 mode を観測値とする観測結果を返す。
func ObservedOutsideMode(mode setting.DeploymentBranchPolicyMode) OutsideObservation {
	return OutsideObservation{value: modeOutsideValue(mode), observed: true}
}

// Observed は、観測値かを返す。偽なら知らない値である。
func (o OutsideObservation) Observed() bool {
	return o.observed
}

// Mode は、デプロイ元制限の方式を比べた観測値の方式と真を返す。設定の値を比べた観測値と知らない値では偽を返す。
func (o OutsideObservation) Mode() (setting.DeploymentBranchPolicyMode, bool) {
	return o.value.mode, o.value.mode != ""
}

// Value は、設定の値を比べた観測値の値を返す。方式を比べた観測値と知らない値ではゼロ値を返す。
func (o OutsideObservation) Value() setting.Value {
	return o.value.value
}

// unexpectedOutsideChanges は、change の変更対象外の設定について、更新後の観測 after での予期しない変化を返す。
// before は、開始した更新操作の分だけの直前の観測である。
// ドメインモデルの観測の時点の定めに従い、更新エンドポイントごとに、それへ送った最初の更新操作の直前と比べる。
// 比べる設定は、更新エンドポイントの契約が挙げる reco が観測する設定から導く。範囲の根拠はアーキテクチャ設計の未管理設定を保全する更新方式と、設定ごとの設計の更新方式に従う。
func unexpectedOutsideChanges(change changeplan.LogicalChange, before []observation.Result, after observation.Result) []UnexpectedOutsideChange {
	definitions := settingdef.All()
	var changes []UnexpectedOutsideChange
	var compared []settingdef.UpdateEndpoint
	for i, b := range before {
		operation := change.Operations[i]
		if slices.ContainsFunc(compared, operation.Endpoint.Same) {
			continue
		}
		compared = append(compared, operation.Endpoint)
		changes = append(changes, outsideChangesAt(definitions.ObservedSettingsAt(operation.Endpoint), change.ExcludedFromOutsideSettings(), b, after)...)
		changes = append(changes, omittedItemChanges(operation, b, after)...)
	}
	return changes
}

// outsideChangesAt は、更新要求を送った更新エンドポイントで観測する設定 observedAtEndpoint のうち、変更対象外の設定から除く excluded に含まれないものについて、
// 更新直前と更新後の観測値の差を、observedAtEndpoint の並びで返す。
// 観測は設定の領域の単位で読むが、同じ設定の領域でも別の更新エンドポイントの設定は更新操作の影響を受けないため比べない。
// 片方でも観測不能な設定の比べ方は observationChange に従う。
func outsideChangesAt(observedAtEndpoint []settingdef.ObservedSettingAtEndpoint, excluded []setting.Unit, before, after observation.Result) []UnexpectedOutsideChange {
	var changes []UnexpectedOutsideChange
	for _, observed := range observedAtEndpoint {
		unit := observed.Unit()
		if slices.ContainsFunc(excluded, unit.Same) {
			continue
		}
		if b, a, changed := observedSettingChange(observed, before, after); changed {
			changes = append(changes, UnexpectedOutsideChange{setting: outsideSetting{unit: unit}, before: b, after: a})
		}
	}
	return changes
}

// observedSettingChange は、更新エンドポイントで観測する設定 observed の、更新直前 before と更新後 after の観測結果を、観測する部分で比べる。
// デプロイ元制限の方式は、個別パターンの観測の可否によらず読めるため、値の全体の観測結果からではなく方式の観測結果から比べる。
func observedSettingChange(observed settingdef.ObservedSettingAtEndpoint, before, after observation.Result) (OutsideObservation, OutsideObservation, bool) {
	unit := observed.Unit()
	switch observed.Part() {
	case settingdef.ObservedWholeValue:
		return observationChange(before.Setting(unit), after.Setting(unit), setting.Value.Equal, settingOutsideValue)
	case settingdef.ObservedDeploymentBranchPolicyMode:
		return observationChange(
			before.Environments().Lookup(unit.Environment()).DeploymentBranchPolicyMode(), after.Environments().Lookup(unit.Environment()).DeploymentBranchPolicyMode(),
			func(a, b setting.DeploymentBranchPolicyMode) bool { return a == b }, modeOutsideValue,
		)
	}
	return invariant.UnhandledCase[OutsideObservation](observed.Part()), OutsideObservation{}, false
}

// omittedItemChanges は、更新操作の送る値が省略した設定グループの項目について、更新直前と更新後の観測値の差を、送る値の並びで返す。
// 省略した項目は更新要求で送らず GitHub が保持する値に任せるため、期待状態の確認は比べない。そのため、更新操作の影響を受けていない保証をここで与える。
// 値が宣言した項目は、期待状態の確認が比べるため返さない。
// どちらかの観測で値が返らなければ比べず、省略した項目を GitHub が保持した確認結果を保全の根拠にする (Actions の設計の更新方式)。
func omittedItemChanges(operation changeplan.UpdateOperation, before, after observation.Result) []UnexpectedOutsideChange {
	var changes []UnexpectedOutsideChange
	for _, sent := range operation.SentValues {
		// 個別パターンを送る値は設定の値を持たず、省略した項目もないため、ゼロ値の値から空の項目を得る
		value, _ := sent.Value()
		changes = append(changes, omittedItemChangesOf(sent.Unit(), value.OmittedItems(), before, after)...)
	}
	return changes
}

// omittedItemChangesOf は、管理の単位 unit の値が省略した項目 omitted について、更新直前と更新後の観測値の差を返す。
func omittedItemChangesOf(unit setting.Unit, omitted []setting.OptionalItem, before, after observation.Result) []UnexpectedOutsideChange {
	if len(omitted) == 0 {
		return nil
	}
	beforeValue, beforeOK := before.Setting(unit).Value()
	afterValue, afterOK := after.Setting(unit).Value()
	if !beforeOK || !afterOK {
		return nil
	}
	var changes []UnexpectedOutsideChange
	for _, item := range omitted {
		b, a := beforeValue.Item(item), afterValue.Item(item)
		if b.Equal(a) {
			continue
		}
		changes = append(changes, UnexpectedOutsideChange{
			setting: outsideSetting{unit: unit, item: item},
			before:  ObservedOutsideValue(b), after: ObservedOutsideValue(a),
		})
	}
	return changes
}

// observationChange は、変更対象外の設定の更新直前 before と更新後 after の観測結果が予期しない変化かを判定し、変化なら両側の観測結果と真を返す。
// 両方が観測値なら equal で比べ、value で比べた値に写す。片方が知らない値で、もう片方が観測値なら、知らない値は reco の知るどの値とも異なり、値が変わったことは確かなため変化とする。
// 上位の設定から理由を引き継いだ観測不能は、その設定の値が知らない値とは限らないため、比べる設定に含めない。
// それ以外の観測不能を含む組は、比べる値がなく変化としない。知らない値どうしも、同じ値かを判断できないため比べない。
func observationChange[T any](before, after observation.SettingObservation[T], equal func(T, T) bool, value func(T) outsideValue) (OutsideObservation, OutsideObservation, bool) {
	b, beforeOK := before.Value()
	a, afterOK := after.Value()
	switch {
	case beforeOK && afterOK:
		return OutsideObservation{value: value(b), observed: true}, OutsideObservation{value: value(a), observed: true}, !equal(b, a)
	case beforeOK && after.HasUnknownValue():
		return OutsideObservation{value: value(b), observed: true}, OutsideObservation{}, true
	case afterOK && before.HasUnknownValue():
		return OutsideObservation{}, OutsideObservation{value: value(a), observed: true}, true
	}
	return OutsideObservation{}, OutsideObservation{}, false
}

// settingOutsideValue は、設定の値 v を比べた値に写す。
func settingOutsideValue(v setting.Value) outsideValue {
	return outsideValue{value: v}
}

// modeOutsideValue は、デプロイ元制限の方式 mode を比べた値に写す。
func modeOutsideValue(mode setting.DeploymentBranchPolicyMode) outsideValue {
	return outsideValue{mode: mode}
}
