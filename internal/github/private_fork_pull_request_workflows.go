package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// privateForkPullRequestWorkflows は非公開リポジトリの Fork Pull Request ワークフローのうち、reco が観測する設定である。
type privateForkPullRequestWorkflows struct {
	Conditions observation.SettingObservation[setting.PrivateForkPullRequestWorkflowConditions]
}

// recordSettings は、非公開リポジトリの Fork Pull Request ワークフローの実行条件の観測結果を b に渡す。
func (w privateForkPullRequestWorkflows) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.PrivateForkPullRequestWorkflows, observation.Convert(w.Conditions, setting.PrivateForkPullRequestWorkflowConditionsValue))
}

// observePrivateForkPullRequestWorkflows は、公開範囲が取得条件に当たれば要求を送らずに観測不能とし、当たらなければ実行条件を読み取る。
// 非公開と観測したあとの失敗は、二つの要求のあいだに公開範囲が変わった可能性があっても、422 を含めて観測不能にせず error として返す。
func (c *Client) observePrivateForkPullRequestWorkflows(ctx context.Context, reference repository.Reference, private bool) (privateForkPullRequestWorkflows, error) {
	if reason, unavailable := observation.UnavailableForVisibility(setting.PrivateForkPullRequestWorkflows, private); unavailable {
		return privateForkPullRequestWorkflows{Conditions: observation.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](reason)}, nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.privateForkPullRequestWorkflowsURL(reference), nil, http.StatusOK)
	if err != nil {
		return privateForkPullRequestWorkflows{}, err
	}
	conditions, err := decodePrivateForkPullRequestWorkflows(body)
	if err != nil {
		return privateForkPullRequestWorkflows{}, err
	}
	return privateForkPullRequestWorkflows{Conditions: observation.Observed(conditions)}, nil
}

// privateForkPullRequestWorkflowsPayload は欠落と null を検出するため、フィールドをポインタで受ける。
type privateForkPullRequestWorkflowsPayload struct {
	RunWorkflowsFromForkPullRequests           *bool `json:"run_workflows_from_fork_pull_requests"`
	SendWriteTokensToWorkflows                 *bool `json:"send_write_tokens_to_workflows"`
	SendSecretsAndVariables                    *bool `json:"send_secrets_and_variables"`
	RequireApprovalForForkPullRequestWorkflows *bool `json:"require_approval_for_fork_pr_workflows"`
}

// decodePrivateForkPullRequestWorkflows は実行条件の応答本文を観測値に変換する。
// 4項目は一つでも欠ければ、既定値で補わず契約外の応答とする。
// run_workflows_from_fork_pull_requests が false のときにほかの3項目が false で返る関係は、取得契約にせず、返った値をそのまま持つ。
func decodePrivateForkPullRequestWorkflows(data []byte) (setting.PrivateForkPullRequestWorkflowConditions, error) {
	p, fields, err := decodePayload[privateForkPullRequestWorkflowsPayload](data)
	if err != nil {
		return setting.PrivateForkPullRequestWorkflowConditions{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "",
		required("run_workflows_from_fork_pull_requests", p.RunWorkflowsFromForkPullRequests),
		required("send_write_tokens_to_workflows", p.SendWriteTokensToWorkflows),
		required("send_secrets_and_variables", p.SendSecretsAndVariables),
		required("require_approval_for_fork_pr_workflows", p.RequireApprovalForForkPullRequestWorkflows),
	); err != nil {
		return setting.PrivateForkPullRequestWorkflowConditions{}, err
	}
	return setting.PrivateForkPullRequestWorkflowConditions{
		RunWorkflowsFromForkPullRequests:           *p.RunWorkflowsFromForkPullRequests,
		SendWriteTokensToWorkflows:                 *p.SendWriteTokensToWorkflows,
		SendSecretsAndVariables:                    *p.SendSecretsAndVariables,
		RequireApprovalForForkPullRequestWorkflows: *p.RequireApprovalForForkPullRequestWorkflows,
	}, nil
}
