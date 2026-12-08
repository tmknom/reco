package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/settingdef"
)

// updateRequest は、一つの更新要求の形。I/O を持たず、Update が一度だけ送る。
type updateRequest struct {
	// description は、失敗と成否不明の error に添える操作の文言。
	description    string
	method         string
	url            *url.URL
	body           []byte
	normalStatuses []int
	// decode は、正常応答の本文が更新の契約に適合するかを確かめる。nil なら本文を解釈しない。
	decode func(data []byte) error
	// seeOther は、303 の応答の原因。空でなければ、303 を classifyFailure の案内ではなくこの原因で示す。
	seeOther string
}

// Update は、reference のリポジトリの更新エンドポイント endpoint へ、送る値 values を求める更新要求を一度だけ送る。再送はしない。
// 要求の形 (メソッド、パス、本文、正常応答) は更新エンドポイントの種類と送る値で決まり、送る項目は送る値にあるものだけで、ほかは省略したフィールドの保持に依拠する。
// destination は、更新エンドポイントからは決まらない宛先の材料で、Environment の綴りと取り除く個別パターンの ID、Ruleset の ID を引く。
// 送る値が更新エンドポイントの契約に合わないか、宛先の材料が足りなければ、要求を送る前に止まる。
// error が nil になるのは UpdateSucceeded のときだけで、呼び出し側は error から結果を導かない。
func (c *Client) Update(ctx context.Context, reference repository.Reference, endpoint settingdef.UpdateEndpoint, values []settingdef.SentValue, destination UpdateDestination) (UpdateOutcome, error) {
	request := c.updateRequestOf(reference, endpoint, values, destination)
	status, data, err := c.sendWithBodyLimit(ctx, request.method, request.url, request.body, request.normalStatuses, maxResponseBytes)
	if err == nil && request.decode != nil {
		err = request.decode(data)
	}
	if status == http.StatusSeeOther && request.seeOther != "" {
		// classifyFailure のリポジトリの名前の変更の案内は、この応答の原因と異なり、利用者を誤らせる
		err = fmt.Errorf("%w (HTTP %d): %s", observation.ErrRedirect, status, request.seeOther)
	}
	return describeUpdateOutcome(request.description, reference, status, err)
}

// updateRequestOf は、reference のリポジトリの更新エンドポイント endpoint へ送る値 values を求める更新要求の形を返す。
// 送る値が更新エンドポイントの契約に合うことを、承認の前の検査と同じ判定で確かめてから、種類ごとの形を作る。
func (c *Client) updateRequestOf(reference repository.Reference, endpoint settingdef.UpdateEndpoint, values []settingdef.SentValue, destination UpdateDestination) updateRequest {
	settingdef.All().CheckSentValues(endpoint, values)
	return c.requestOfKind(reference, endpoint, values, destination)
}

// requestOfKind は、契約に合うと確かめた送る値 values を、更新エンドポイント endpoint の種類ごとの要求の形にする。
// 更新エンドポイントの種類から要求の形を決めるのは GitHub 連携だけで、種類の足し忘れは網羅の switch で検出する。
func (c *Client) requestOfKind(reference repository.Reference, endpoint settingdef.UpdateEndpoint, values []settingdef.SentValue, destination UpdateDestination) updateRequest {
	resource, _ := endpoint.Resource()
	switch endpoint.Kind() {
	case settingdef.EndpointRepository:
		return c.repositoryUpdate(reference, values)
	case settingdef.EndpointTopics:
		return c.topicsUpdate(reference, values[0])
	case settingdef.EndpointActionsPermissions:
		return c.actionsPermissionsUpdate(reference, values)
	case settingdef.EndpointSelectedActions:
		return c.selectedActionsUpdate(reference, values[0])
	case settingdef.EndpointWorkflowPermissions:
		return c.workflowPermissionsUpdate(reference, values)
	case settingdef.EndpointActionsAccess:
		return c.actionsAccessUpdate(reference, values[0])
	case settingdef.EndpointForkPullRequestApproval:
		return c.forkPullRequestApprovalUpdate(reference, values[0])
	case settingdef.EndpointPrivateForkPullRequestWorkflows:
		return c.privateForkPullRequestWorkflowsUpdate(reference, values[0])
	case settingdef.EndpointRetention:
		return c.retentionUpdate(reference, values[0])
	case settingdef.EndpointOIDCSubject:
		return c.oidcSubjectUpdate(reference, values[0])
	case settingdef.EndpointDependabotAlerts:
		return c.dependabotAlertsUpdate(reference, values[0])
	case settingdef.EndpointDependabotSecurityUpdates:
		return c.dependabotSecurityUpdatesUpdate(reference, values[0])
	case settingdef.EndpointPrivateVulnerabilityReporting:
		return c.privateVulnerabilityReportingUpdate(reference, values[0])
	case settingdef.EndpointCodeScanningDefaultSetup:
		return c.codeScanningDefaultSetupUpdate(reference, values)
	case settingdef.EndpointEnvironment:
		return c.environmentUpdate(reference, destination.environment(resource.Environment()), values)
	case settingdef.EndpointEnvironmentDeletion:
		return c.environmentDeletion(reference, destination.environment(resource.Environment()))
	case settingdef.EndpointDeploymentPatternAddition:
		return c.deploymentPatternAddition(reference, destination.environment(resource.Environment()), values[0])
	case settingdef.EndpointDeploymentPatternRemoval:
		return c.deploymentPatternRemoval(reference, resource.Environment(), destination, values[0])
	case settingdef.EndpointRepositoryVariableCreation:
		return c.repositoryVariableCreation(reference, resource, values[0])
	case settingdef.EndpointRepositoryVariableValueUpdate:
		return c.repositoryVariableValueUpdate(reference, resource, values[0])
	case settingdef.EndpointRepositoryVariableDeletion:
		return c.repositoryVariableDeletion(reference, resource)
	case settingdef.EndpointEnvironmentVariableCreation:
		return c.environmentVariableCreation(reference, destination.environment(resource.Environment()), resource, values[0])
	case settingdef.EndpointEnvironmentVariableValueUpdate:
		return c.environmentVariableValueUpdate(reference, destination.environment(resource.Environment()), resource, values[0])
	case settingdef.EndpointEnvironmentVariableDeletion:
		return c.environmentVariableDeletion(reference, destination.environment(resource.Environment()), resource)
	case settingdef.EndpointRulesetCreation:
		return c.rulesetCreation(reference, resource, values[0])
	case settingdef.EndpointRulesetValueUpdate:
		return c.rulesetValueUpdate(reference, destination.ruleset(resource.Ruleset()), resource, values[0])
	case settingdef.EndpointRulesetDeletion:
		return c.rulesetDeletion(reference, destination.ruleset(resource.Ruleset()), resource)
	}
	return invariant.UnhandledCase[updateRequest](endpoint.Kind())
}
