package show

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// writeSecurity は security を書く。
func writeSecurity(b *strings.Builder, d github.Dependabot, s github.SecretScanning, p github.PrivateVulnerabilityReporting, c github.CodeScanningDefaultSetup) {
	b.WriteString("    security:\n")
	fmt.Fprintf(b, "      dependabot_alerts: %t\n", d.Alerts)
	b.WriteString("      dependabot_security_updates: " + securityUpdatesText(d.SecurityUpdates) + "\n")
	b.WriteString(secretScanningSettingLine("secret_scanning", s.Enabled))
	b.WriteString(secretScanningSettingLine("secret_scanning_push_protection", s.PushProtection))
	b.WriteString(publicRepositorySettingLine("private_vulnerability_reporting", p.Enabled))
	writeCodeScanningDefaultSetup(b, c)
}

// securityUpdatesText は Dependabot security updates の値の表示を返す。
func securityUpdatesText(v setting.DependabotSecurityUpdatesState) string {
	switch v {
	case setting.DependabotSecurityUpdatesDisabled:
		return "false"
	case setting.DependabotSecurityUpdatesEnabled:
		return "true"
	case setting.DependabotSecurityUpdatesPaused:
		return "true # paused by GitHub (still enabled)"
	}
	return invariant.UnhandledCase[string](v)
}

// secretScanningSettingLine は、非公開に加えて GitHub が知らない値を返したときも観測不能になる真偽値の設定 key の行を返す。
// 知らない値のときはその行だけを YAML のコメントにし、ほかの理由は publicRepositorySettingLine が扱う。
func secretScanningSettingLine(key string, o github.SettingObservation[bool]) string {
	if o.HasUnknownValue() {
		return "      # " + key + ": " + unknownValueText + "\n"
	}
	return publicRepositorySettingLine(key, o)
}

// publicRepositorySettingLine は、非公開リポジトリでは観測不能になる真偽値の設定 key の行を返す。観測不能の値は期待値として読ませないよう、YAML のコメントにする。
// 非公開以外の理由はこれらの設定に当たらず、非公開の文言で黙って示さないよう止まる。
func publicRepositorySettingLine(key string, o github.SettingObservation[bool]) string {
	if enabled, ok := o.Value(); ok {
		return fmt.Sprintf("      %s: %t\n", key, enabled)
	}
	if reason := o.UnavailableReason(); reason != github.UnavailablePrivateRepository {
		return invariant.Violated[string]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
	return "      # " + key + ": " + privateRepositoryText + "\n"
}
