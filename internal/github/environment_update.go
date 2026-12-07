package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// CreateEnvironment は、reference のリポジトリに宛先 d の Environment を作る PUT を、本文なしで一度だけ送る。再送はしない。
// 同じ名前の Environment が存在すれば、この要求は何も変えずに成功を応答する。
func (c *Client) CreateEnvironment(ctx context.Context, reference repository.Reference, d EnvironmentDestination) (UpdateOutcome, error) {
	return c.putEnvironment(ctx, "create environment", reference, d, nil)
}

// CreateEnvironmentWithDeploymentBranchPolicy は、reference のリポジトリに、デプロイ元制限の方式が mode の宛先 d の Environment を作る PUT を一度だけ送る。再送はしない。
// 要求は UpdateEnvironmentDeploymentBranchPolicy と同じだが、失敗を作成として示すために分ける。利用者が承認したのは作成で、方式の変更ではないため。
// 本文の組み方は UpdateEnvironmentDeploymentBranchPolicy と同じである。
func (c *Client) CreateEnvironmentWithDeploymentBranchPolicy(ctx context.Context, reference repository.Reference, d EnvironmentDestination, mode setting.DeploymentBranchPolicyMode) (UpdateOutcome, error) {
	return c.putEnvironment(ctx, "create environment with deployment branch policy", reference, d, encodeDeploymentBranchPolicyMode(mode))
}

// UpdateEnvironmentDeploymentBranchPolicy は、reference のリポジトリの宛先 d の Environment のデプロイ元制限の方式を mode にする PUT を一度だけ送る。再送はしない。
// d の Environment が存在しなければ、この要求は方式が mode の Environment を作る。作成として送るときは CreateEnvironmentWithDeploymentBranchPolicy を使う。
// 本文は deployment_branch_policy だけで、保護設定を併送しない。
// selected は方式だけを送り、個別パターンは登録しない。登録は AddDeploymentPattern で一つずつ送る。
func (c *Client) UpdateEnvironmentDeploymentBranchPolicy(ctx context.Context, reference repository.Reference, d EnvironmentDestination, mode setting.DeploymentBranchPolicyMode) (UpdateOutcome, error) {
	return c.putEnvironment(ctx, "set deployment branch policy of environment", reference, d, encodeDeploymentBranchPolicyMode(mode))
}

// UpdateEnvironmentReviewerSet は、reference のリポジトリの宛先 d の Environment の担当者を reviewers にする PUT を一度だけ送る。再送はしない。
// 本文は reviewers だけで、ほかの保護設定とデプロイ元制限を併送しない。GitHub は本文にない設定を保つ。
// 空の集合は、担当者をすべて外す。担当者のいない保護ルールは宣言できない値で、空の集合として送ると保護ルールを外す要求になるため止まる。
func (c *Client) UpdateEnvironmentReviewerSet(ctx context.Context, reference repository.Reference, d EnvironmentDestination, reviewers setting.ReviewerSet) (UpdateOutcome, error) {
	if reviewers.IsRuleWithoutReviewers() {
		return invariant.Violated[UpdateOutcome]("github: cannot send a rule without reviewers as the reviewers of environment %q", d.name), nil
	}
	return c.putEnvironment(ctx, "set required reviewers of environment", reference, d, encodeReviewerSet(reviewers))
}

// UpdateEnvironmentPreventSelfReview は、reference のリポジトリの宛先 d の Environment の自己承認の禁止を prevent にする PUT を一度だけ送る。再送はしない。
// 本文は prevent_self_review だけで、ほかの保護設定とデプロイ元制限を併送しない。prevent_self_review だけの PUT が、ほかの保護設定、方式、個別パターンを保つことを実際の動作で確かめている。
// false も省略せずに送る。省略すると本文が空になり、禁止を解く要求にならないため。
func (c *Client) UpdateEnvironmentPreventSelfReview(ctx context.Context, reference repository.Reference, d EnvironmentDestination, prevent bool) (UpdateOutcome, error) {
	body := mustMarshalJSON(struct {
		PreventSelfReview bool `json:"prevent_self_review"`
	}{prevent})
	return c.putEnvironment(ctx, "set prevent_self_review of environment", reference, d, body)
}

// UpdateEnvironmentWaitTimer は、reference のリポジトリの宛先 d の Environment のデプロイの待機時間を minutes 分にする PUT を一度だけ送る。再送はしない。
// 本文は wait_timer だけで、ほかの保護設定とデプロイ元制限を併送しない。wait_timer だけの PUT が、ほかの保護設定、方式、個別パターンを保つことを実際の動作で確かめている。
// 0 も省略せずに送る。GitHub は 0 を保存せず、待機時間の保護ルールをなくすため。
func (c *Client) UpdateEnvironmentWaitTimer(ctx context.Context, reference repository.Reference, d EnvironmentDestination, minutes int) (UpdateOutcome, error) {
	body := mustMarshalJSON(struct {
		WaitTimer int `json:"wait_timer"`
	}{minutes})
	return c.putEnvironment(ctx, "set wait_timer of environment", reference, d, body)
}

// UpdateEnvironmentAdminBypass は、reference のリポジトリの宛先 d の Environment の管理者による迂回を allowed にする PUT を一度だけ送る。再送はしない。
// 本文は can_admins_bypass だけで、ほかの保護設定とデプロイ元制限を併送しない。can_admins_bypass だけの PUT が、ほかの保護設定、方式、個別パターンを保つことを実際の動作で確かめている。
// false も省略せずに送る。省略すると本文が空になり、迂回を禁止する要求にならないため。
func (c *Client) UpdateEnvironmentAdminBypass(ctx context.Context, reference repository.Reference, d EnvironmentDestination, allowed bool) (UpdateOutcome, error) {
	body := mustMarshalJSON(struct {
		CanAdminsBypass bool `json:"can_admins_bypass"`
	}{allowed})
	return c.putEnvironment(ctx, "set can_admins_bypass of environment", reference, d, body)
}

// AddDeploymentPattern は、reference のリポジトリの宛先 d の Environment に、個別パターン pattern を加える POST を一度だけ送る。再送はしない。
// 応答の扱いはアーキテクチャ設計の HTTP 通信とリダイレクトの信頼境界と、Environments の設計の更新方式に従う。
func (c *Client) AddDeploymentPattern(ctx context.Context, reference repository.Reference, d EnvironmentDestination, pattern setting.DeploymentPattern) (UpdateOutcome, error) {
	u := deploymentBranchPoliciesURL(c.destinationURL(reference, d))
	status, data, err := c.send(ctx, http.MethodPost, u, encodeDeploymentPattern(pattern), http.StatusOK)
	if err == nil {
		// 応答の type が知らない値でも取得契約に適合し、更新は成功とする。加えた値は更新後の観測で確かめる
		_, err = decodeDeploymentPattern(data)
	}
	if status == http.StatusSeeOther {
		// classifyFailure のリポジトリの名前の変更の案内は、この応答の原因と異なり、利用者を誤らせる
		err = fmt.Errorf("%w (HTTP %d): GitHub returns this when the pattern already exists", observation.ErrRedirect, status)
	}
	return describeUpdateOutcome(fmt.Sprintf("add deployment pattern %s %q to environment %q", pattern.Type, pattern.Name, d.name), reference, status, err)
}

// RemoveDeploymentPattern は、reference のリポジトリの宛先 d の Environment から、ID が id の個別パターン pattern を取り除く DELETE を、本文なしで一度だけ送る。再送はしない。
// pattern は error で取り除く要素を示すためだけに使う。ID だけでは、どの種類と名前の要素かが分からないため。
func (c *Client) RemoveDeploymentPattern(ctx context.Context, reference repository.Reference, d EnvironmentDestination, pattern setting.DeploymentPattern, id observation.DeploymentPatternID) (UpdateOutcome, error) {
	u := deploymentBranchPolicyURL(c.destinationURL(reference, d), id)
	status, _, err := c.send(ctx, http.MethodDelete, u, nil, http.StatusNoContent)
	return describeUpdateOutcome(fmt.Sprintf("remove deployment pattern %s %q (id %d) from environment %q", pattern.Type, pattern.Name, id, d.name), reference, status, err)
}

// DeleteEnvironment は、reference のリポジトリの宛先 d の Environment を削除する DELETE を、本文なしで一度だけ送る。再送はしない。
// 削除は Environment の変数と Secret も消すため、呼び出し元は承認の前に示した Environment にだけ送る。
// 404 はすでにないことの確認として成功にせず、ほかの更新要求と同じく拒否にする。存在しないことは更新後の観測で確かめる。
func (c *Client) DeleteEnvironment(ctx context.Context, reference repository.Reference, d EnvironmentDestination) (UpdateOutcome, error) {
	status, _, err := c.send(ctx, http.MethodDelete, c.destinationURL(reference, d), nil, http.StatusNoContent)
	return describeUpdateOutcome(fmt.Sprintf("delete environment %q", d.name), reference, status, err)
}

// putEnvironment は宛先 d の Environment へ body を本文とする PUT を送る。body が nil なら本文を送らない。
// 成功応答の本文は、Environment の取得の契約に適合するかを確かめるためだけに解釈する。
func (c *Client) putEnvironment(ctx context.Context, operation string, reference repository.Reference, d EnvironmentDestination, body []byte) (UpdateOutcome, error) {
	status, data, err := c.send(ctx, http.MethodPut, c.destinationURL(reference, d), body, http.StatusOK)
	if err == nil {
		_, err = decodeEnvironment(data)
	}
	return describeUpdateOutcome(fmt.Sprintf("%s %q", operation, d.name), reference, status, err)
}

// encodeDeploymentBranchPolicyMode は mode を Environment の PUT の本文にする。
func encodeDeploymentBranchPolicyMode(mode setting.DeploymentBranchPolicyMode) []byte {
	switch mode {
	case setting.DeploymentBranchPolicyAll:
		return []byte(`{"deployment_branch_policy":null}`)
	case setting.DeploymentBranchPolicyProtectedBranches:
		return []byte(`{"deployment_branch_policy":{"protected_branches":true,"custom_branch_policies":false}}`)
	case setting.DeploymentBranchPolicySelected:
		return []byte(`{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}`)
	}
	return invariant.UnhandledCase[[]byte](mode)
}

// encodeReviewerSet は reviewers を Environment の PUT の本文にする。担当者は宣言の順のまま、種類と ID だけを送る。
func encodeReviewerSet(reviewers setting.ReviewerSet) []byte {
	type reviewer struct {
		Type string `json:"type"`
		ID   int64  `json:"id"`
	}
	// encoding/json は nil のスライスを null にするため、空の集合を [] として送るよう長さ 0 のスライスにする
	declared := reviewers.Reviewers()
	elements := make([]reviewer, 0, len(declared))
	for _, r := range declared {
		elements = append(elements, reviewer{string(r.Type), r.ID})
	}
	return mustMarshalJSON(struct {
		Reviewers []reviewer `json:"reviewers"`
	}{elements})
}

// encodeDeploymentPattern は pattern を個別パターンを加える POST の本文にする。
// type は省略すると GitHub が branch として作るため、種類によらず必ず送る。名前は任意の文字列のため、JSON の規則でエスケープする。
func encodeDeploymentPattern(pattern setting.DeploymentPattern) []byte {
	return mustMarshalJSON(struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}{pattern.Name, string(pattern.Type)})
}
