package configuration

import (
	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// security は security の設定を読んで desired に入れる。組み合わせの規則は 2 つの値で決まるため、すべての値の誤りを先に示す。
func (d document) security(n *yaml.Node, path string, desired *DesiredState) error {
	defaultSetupKey := setting.DefaultSetupMappingKey
	entries, err := d.mappingEntries(n, path, nil, append(declaredKeyNames(
		setting.DependabotAlerts, setting.DependabotSecurityUpdates, setting.SecretScanningEnabled, setting.RepositoryPushProtection, setting.PrivateVulnerabilityReportingEnabled),
		defaultSetupKey))
	if err != nil {
		return err
	}
	for _, field := range []struct {
		key setting.Key
		dst **bool
	}{
		{setting.DependabotAlerts, &desired.Dependabot.Alerts},
		{setting.DependabotSecurityUpdates, &desired.Dependabot.SecurityUpdates},
		{setting.SecretScanningEnabled, &desired.SecretScanning.Enabled},
		{setting.RepositoryPushProtection, &desired.SecretScanning.PushProtection},
		{setting.PrivateVulnerabilityReportingEnabled, &desired.PrivateVulnerabilityReporting.Enabled},
	} {
		name := field.key.DeclaredKeyName()
		value, ok := entries[name]
		if !ok {
			continue
		}
		v, err := d.boolValue(value, path+"."+name)
		if err != nil {
			return err
		}
		*field.dst = &v
	}
	if value, ok := entries[defaultSetupKey]; ok {
		if desired.CodeScanningDefaultSetup, err = d.codeScanningDefaultSetup(value, path+"."+defaultSetupKey); err != nil {
			return err
		}
	}
	for _, dependency := range settingdef.All().Dependencies {
		if disablesPrerequisiteOfEnabled(*desired, dependency) {
			return invalid(n, path, "%s false cannot be declared with %s true", dependency.Prerequisite.DeclaredKeyName(), dependency.Dependent.DeclaredKeyName())
		}
	}
	if value, ok := entries[defaultSetupKey]; ok && declaresSettingsUnderNotConfiguredState(*desired) {
		return invalid(value, path+"."+defaultSetupKey, "%s not-configured cannot be declared with %s, %s, or %s",
			setting.DefaultSetupState.DeclaredKeyName(), setting.DefaultSetupLanguages.DeclaredKeyName(),
			setting.DefaultSetupQuerySuite.DeclaredKeyName(), setting.DefaultSetupThreatModel.DeclaredKeyName())
	}
	return nil
}

// codeScanningDefaultSetup は、CodeQL Default setup を読む。4つのキーはどれも省略できる。空のマッピングは mappingEntries が拒否する。
// 組み合わせの規則は、security がほかの組み合わせの規則と並べて、すべての値の誤りのあとに確かめる。
func (d document) codeScanningDefaultSetup(n *yaml.Node, path string) (CodeScanningDefaultSetup, error) {
	stateKey := setting.DefaultSetupState.DeclaredKeyName()
	languagesKey := setting.DefaultSetupLanguages.DeclaredKeyName()
	querySuiteKey := setting.DefaultSetupQuerySuite.DeclaredKeyName()
	threatModelKey := setting.DefaultSetupThreatModel.DeclaredKeyName()
	entries, err := d.mappingEntries(n, path, nil, []string{stateKey, languagesKey, querySuiteKey, threatModelKey})
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	var setup CodeScanningDefaultSetup
	if value, ok := entries[stateKey]; ok {
		state, err := enumValue(d, value, path+"."+stateKey, setting.ParseCodeScanningDefaultSetupState, "configured or not-configured")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.State = &state
	}
	if value, ok := entries[languagesKey]; ok {
		if setup.Languages, err = d.languagesValue(value, path+"."+languagesKey); err != nil {
			return CodeScanningDefaultSetup{}, err
		}
	}
	if value, ok := entries[querySuiteKey]; ok {
		suite, err := enumValue(d, value, path+"."+querySuiteKey, setting.ParseCodeScanningQuerySuite, "default or extended")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.QuerySuite = &suite
	}
	if value, ok := entries[threatModelKey]; ok {
		model, err := enumValue(d, value, path+"."+threatModelKey, setting.ParseCodeScanningThreatModel, "remote or remote_and_local")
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

// declaresSettingsUnderNotConfiguredState は、state を not-configured とし、構成済みを前提とする宣言 (状態の下位の設定のどれか) もしているかを返す。
// 未構成の Default setup は下位の設定を保存せず、宣言した値を実現できないため (YAML 設定仕様の Security) 拒否する。
func declaresSettingsUnderNotConfiguredState(desired DesiredState) bool {
	state := desired.CodeScanningDefaultSetup.State
	notConfigured := state != nil && *state == setting.CodeScanningDefaultSetupNotConfigured
	return notConfigured && desired.presumesConfiguredDefaultSetup()
}

// disablesPrerequisiteOfEnabled は、設定の依存関係 d の前提の設定を false、依存する設定を有効と宣言しているかを返す。
// GitHub はこの状態を保てないため (YAML 設定仕様の Security)、どの設定の依存関係でも拒否する。
func disablesPrerequisiteOfEnabled(desired DesiredState, d settingdef.Dependency) bool {
	prerequisite, ok := desired.value(d.Prerequisite)
	if !ok || prerequisite.Bool() {
		return false
	}
	dependent, ok := desired.value(d.Dependent)
	return ok && !dependent.Equal(d.DisabledDependent)
}
