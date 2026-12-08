package github

import (
	"encoding/json"
	"fmt"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// secretScanning は Secret scanning の領域のうち、reco が観測する設定である。どちらも非公開リポジトリでは観測不能になる。
// PushProtection はリポジトリの push protection で、利用者が自分のアカウントに設定する push protection ではない。
type secretScanning struct {
	Enabled        observation.SettingObservation[bool]
	PushProtection observation.SettingObservation[bool]
}

// recordSettings は、Secret scanning の設定ごとの観測結果を b に渡す。
func (s secretScanning) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.SecretScanningEnabled, observation.Convert(s.Enabled, setting.BoolValue))
	b.SetSetting(setting.RepositoryPushProtection, observation.Convert(s.PushProtection, setting.BoolValue))
}

// securityAndAnalysisPayload は欠落と null を区別するため、各項目を未解釈の値で受ける。
type securityAndAnalysisPayload struct {
	SecretScanning               json.RawMessage `json:"secret_scanning"`
	SecretScanningPushProtection json.RawMessage `json:"secret_scanning_push_protection"`
}

type securityStatusPayload struct {
	Status json.RawMessage `json:"status"`
}

// decodeSecretScanning は、リポジトリの応答の security_and_analysis を Secret scanning の観測結果に変換する。
// 二つの status は別々に判定し、片方が知らない値でも、もう片方は観測値にする。依存する設定と前提の設定は、もう一方の状態によらず観測できるため。
// 公開範囲の取得条件で観測できないときは、security_and_analysis を読まない。二つの設定は同じ公開範囲で観測できず、
// push protection の公開範囲の取得条件が有効状態と食い違えば、理由を持たない観測不能になるため止まる。
func decodeSecretScanning(private bool, securityAndAnalysis json.RawMessage) (secretScanning, error) {
	if enabledReason, unavailable := observation.UnavailableForVisibility(setting.SecretScanningEnabled, private); unavailable {
		pushProtectionReason, _ := observation.UnavailableForVisibility(setting.RepositoryPushProtection, private)
		return secretScanning{
			Enabled:        observation.Unavailable[bool](enabledReason),
			PushProtection: observation.Unavailable[bool](pushProtectionReason),
		}, nil
	}
	if securityAndAnalysis == nil {
		return secretScanning{}, missingOrNullError([]string{"security_and_analysis"}, nil)
	}
	var p *securityAndAnalysisPayload
	if err := json.Unmarshal(securityAndAnalysis, &p); err != nil {
		return secretScanning{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if p == nil {
		return secretScanning{}, missingOrNullError(nil, []string{"security_and_analysis"})
	}
	enabled, err := securityStatusObservation("security_and_analysis.secret_scanning", p.SecretScanning)
	if err != nil {
		return secretScanning{}, err
	}
	pushProtection, err := securityStatusObservation("security_and_analysis.secret_scanning_push_protection", p.SecretScanningPushProtection)
	if err != nil {
		return secretScanning{}, err
	}
	return secretScanning{Enabled: enabled, PushProtection: pushProtection}, nil
}

// securityStatusObservation は、security_and_analysis の項目 raw の status を有効状態の観測結果にする。field は項目の名前である。
// 項目か status が返らなければ、その設定だけを観測不能にする。null の項目と null の status は、省略ではないため取得契約に適合しない応答にする。
func securityStatusObservation(field string, raw json.RawMessage) (observation.SettingObservation[bool], error) {
	item, returned, err := optionalValue[securityStatusPayload](field, raw)
	if err != nil {
		return observation.SettingObservation[bool]{}, err
	}
	if !returned {
		return observation.Unavailable[bool](observation.UnverifiableNotReturned), nil
	}
	return optionalEnumObservation(field+".status", item.Status, parseSecurityStatus)
}

// securityStatus は、有効状態を security_and_analysis の項目の status にする。parseSecurityStatus の逆である。
func securityStatus(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

// parseSecurityStatus は security_and_analysis の項目の status を有効状態に読む。GitHub の定義に合わせて大文字と小文字を区別する。
func parseSecurityStatus(status string) (enabled, ok bool) {
	switch status {
	case "enabled":
		return true, true
	case "disabled":
		return false, true
	}
	return false, false
}
