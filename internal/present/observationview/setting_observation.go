package observationview

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// repositorySetting は、観測結果 observed から、リポジトリ設定 key の設定の観測結果を引く。
func repositorySetting(observed observation.Result, key setting.Key) observation.SettingObservation[setting.Value] {
	return observed.Setting(setting.RepositorySettingUnit(key))
}

// repositoryValue は、観測不能を示す行を持たないリポジトリ設定 key の値を、観測結果 observed から引く。
func repositoryValue(observed observation.Result, key setting.Key) setting.Value {
	return requireObserved(key, repositorySetting(observed, key))
}

// requireObserved は、観測不能を示す行を持たない設定 key の観測結果 o の値を返す。
// 観測はこれらの設定を観測不能にしないため、観測不能なら既定値で埋めて示さないよう止まる。
func requireObserved(key setting.Key, o observation.SettingObservation[setting.Value]) setting.Value {
	v, ok := o.Value()
	if !ok {
		return invariant.Violated[setting.Value]("observationview: %s is unavailable, which its line cannot show", key)
	}
	return v
}
