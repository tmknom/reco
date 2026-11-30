package configuration

import (
	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/setting"
)

// security は security の設定を読んで desired に入れる。組み合わせの規則は 2 つの値で決まるため、すべての値の誤りを先に示す。
func (d document) security(n *yaml.Node, path string, desired *DesiredState) error {
	entries, err := d.mappingEntries(n, path, nil, []string{"dependabot_alerts", "dependabot_security_updates", "secret_scanning", "secret_scanning_push_protection", "private_vulnerability_reporting", "code_scanning_default_setup"})
	if err != nil {
		return err
	}
	for _, field := range []struct {
		key string
		dst **bool
	}{
		{"dependabot_alerts", &desired.Dependabot.Alerts},
		{"dependabot_security_updates", &desired.Dependabot.SecurityUpdates},
		{"secret_scanning", &desired.SecretScanning.Enabled},
		{"secret_scanning_push_protection", &desired.SecretScanning.PushProtection},
		{"private_vulnerability_reporting", &desired.PrivateVulnerabilityReporting.Enabled},
	} {
		value, ok := entries[field.key]
		if !ok {
			continue
		}
		v, err := d.boolValue(value, path+"."+field.key)
		if err != nil {
			return err
		}
		*field.dst = &v
	}
	if value, ok := entries["code_scanning_default_setup"]; ok {
		if desired.CodeScanningDefaultSetup, err = d.codeScanningDefaultSetup(value, path+".code_scanning_default_setup"); err != nil {
			return err
		}
	}
	for _, dependency := range setting.Dependencies() {
		if disablesPrerequisiteOfEnabled(*desired, dependency) {
			return invalid(n, path, "%s false cannot be declared with %s true", dependency.Prerequisite.DeclaredKeyName(), dependency.Dependent.DeclaredKeyName())
		}
	}
	if value, ok := entries["code_scanning_default_setup"]; ok && declaresSettingsUnderNotConfiguredState(desired.CodeScanningDefaultSetup) {
		return invalid(value, path+".code_scanning_default_setup", "state not-configured cannot be declared with languages, query_suite, or threat_model")
	}
	return nil
}

// codeScanningDefaultSetup は、CodeQL Default setup を読む。4つのキーはどれも省略できる。空のマッピングは mappingEntries が拒否する。
// 組み合わせの規則は、security がほかの組み合わせの規則と並べて、すべての値の誤りのあとに確かめる。
func (d document) codeScanningDefaultSetup(n *yaml.Node, path string) (CodeScanningDefaultSetup, error) {
	entries, err := d.mappingEntries(n, path, nil, []string{"state", "languages", "query_suite", "threat_model"})
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	var setup CodeScanningDefaultSetup
	if value, ok := entries["state"]; ok {
		state, err := enumValue(d, value, path+".state", setting.ParseCodeScanningDefaultSetupState, "configured or not-configured")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.State = &state
	}
	if value, ok := entries["languages"]; ok {
		if setup.Languages, err = d.languagesValue(value, path+".languages"); err != nil {
			return CodeScanningDefaultSetup{}, err
		}
	}
	if value, ok := entries["query_suite"]; ok {
		suite, err := enumValue(d, value, path+".query_suite", setting.ParseCodeScanningQuerySuite, "default or extended")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.QuerySuite = &suite
	}
	if value, ok := entries["threat_model"]; ok {
		model, err := enumValue(d, value, path+".threat_model", setting.ParseCodeScanningThreatModel, "remote or remote_and_local")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.ThreatModel = &model
	}
	return setup, nil
}

// languagesValue は、CodeQL Default setup が解析する言語を宣言の順のまま返す。要素の規則は patterns_allowed と同じである。
// 言語の名前は検証せず、GitHub が受け付けない名前は GitHub の拒否に委ねる。
// 空の一覧は、構成の検証の実行中に GitHub が返す空の一覧と区別できず完了を確かめられないため拒否する (YAML 設定仕様の Security)。
// 空の一覧は要素の誤りを持たないため、要素の誤りのあとに確かめても示す誤りは変わらない。
func (d document) languagesValue(n *yaml.Node, path string) ([]string, error) {
	languages, err := d.uniqueStrings(n, path, "language", func(*yaml.Node, string, string) error { return nil })
	if err != nil {
		return nil, err
	}
	if len(languages) == 0 {
		return nil, invalid(n, path, "must not be empty")
	}
	return languages, nil
}

// declaresSettingsUnderNotConfiguredState は、state を not-configured とし、状態の下位の設定 (解析する言語、Query suite、Threat model) のどれかを宣言しているかを返す。
// 未構成の Default setup は3設定を保存せず、宣言した値を実現できないため (YAML 設定仕様の Security) 拒否する。
func declaresSettingsUnderNotConfiguredState(setup CodeScanningDefaultSetup) bool {
	notConfigured := setup.State != nil && *setup.State == setting.CodeScanningDefaultSetupNotConfigured
	return notConfigured && (setup.Languages != nil || setup.QuerySuite != nil || setup.ThreatModel != nil)
}

// disablesPrerequisiteOfEnabled は、設定の依存関係 d の前提の設定を false、依存する設定を有効と宣言しているかを返す。
// GitHub はこの状態を保てないため (YAML 設定仕様の Security)、どの設定の依存関係でも拒否する。
func disablesPrerequisiteOfEnabled(desired DesiredState, d setting.Dependency) bool {
	prerequisite, ok := desired.value(d.Prerequisite)
	if !ok || prerequisite.Bool() {
		return false
	}
	dependent, ok := desired.value(d.Dependent)
	return ok && !dependent.Equal(d.DisabledDependent)
}
