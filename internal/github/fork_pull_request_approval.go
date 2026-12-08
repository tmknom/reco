package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// forkPullRequestApproval は Fork Pull Request ワークフローの承認のうち、reco が観測する設定である。
type forkPullRequestApproval struct {
	ApprovalPolicy observation.SettingObservation[setting.ForkPullRequestApprovalPolicy]
}

// recordSettings は、Fork Pull Request ワークフローの承認の観測結果を b に渡す。
func (a forkPullRequestApproval) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.ForkPullRequestApproval, observation.Convert(a.ApprovalPolicy, setting.ForkPullRequestApprovalPolicyValue))
}

// observeForkPullRequestApproval は、公開範囲が取得条件に当たれば要求を送らずに観測不能とし、当たらなければ承認ポリシーを読み取る。
// 公開と観測したあとの失敗は、二つの要求のあいだに公開範囲が変わった可能性があっても、422 を含めて観測不能にせず error として返す。
func (c *Client) observeForkPullRequestApproval(ctx context.Context, reference repository.Reference, private bool) (forkPullRequestApproval, error) {
	if reason, unavailable := observation.UnavailableForVisibility(setting.ForkPullRequestApproval, private); unavailable {
		return forkPullRequestApproval{ApprovalPolicy: observation.Unavailable[setting.ForkPullRequestApprovalPolicy](reason)}, nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.forkPullRequestApprovalURL(reference), nil, http.StatusOK)
	if err != nil {
		return forkPullRequestApproval{}, err
	}
	policy, err := decodeForkPullRequestApproval(body)
	if err != nil {
		return forkPullRequestApproval{}, err
	}
	return forkPullRequestApproval{ApprovalPolicy: policy}, nil
}

// forkPullRequestApprovalPayload は欠落と null を検出するため、フィールドをポインタで受ける。
type forkPullRequestApprovalPayload struct {
	ApprovalPolicy *string `json:"approval_policy"`
}

// decodeForkPullRequestApproval は承認ポリシーの応答本文を観測結果に変換する。
// approval_policy は GitHub が値を足し得る列挙として読み、知らない値なら観測不能にする。
func decodeForkPullRequestApproval(data []byte) (observation.SettingObservation[setting.ForkPullRequestApprovalPolicy], error) {
	p, fields, err := decodePayload[forkPullRequestApprovalPayload](data)
	if err != nil {
		return observation.SettingObservation[setting.ForkPullRequestApprovalPolicy]{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("approval_policy", p.ApprovalPolicy)); err != nil {
		return observation.SettingObservation[setting.ForkPullRequestApprovalPolicy]{}, err
	}
	return observation.OfEnum(*p.ApprovalPolicy, setting.ParseForkPullRequestApprovalPolicy), nil
}
