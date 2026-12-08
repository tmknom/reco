package settingdef

import "github.com/tmknom/reco/internal/setting"

// SentValue は送る値で、更新操作が更新エンドポイントに求める、一つの設定とその値か、加えるか取り除く個別パターン一つ。
// 値と個別パターンを両方持つ状態を作れないよう、フィールドを公開せず SendValue と SendDeploymentPattern でだけ作る。
type SentValue struct {
	unit    setting.Unit
	value   setting.Value
	pattern setting.DeploymentPattern
	// isPattern は、値ではなく個別パターンを送ること。
	isPattern bool
}

// SendValue は、管理の単位 unit を値 value にする送る値を返す。
func SendValue(unit setting.Unit, value setting.Value) SentValue {
	return SentValue{unit: unit, value: value}
}

// SendDeploymentPattern は、管理の単位 unit (デプロイ元制限) に個別パターン pattern を加えるか取り除く送る値を返す。
// 加えるか取り除くかは、送る更新エンドポイントの契約の送る部分で決まる。
func SendDeploymentPattern(unit setting.Unit, pattern setting.DeploymentPattern) SentValue {
	return SentValue{unit: unit, pattern: pattern, isPattern: true}
}

// Unit は、送る値の管理の単位を返す。
func (v SentValue) Unit() setting.Unit {
	return v.unit
}

// Value は、送る設定の値と真を返す。個別パターンを送るなら偽を返す。
func (v SentValue) Value() (setting.Value, bool) {
	return v.value, !v.isPattern
}

// DeploymentPattern は、送る個別パターンと真を返す。設定の値を送るなら偽を返す。
func (v SentValue) DeploymentPattern() (setting.DeploymentPattern, bool) {
	return v.pattern, v.isPattern
}
