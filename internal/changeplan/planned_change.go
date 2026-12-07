package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// isConfirmedCreation は、照合結果 result と計画時の観測結果 observed の変更予定が、確認済みの差分の作成 (存在しないと確かめたリポジトリリソースの不一致) かを返す。
// 属する先が存在しないために比較不能で、先に属する先を作成する作成は含まない。
// 作成かどうかを読む処理ごとに条件を組み立てると、存在しないことの宣言を受け付ける種類で削除を作成と取り違えるため、判断の前後のどちらもここで判定する。
// 存在しないことはリポジトリリソースの観測値にだけ現れるため、Key でリポジトリリソースに限らない。
// 不一致は観測値があるときにだけ生じるため、観測値のない不一致は Equal で止まる。
func isConfirmedCreation(result ReconciliationResult, observed observation.SettingObservation[setting.Value]) bool {
	if result != Mismatch {
		return false
	}
	v, _ := observed.Value()
	return v.Equal(setting.Absent())
}

// isEnvironmentCreation は、管理の単位 unit の変更予定が Environment の作成かを返す。
// Environment はリポジトリに属するため、その作成は常に確認済みの差分である。
func isEnvironmentCreation(unit setting.Unit, result ReconciliationResult, observed observation.SettingObservation[setting.Value]) bool {
	return unit.Key() == setting.EnvironmentResource && isConfirmedCreation(result, observed)
}

// isDeletion は、照合結果 result と期待値 desired の変更予定が、削除 (存在しないことを宣言し、存在を観測したリポジトリリソースの不一致) かを返す。
// 削除かどうかを読む処理ごとに条件を組み立てると、比較不能な変更予定を削除と取り違えるため、判断の前後のどちらもここで判定する。
// 期待値が存在しないことの不一致は、観測が存在することのときにだけ生じるため、観測値を読まない。
func isDeletion(result ReconciliationResult, desired setting.Value) bool {
	return result == Mismatch && desired.Equal(setting.Absent())
}

// isEnvironmentDeletion は、管理の単位 unit の変更予定が Environment の削除かを返す。
func isEnvironmentDeletion(unit setting.Unit, result ReconciliationResult, desired setting.Value) bool {
	return unit.Key() == setting.EnvironmentResource && isDeletion(result, desired)
}

// enablesActions は、s が GitHub Actions を有効にする変更予定 (有効状態の宣言か Actions 許可ポリシーの変更) かを返す。
// 読む処理ごとに条件を組み立てると、Actions を有効にする経路を足したときに判定が食い違うため、判定をここだけに置く。
func enablesActions(s reconciledSetting) bool {
	return reenablesActions(s) || enablesActionsByPolicy(s.Unit, s.Result, s.Observed)
}

// reenablesActions は、s が、無効の Actions を有効状態の宣言で有効にする変更予定かを返す。
func reenablesActions(s reconciledSetting) bool {
	return s.Unit.Key() == setting.ActionsEnabled && s.Result == Mismatch && s.Desired.Bool()
}

// enablesActionsByPolicy は、管理の単位 unit の変更予定が、Actions 許可ポリシーの変更として GitHub Actions を有効にするかを返す。
// Actions 許可ポリシーの期待値は Actions が有効であることを含むため、Actions が無効で観測不能だったポリシーの変更予定が当たる。
func enablesActionsByPolicy(unit setting.Unit, result ReconciliationResult, observed observation.SettingObservation[setting.Value]) bool {
	return unit.Key() == setting.AllowedActions && result == NotComparable && observed.UnavailableReason() == observation.UpperSettingState(setting.ActionsEnabled)
}
