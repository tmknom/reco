package show

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// writeSecurity は security を書く。
// どの設定も観測不能でコメントの行だけになるときは、値のないマッピングを残さないよう、security ごとコメントにする (表示仕様のコメントにする範囲)。
func writeSecurity(b *strings.Builder, d github.Dependabot, s github.SecretScanning, p github.PrivateVulnerabilityReporting, c github.CodeScanningDefaultSetup) {
	var lines strings.Builder
	lines.WriteString(visibilityOrArchiveSettingLine("dependabot_alerts", d.Alerts, strconv.FormatBool))
	lines.WriteString(visibilityOrArchiveSettingLine("dependabot_security_updates", d.SecurityUpdates, securityUpdatesText))
	lines.WriteString(secretScanningSettingLine("secret_scanning", s.Enabled))
	lines.WriteString(secretScanningSettingLine("secret_scanning_push_protection", s.PushProtection))
	lines.WriteString(visibilityOrArchiveSettingLine("private_vulnerability_reporting", p.Enabled, strconv.FormatBool))
	writeCodeScanningDefaultSetup(&lines, c)
	if !hasValueLine(lines.String()) {
		b.WriteString("    # security:\n")
		b.WriteString(strings.ReplaceAll(lines.String(), "      # ", "    #   "))
		return
	}
	b.WriteString("    security:\n")
	b.WriteString(lines.String())
}

// hasValueLine は、行の並び lines が、YAML のコメントでない行を一つでも含むかを返す。
func hasValueLine(lines string) bool {
	for line := range strings.Lines(lines) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			return true
		}
	}
	return false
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

// secretScanningSettingLine は、リポジトリの状態に加えて GitHub が知らない値を返したときも観測不能になる真偽値の設定 key の行を返す。
// 知らない値のときはその行だけを YAML のコメントにする。
func secretScanningSettingLine(key string, o github.SettingObservation[bool]) string {
	if o.HasUnknownValue() {
		return "      # " + key + ": " + unknownValueText + "\n"
	}
	return visibilityOrArchiveSettingLine(key, o, strconv.FormatBool)
}

// visibilityOrArchiveSettingLine は、非公開かアーカイブ済みのリポジトリでは観測不能になる設定 key の行を、観測値を text で示して返す。
// 観測不能の値は期待値として読ませないよう、YAML のコメントにする。
func visibilityOrArchiveSettingLine[T any](key string, o github.SettingObservation[T], text func(T) string) string {
	if v, ok := o.Value(); ok {
		return fmt.Sprintf("      %s: %s\n", key, text(v))
	}
	return "      # " + key + ": " + visibilityOrArchiveText(key, o.UnavailableReason()) + "\n"
}
