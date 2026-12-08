package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// observesDefaultSetup は、Default setup の状態の観測結果 state から、reco がそのリポジトリの Default setup を観測するか (公開リポジトリか) を返す。
// 非公開リポジトリでは読み取り要求を送らずに観測不能とするため (Security の設計の観測)、知らない値と返らなかった値の観測不能は観測するリポジトリ (公開) に数える。
func observesDefaultSetup(state observation.SettingObservation[setting.Value]) bool {
	if _, ok := state.Value(); ok {
		return true
	}
	return state.UnavailableReason() != observation.RepositoryVisibility(observation.VisibilityPrivate)
}
