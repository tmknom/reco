package settingdef

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// UpdateEndpoint は、GitHub が更新要求を受け付ける単位である更新エンドポイント。
// リポジトリリソース (Environment、変数、Ruleset) を宛先とする更新エンドポイントはリポジトリリソースごとに別のため、その種類だけが宛先を持つ。
// 宛先を持つ種類と持たない種類を取り違えないよう、フィールドを公開せず Definitions.UpdateEndpointOf と宛先ごとのコンストラクタでだけ作る。
type UpdateEndpoint struct {
	kind     UpdateEndpointKind
	resource setting.Unit
}

// UpdateEndpointKind は、更新エンドポイントの種類。GitHub の REST API の一つの操作 (メソッドとパスの形) に当たる。
// ただし、値を本文ではなくメソッドで受ける有効化の更新エンドポイントは、PUT と DELETE で一つの種類とする。
type UpdateEndpointKind int

// ゼロ値を定義済みの更新エンドポイントと取り違えないよう 1 から始める。
const (
	// EndpointRepository は、リポジトリの PATCH。
	EndpointRepository UpdateEndpointKind = iota + 1
	// EndpointTopics は、Topics の PUT。
	EndpointTopics
	// EndpointActionsPermissions は、Actions 権限の PUT。
	EndpointActionsPermissions
	// EndpointSelectedActions は、選択方式の Actions 許可条件の PUT。
	EndpointSelectedActions
	// EndpointWorkflowPermissions は、ワークフロー権限の PUT。
	EndpointWorkflowPermissions
	// EndpointActionsAccess は、リポジトリ外のワークフローからのアクセスの PUT。
	EndpointActionsAccess
	// EndpointForkPullRequestApproval は、Fork Pull Request ワークフローの承認ポリシーの PUT。
	EndpointForkPullRequestApproval
	// EndpointPrivateForkPullRequestWorkflows は、非公開リポジトリの Fork Pull Request ワークフローの実行条件の PUT。
	EndpointPrivateForkPullRequestWorkflows
	// EndpointRetention は、保持日数の PUT。
	EndpointRetention
	// EndpointOIDCSubject は、subject のカスタマイズの PUT。
	EndpointOIDCSubject
	// EndpointDependabotAlerts は、Dependabot alerts の有効化 (PUT と DELETE)。
	EndpointDependabotAlerts
	// EndpointDependabotSecurityUpdates は、Dependabot security updates の有効化 (PUT と DELETE)。
	EndpointDependabotSecurityUpdates
	// EndpointPrivateVulnerabilityReporting は、Private vulnerability reporting の有効化 (PUT と DELETE)。
	EndpointPrivateVulnerabilityReporting
	// EndpointCodeScanningDefaultSetup は、CodeQL Default setup の PATCH。
	EndpointCodeScanningDefaultSetup
	// EndpointEnvironment は、Environment の PUT。
	EndpointEnvironment
	// EndpointEnvironmentDeletion は、Environment の DELETE。
	EndpointEnvironmentDeletion
	// EndpointDeploymentPatternAddition は、個別パターンの POST。
	EndpointDeploymentPatternAddition
	// EndpointDeploymentPatternRemoval は、個別パターンの DELETE。
	EndpointDeploymentPatternRemoval
	// EndpointRepositoryVariableCreation は、Repository Variable の POST。
	EndpointRepositoryVariableCreation
	// EndpointRepositoryVariableValueUpdate は、Repository Variable の PATCH。
	EndpointRepositoryVariableValueUpdate
	// EndpointRepositoryVariableDeletion は、Repository Variable の DELETE。
	EndpointRepositoryVariableDeletion
	// EndpointEnvironmentVariableCreation は、Environment Variable の POST。
	EndpointEnvironmentVariableCreation
	// EndpointEnvironmentVariableValueUpdate は、Environment Variable の PATCH。
	EndpointEnvironmentVariableValueUpdate
	// EndpointEnvironmentVariableDeletion は、Environment Variable の DELETE。
	EndpointEnvironmentVariableDeletion
	// EndpointRulesetCreation は、Ruleset の POST。
	EndpointRulesetCreation
	// EndpointRulesetValueUpdate は、Ruleset の PUT。
	EndpointRulesetValueUpdate
	// EndpointRulesetDeletion は、Ruleset の DELETE。
	EndpointRulesetDeletion
)

// EnvironmentEndpoint は、宣言の名前 name の Environment を作り、そのデプロイ元制限の方式と保護設定を受け付ける更新エンドポイント (Environment の PUT) を返す。
func EnvironmentEndpoint(name setting.EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointEnvironment, resource: setting.EnvironmentUnit(name)}
}

// EnvironmentDeletionEndpoint は、名前 name の Environment を削除する更新エンドポイントを返す。
func EnvironmentDeletionEndpoint(name setting.EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointEnvironmentDeletion, resource: setting.EnvironmentUnit(name)}
}

// DeploymentPatternAdditionEndpoint は、名前 name の Environment に個別パターンを加える更新エンドポイントを返す。
func DeploymentPatternAdditionEndpoint(name setting.EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointDeploymentPatternAddition, resource: setting.EnvironmentUnit(name)}
}

// DeploymentPatternRemovalEndpoint は、名前 name の Environment から個別パターンを取り除く更新エンドポイントを返す。
func DeploymentPatternRemovalEndpoint(name setting.EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointDeploymentPatternRemoval, resource: setting.EnvironmentUnit(name)}
}

// VariableCreationEndpoint は、変数 variable を作る更新エンドポイントを返す。Repository Variable か Environment Variable かは variable の形で決まる。
func VariableCreationEndpoint(variable setting.Unit) UpdateEndpoint {
	return variableEndpoint(variable, EndpointRepositoryVariableCreation, EndpointEnvironmentVariableCreation)
}

// VariableValueUpdateEndpoint は、変数 variable の値を変える更新エンドポイントを返す。Repository Variable か Environment Variable かは variable の形で決まる。
func VariableValueUpdateEndpoint(variable setting.Unit) UpdateEndpoint {
	return variableEndpoint(variable, EndpointRepositoryVariableValueUpdate, EndpointEnvironmentVariableValueUpdate)
}

// VariableDeletionEndpoint は、変数 variable を削除する更新エンドポイントを返す。Repository Variable か Environment Variable かは variable の形で決まる。
func VariableDeletionEndpoint(variable setting.Unit) UpdateEndpoint {
	return variableEndpoint(variable, EndpointRepositoryVariableDeletion, EndpointEnvironmentVariableDeletion)
}

// RulesetCreationEndpoint は、名前 name の Ruleset を作る更新エンドポイントを返す。
func RulesetCreationEndpoint(name setting.RulesetName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointRulesetCreation, resource: setting.RulesetUnit(name)}
}

// RulesetValueUpdateEndpoint は、名前 name の Ruleset の値を変える更新エンドポイントを返す。
func RulesetValueUpdateEndpoint(name setting.RulesetName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointRulesetValueUpdate, resource: setting.RulesetUnit(name)}
}

// RulesetDeletionEndpoint は、名前 name の Ruleset を削除する更新エンドポイントを返す。
func RulesetDeletionEndpoint(name setting.RulesetName) UpdateEndpoint {
	return UpdateEndpoint{kind: EndpointRulesetDeletion, resource: setting.RulesetUnit(name)}
}

// Kind は、更新エンドポイントの種類を返す。種類から要求の形を決めるのは GitHub 連携だけで、ほかの package は契約を引いて判断する。
func (e UpdateEndpoint) Kind() UpdateEndpointKind {
	return e.kind
}

// Resource は、宛先のリポジトリリソースの管理の単位と真を返す。リポジトリ設定の更新エンドポイントなら偽を返す。
func (e UpdateEndpoint) Resource() (setting.Unit, bool) {
	return e.resource, e.resource != setting.Unit{}
}

// Same は、e と other が同じ更新エンドポイントかを返す。宛先は、リポジトリリソースの同一性と同じく管理の単位の Same で比べる。
func (e UpdateEndpoint) Same(other UpdateEndpoint) bool {
	return e.kind == other.kind && e.resource.Same(other.resource)
}

// unitOf は、e の宛先で、形 key の管理の単位を返す。
func (e UpdateEndpoint) unitOf(key setting.Key) setting.Unit {
	if resource, ok := e.Resource(); ok && key == resource.Key() {
		return resource
	}
	if key.HasEnvironmentName() {
		return setting.EnvironmentSettingUnit(key, e.resource.Environment())
	}
	return setting.RepositorySettingUnit(key)
}

// variableEndpoint は、変数 variable の形に応じて、Repository Variable なら repository、Environment Variable なら environment の種類の更新エンドポイントを返す。
func variableEndpoint(variable setting.Unit, repository, environment UpdateEndpointKind) UpdateEndpoint {
	if variable.Key() == setting.RepositoryVariable {
		return UpdateEndpoint{kind: repository, resource: variable}
	}
	if variable.Key() == setting.EnvironmentVariable {
		return UpdateEndpoint{kind: environment, resource: variable}
	}
	return invariant.Violated[UpdateEndpoint]("settingdef: %s is not a variable", variable)
}
