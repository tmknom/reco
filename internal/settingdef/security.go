package settingdef

import "github.com/tmknom/reco/internal/setting"

// security は、Security の設定の事実を返す。
func security() Definitions {
	enabled := setting.BoolValue(true)
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	prerequisites := []UpdatePrerequisite{
		// GitHub は、Dependabot alerts が無効のあいだ、Dependabot security updates の更新を向きによらず 422 で拒否する。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		RejectedWithout(setting.DependabotSecurityUpdates, setting.DependabotAlerts, RequiresValue(enabled)),
		// GitHub は、Secret scanning が無効のあいだ、push protection を有効にする更新に 200 を返して値を変えない。無効にする向きは確かめていない。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled).OnlyWhenDesired(enabled),
	}
	// GitHub は、未構成のリポジトリへの3設定だけの更新を 422 で拒否し、何も変えない。
	// Security の設計の適用可能性と副作用。GitHub Code scanning API 仕様で、実際の動作で確かめた
	for _, key := range setting.DefaultSetupSettingsUnderState() {
		prerequisites = append(prerequisites, RejectedWithout(key, setting.DefaultSetupState, RequiresValue(configured)))
	}
	return Definitions{
		// 前提の設定を無効にすると、GitHub が依存する設定も無効にする。並びは YAML 設定仕様の表の並び。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		Dependencies: []Dependency{
			{Prerequisite: setting.DependabotAlerts, Dependent: setting.DependabotSecurityUpdates, DisabledDependent: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)},
			{Prerequisite: setting.SecretScanningEnabled, Dependent: setting.RepositoryPushProtection, DisabledDependent: setting.BoolValue(false)},
		},
		UpdatePrerequisites: prerequisites,
		// GitHub は、構成の処理中の別の構成を 409 で拒否するため、Default setup の変更予定を一つの要求で送る。
		// Security の設計の論理的な設定変更と更新操作。GitHub Code scanning API 仕様で、実際の動作で確かめた
		ChangeGroupings: []ChangeGrouping{{
			Grouping: DefaultSetupGrouping, Requests: GroupedInOneRequest,
			Members: []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel},
		}},
	}
}
