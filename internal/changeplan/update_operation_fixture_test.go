package changeplan

import (
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// sentValuesFrom は、管理設定 settings の期待値を、その並びのまま送る値にして返す。
func sentValuesFrom(settings []configuration.ManagedSetting) []settingdef.SentValue {
	sent := make([]settingdef.SentValue, len(settings))
	for i, s := range settings {
		sent[i] = settingdef.SendValue(s.Unit, s.Desired)
	}
	return sent
}

// environmentCreation は、Environment environment に存在することと、続けて more を送る作成の更新操作を、基準 bases で返す。
func environmentCreation(environment setting.Unit, bases []PreconditionBasis, more ...settingdef.SentValue) UpdateOperation {
	return UpdateOperation{
		Endpoint:          settingdef.EnvironmentEndpoint(environment.Environment()),
		SentValues:        append([]settingdef.SentValue{settingdef.SendValue(environment, setting.Present())}, more...),
		PreconditionBases: bases,
	}
}

// environmentUpdate は、Environment の中の設定 unit に値 value だけを、その Environment の更新エンドポイントへ送る更新操作を、基準 bases で返す。
func environmentUpdate(unit setting.Unit, value setting.Value, bases ...PreconditionBasis) UpdateOperation {
	return UpdateOperation{
		Endpoint:          settingdef.EnvironmentEndpoint(unit.Environment()),
		SentValues:        []settingdef.SentValue{settingdef.SendValue(unit, value)},
		PreconditionBases: bases,
	}
}
