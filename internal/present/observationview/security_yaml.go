package observationview

import (
	"strings"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// writeDependabot は security の dependabot_alerts と dependabot_security_updates を書く。
func writeDependabot(b *strings.Builder, observed observation.Result) {
	b.WriteString(boolKeyLine("      ", setting.DependabotAlerts, repositoryValue(observed, setting.DependabotAlerts).Bool()))
	b.WriteString(securityUpdatesSettingLine(observation.Convert(repositorySetting(observed, setting.DependabotSecurityUpdates), setting.Value.DependabotSecurityUpdates)))
}

// writeSecretScanning は security の secret_scanning と secret_scanning_push_protection を書く。
func writeSecretScanning(b *strings.Builder, observed observation.Result) {
	b.WriteString(secretScanningSettingLine(setting.SecretScanningEnabled, observation.Convert(repositorySetting(observed, setting.SecretScanningEnabled), setting.Value.Bool)))
	b.WriteString(secretScanningSettingLine(setting.RepositoryPushProtection, observation.Convert(repositorySetting(observed, setting.RepositoryPushProtection), setting.Value.Bool)))
}

// writePrivateVulnerabilityReporting は security の private_vulnerability_reporting を書く。
func writePrivateVulnerabilityReporting(b *strings.Builder, observed observation.Result) {
	b.WriteString(publicRepositorySettingLine(setting.PrivateVulnerabilityReportingEnabled,
		observation.Convert(repositorySetting(observed, setting.PrivateVulnerabilityReportingEnabled), setting.Value.Bool)))
}

// securityUpdatesSettingLine は Dependabot security updates の行を返す。
func securityUpdatesSettingLine(o observation.SettingObservation[setting.DependabotSecurityUpdatesState]) string {
	const key = setting.DependabotSecurityUpdates
	if v, ok := o.Value(); ok {
		return keyLine("      ", key, securityUpdatesText(v))
	}
	requireUnknownValue(key, o.UnavailableReason())
	return commentedKeyLine("      ", key, unknownValueNotationText(key))
}

// unknownValueNotationText は、知らない値になる応答が一つに限られる設定 key が知らない値のときの、値の位置に示す文言を、設定の定義の表記から返す。
// 表示仕様の、返った組を示してよい場合に当たるため、unknownValueText を使わない。表記の事実を持たない設定は、返ったものを示せないため止まる。
func unknownValueNotationText(key setting.Key) string {
	n, ok := settingdef.All().UnknownValueNotationOf(key)
	if !ok {
		return invariant.Violated[string]("observationview: %s has no notation of its unknown value", key)
	}
	return "unavailable (GitHub returned " + n.Notation + ", which reco does not know)"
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

// secretScanningSettingLine は、非公開に加えて、GitHub が知らない値を返したときと値を返さなかったときも観測不能になる真偽値の設定 key の行を返す。
// 非公開以外の理由ではその行だけを YAML のコメントにし、値と非公開は publicRepositorySettingLine が扱う。
func secretScanningSettingLine(key setting.Key, o observation.SettingObservation[bool]) string {
	if _, ok := o.Value(); !ok && o.UnavailableReason() != observation.RepositoryVisibility(repository.VisibilityPrivate) {
		return commentedKeyLine("      ", key, unknownOrNotReturnedText(key, o.UnavailableReason()))
	}
	return publicRepositorySettingLine(key, o)
}

// publicRepositorySettingLine は、非公開リポジトリでは観測不能になる真偽値の設定 key の行を返す。観測不能の値は期待値として読ませないよう、YAML のコメントにする。
// 非公開以外の理由はこれらの設定に当たらず、非公開の文言で黙って示さないよう止まる。
func publicRepositorySettingLine(key setting.Key, o observation.SettingObservation[bool]) string {
	if enabled, ok := o.Value(); ok {
		return boolKeyLine("      ", key, enabled)
	}
	if reason := o.UnavailableReason(); reason != observation.RepositoryVisibility(repository.VisibilityPrivate) {
		return invariant.Violated[string]("observationview: undefined unavailable reason %v for %s", reason, key)
	}
	return commentedKeyLine("      ", key, privateRepositoryText)
}
