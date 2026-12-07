package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

func (c *Client) observeWorkflowPermissions(ctx context.Context, reference repository.Reference) (observation.WorkflowPermissions, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.workflowPermissionsURL(reference), nil, http.StatusOK)
	if err != nil {
		return observation.WorkflowPermissions{}, err
	}
	return decodeWorkflowPermissions(body)
}

// workflowPermissionsPayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type workflowPermissionsPayload struct {
	DefaultWorkflowPermissions   *string `json:"default_workflow_permissions"`
	CanApprovePullRequestReviews *bool   `json:"can_approve_pull_request_reviews"`
}

// decodeWorkflowPermissions は Workflow permissions の応答本文を観測結果に変換する。
// default_workflow_permissions は GitHub が値を足し得る列挙として読み、知らない値ならその設定だけを観測不能にする。
func decodeWorkflowPermissions(data []byte) (observation.WorkflowPermissions, error) {
	p, fields, err := decodePayload[workflowPermissionsPayload](data)
	if err != nil {
		return observation.WorkflowPermissions{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "",
		required("default_workflow_permissions", p.DefaultWorkflowPermissions),
		required("can_approve_pull_request_reviews", p.CanApprovePullRequestReviews),
	); err != nil {
		return observation.WorkflowPermissions{}, err
	}
	return observation.WorkflowPermissions{
		DefaultWorkflowPermissions:   observation.OfEnum(*p.DefaultWorkflowPermissions, setting.ParsePermissionLevel),
		CanApprovePullRequestReviews: *p.CanApprovePullRequestReviews,
	}, nil
}
