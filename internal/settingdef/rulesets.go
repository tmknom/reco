package settingdef

import "github.com/tmknom/reco/internal/setting"

// rulesets は、Rulesets の設定の事実を返す。
func rulesets() Definitions {
	return Definitions{
		// GitHub は、存在しない Environment へのデプロイを求める Ruleset の作成と更新を拒否する。reco は宣言されていない Environment を作らない。
		// Rulesets の設計の適用可能性と副作用。GitHub Rules API 仕様で、実際の動作で確かめた
		References: []Reference{ReferenceToEnvironments(setting.RulesetResource, func(v setting.Value) []string { return v.Ruleset().RequiredDeploymentEnvironments() })},
	}
}
