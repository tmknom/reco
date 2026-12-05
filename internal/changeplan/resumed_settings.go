package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// resumedSettings は、s が Actions を有効にする変更予定のとき、再開する設定のうち、GitHub が必ず値を残す Actions の設定を返す。当たらなければ nil を返す。
func resumedSettings(s reconciledSetting, settings []reconciledSetting) []setting.Key {
	var resumed []setting.Key
	switch {
	case reenablesActions(s):
		resumed = []setting.Key{setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired}
	case enablesActionsByPolicy(s.Unit, s.Result, s.Observed):
		resumed = []setting.Key{setting.SHAPinningRequired}
	}
	resumed = slices.DeleteFunc(resumed, func(key setting.Key) bool {
		return slices.ContainsFunc(settings, func(other reconciledSetting) bool { return other.Unit.Key() == key })
	})
	if len(resumed) == 0 {
		return nil
	}
	return resumed
}

// resumesDefaultSetup は、s が Actions を有効にする変更予定のとき、無効にする前に構成済みだった Default setup が再開し得るかを返す。
// Actions が無効のあいだ、Default setup の取得は構成が保たれていても未構成を返すため、状態の観測値は読まず、残っていれば再開することだけを示す
// (Actions の設計の適用可能性と副作用)。非公開リポジトリでは Default setup を観測しないため、状態を宣言したリポジトリでは管理設定のため、偽を返す。
func resumesDefaultSetup(s reconciledSetting, settings []reconciledSetting, observed github.ObservationResult) bool {
	if !reenablesActions(s) && !enablesActionsByPolicy(s.Unit, s.Result, s.Observed) || declares(settings, setting.DefaultSetupState) {
		return false
	}
	return observesDefaultSetup(observed.Setting(setting.RepositorySettingUnit(setting.DefaultSetupState)))
}

// reenablesActions は、s が、無効の Actions を有効状態の宣言で有効にする変更予定かを返す。
func reenablesActions(s reconciledSetting) bool {
	return s.Unit.Key() == setting.ActionsEnabled && s.Result == Mismatch && s.Desired.Bool()
}
