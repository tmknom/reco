package settingdef

import (
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// rulesets は、Rulesets の設定の事実を返す。
func rulesets() Definitions {
	return Definitions{
		// GitHub は、存在しない Environment へのデプロイを求める Ruleset の作成と更新を拒否する。reco は宣言されていない Environment を作らない。
		// GitHub は Environment を消しても Ruleset に名前を残すため、Ruleset が名前を持ち続ける Environment の削除に注記を添える。
		// Rulesets の設計と Environments の設計の適用可能性と副作用。GitHub Rules API 仕様で、実際の動作で確かめた
		References: []Reference{ReferenceToEnvironments(
			setting.RulesetResource,
			func(v setting.Value) []string { return v.Ruleset().RequiredDeploymentEnvironments() },
			NoteEnvironmentStillRequiredByRulesets,
		)},
		// GitHub Free の非公開リポジトリでは Ruleset の一覧と作成が 403 を返す。利用できる非公開リポジトリを確かめるまで、reco は非公開を一律に観測しない。
		// Rulesets の設計の取得条件による観測不能、適用可能性と副作用。GitHub Rules API 仕様で、実際の動作で確かめた
		VisibilityRetrievals: []RetrievalInVisibility{{Setting: setting.RulesetResource, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco}},
		// 作成 (POST)、値の変更 (PUT)、削除 (DELETE) のどれでも、reco が観測するのは宛先の Ruleset だけで、削除はほかの Ruleset を変えない。
		// 削除の DELETE は、ID の Ruleset を削除する。
		// Rulesets の設計の更新方式。GitHub Rules API 仕様で、実際の動作で確かめた
		UpdateEndpointContracts: []UpdateEndpointContract{
			resourceContract(EndpointRulesetCreation, setting.RulesetResource),
			resourceContract(EndpointRulesetValueUpdate, setting.RulesetResource),
			resourceDeletionContract(EndpointRulesetDeletion, setting.RulesetResource),
		},
	}
}
