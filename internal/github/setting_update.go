package github

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// repositoryUpdate は、リポジトリの PATCH の要求を返す。送る値ごとのフィールドを一つの本文にまとめ、ほかのフィールドは送らず、省略したフィールドの保持に依拠する。
// 自由な文字列の設定を未設定にする更新も空文字列を送り、null は送らない (General の設計の更新方式)。
// Secret scanning の2設定は security_and_analysis の中の項目だけを送り、もう一方の項目とトップレベルの一般設定の保持に依拠する (Security の設計の更新方式)。
// 成功応答の本文は、更新の契約に適合するかを確かめるためだけに解釈する。
func (c *Client) repositoryUpdate(reference repository.Reference, values []settingdef.SentValue) updateRequest {
	body := map[string]any{}
	for _, sent := range values {
		addRepositoryField(body, sent)
	}
	return updateRequest{
		description: "update repository", method: http.MethodPatch, url: c.repositoryURL(reference), body: mustMarshalJSON(body),
		normalStatuses: []int{http.StatusOK}, decode: decodeRepositoryUpdateResponse,
	}
}

// addRepositoryField は、送る値 sent をリポジトリの PATCH の本文 body のフィールドに写す。
func addRepositoryField(body map[string]any, sent settingdef.SentValue) {
	value, _ := sent.Value()
	switch key := sent.Unit().Key(); key {
	case setting.DeleteBranchOnMerge:
		body["delete_branch_on_merge"] = value.Bool()
	case setting.AllowAutoMerge:
		body["allow_auto_merge"] = value.Bool()
	case setting.AllowSquashMerge:
		body["allow_squash_merge"] = value.Bool()
	case setting.AllowMergeCommit:
		body["allow_merge_commit"] = value.Bool()
	case setting.AllowRebaseMerge:
		body["allow_rebase_merge"] = value.Bool()
	case setting.AllowUpdateBranch:
		body["allow_update_branch"] = value.Bool()
	case setting.SquashMergeCommit:
		// タイトルと本文の両方を送る
		d := value.SquashMergeCommitDefault()
		body["squash_merge_commit_title"], body["squash_merge_commit_message"] = string(d.Title), string(d.Message)
	case setting.MergeCommit:
		d := value.MergeCommitDefault()
		body["merge_commit_title"], body["merge_commit_message"] = string(d.Title), string(d.Message)
	case setting.HasIssues:
		body["has_issues"] = value.Bool()
	case setting.HasProjects:
		body["has_projects"] = value.Bool()
	case setting.HasWiki:
		body["has_wiki"] = value.Bool()
	case setting.WebCommitSignoffRequired:
		body["web_commit_signoff_required"] = value.Bool()
	case setting.Description:
		body["description"] = value.FreeForm()
	case setting.Homepage:
		body["homepage"] = value.FreeForm()
	case setting.IsTemplate:
		body["is_template"] = value.Bool()
	case setting.HasPullRequests:
		body["has_pull_requests"] = value.Bool()
	case setting.PullRequestCreation:
		body["pull_request_creation_policy"] = string(value.PullRequestCreationPolicy())
	case setting.DefaultBranch:
		body["default_branch"] = value.DefaultBranch()
	case setting.SecretScanningEnabled:
		addSecurityAndAnalysisItem(body, "secret_scanning", value.Bool())
	case setting.RepositoryPushProtection:
		addSecurityAndAnalysisItem(body, "secret_scanning_push_protection", value.Bool())
	default:
		invariant.Violated[struct{}]("github: %s is not sent in the update request of the repository", key)
	}
}

// addSecurityAndAnalysisItem は、リポジトリの PATCH の本文 body の security_and_analysis に、item の status を足す。
func addSecurityAndAnalysisItem(body map[string]any, item string, enabled bool) {
	items, ok := body["security_and_analysis"].(map[string]any)
	if !ok {
		items = map[string]any{}
		body["security_and_analysis"] = items
	}
	items[item] = map[string]string{"status": securityStatus(enabled)}
}

// decodeRepositoryUpdateResponse は、リポジトリの更新要求の 200 の本文が、リポジトリの取得の契約に適合するかを確かめる。
func decodeRepositoryUpdateResponse(data []byte) error {
	_, _, err := decodeRepository(data)
	return err
}

// topicsUpdate は、Topics の全体を送る値 sent に置き換える PUT の要求を返す。
// Topics の名前は PATCH の本文では変わらないため、専用の更新エンドポイントへ送る (General の設計の更新方式)。空の Topics も null にせず空の配列で送る。
// 正常応答の 200 は Topics の表現を返すため、本文が names の配列を持つことを更新の契約とし、値は比べない。
func (c *Client) topicsUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: "update topics", method: http.MethodPut, url: c.topicsURL(reference),
		body:           mustMarshalJSON(map[string][]string{"names": nonNil(value.Topics())}),
		normalStatuses: []int{http.StatusOK}, decode: decodeTopicsUpdateResponse,
	}
}

// decodeTopicsUpdateResponse は、Topics の更新要求の 200 の本文が更新の契約に適合するかを確かめる。
// 要素を *string で受けるのは、null の要素を空文字列の名前と読まないためである。
func decodeTopicsUpdateResponse(data []byte) error {
	body, fields, err := decodePayload[struct {
		Names *[]*string `json:"names"`
	}](data)
	if err != nil {
		return fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("names", body.Names)); err != nil {
		return err
	}
	if slices.Contains(*body.Names, nil) {
		return fmt.Errorf("%w: null element in names", observation.ErrUnexpectedResponse)
	}
	return nil
}

// actionsPermissionsUpdate は、Actions 権限の PUT の要求を返す。本文は送る値にある設定のフィールドだけを持つ。
// 必須の項目 enabled を併送するかは送る値を導く側が決め、ここでは足さない (Actions の設計の更新方式)。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) actionsPermissionsUpdate(reference repository.Reference, values []settingdef.SentValue) updateRequest {
	var body struct {
		Enabled            *bool   `json:"enabled,omitempty"`
		AllowedActions     *string `json:"allowed_actions,omitempty"`
		SHAPinningRequired *bool   `json:"sha_pinning_required,omitempty"`
	}
	for _, sent := range values {
		value, _ := sent.Value()
		switch key := sent.Unit().Key(); key {
		case setting.ActionsEnabled:
			body.Enabled = new(value.Bool())
		case setting.AllowedActions:
			body.AllowedActions = new(string(value.AllowedActionsPolicy()))
		case setting.SHAPinningRequired:
			body.SHAPinningRequired = new(value.Bool())
		default:
			invariant.Violated[struct{}]("github: %s is not sent in the update request of actions permissions", key)
		}
	}
	return updateRequest{
		description: "update actions permissions", method: http.MethodPut, url: c.actionsPermissionsURL(reference), body: mustMarshalJSON(body),
		normalStatuses: []int{http.StatusNoContent},
	}
}

// selectedActionsUpdate は、選択方式の Actions 許可条件を送る値 sent にする PUT の要求を返す。
// GitHub は、要求の前提となる設定の状態が成り立たないとき 409 で拒否する（GitHub Actions 権限 API 仕様の Selected actions）。
func (c *Client) selectedActionsUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: "update selected actions", method: http.MethodPut, url: c.selectedActionsURL(reference),
		body: encodeSelectedActions(value.SelectedActionsCriteria()), normalStatuses: []int{http.StatusNoContent},
	}
}

// workflowPermissionsUpdate は、ワークフロー権限の PUT の要求を返す。本文は送る値にある設定のフィールドだけを持つ。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) workflowPermissionsUpdate(reference repository.Reference, values []settingdef.SentValue) updateRequest {
	var body struct {
		DefaultWorkflowPermissions   *string `json:"default_workflow_permissions,omitempty"`
		CanApprovePullRequestReviews *bool   `json:"can_approve_pull_request_reviews,omitempty"`
	}
	for _, sent := range values {
		value, _ := sent.Value()
		switch key := sent.Unit().Key(); key {
		case setting.DefaultWorkflowPermissions:
			body.DefaultWorkflowPermissions = new(string(value.PermissionLevel()))
		case setting.CanApprovePullRequestReviews:
			body.CanApprovePullRequestReviews = new(value.Bool())
		default:
			invariant.Violated[struct{}]("github: %s is not sent in the update request of workflow permissions", key)
		}
	}
	return updateRequest{
		description: "update workflow permissions", method: http.MethodPut, url: c.workflowPermissionsURL(reference), body: mustMarshalJSON(body),
		normalStatuses: []int{http.StatusNoContent},
	}
}

// actionsAccessUpdate は、リポジトリ外のワークフローからのアクセスの範囲を送る値 sent にする PUT の要求を返す。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) actionsAccessUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: "update actions access", method: http.MethodPut, url: c.actionsAccessURL(reference),
		body: mustMarshalJSON(map[string]string{"access_level": string(value.AccessLevel())}), normalStatuses: []int{http.StatusNoContent},
	}
}

// forkPullRequestApprovalUpdate は、Fork Pull Request ワークフローの承認ポリシーを送る値 sent にする PUT の要求を返す。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) forkPullRequestApprovalUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: "update fork pull request approval", method: http.MethodPut, url: c.forkPullRequestApprovalURL(reference),
		body:           mustMarshalJSON(map[string]string{"approval_policy": string(value.ForkPullRequestApprovalPolicy())}),
		normalStatuses: []int{http.StatusNoContent},
	}
}

// privateForkPullRequestWorkflowsUpdate は、非公開リポジトリの Fork Pull Request ワークフローの実行条件を送る値 sent にする PUT の要求を返す。
// 4項目をすべて一つの要求で送り、省略したフィールドの保持に依拠しない（Actions の設計の更新方式）。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) privateForkPullRequestWorkflowsUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	conditions := value.PrivateForkPullRequestWorkflowConditions()
	body := mustMarshalJSON(struct {
		RunWorkflowsFromForkPullRequests           bool `json:"run_workflows_from_fork_pull_requests"`
		SendWriteTokensToWorkflows                 bool `json:"send_write_tokens_to_workflows"`
		SendSecretsAndVariables                    bool `json:"send_secrets_and_variables"`
		RequireApprovalForForkPullRequestWorkflows bool `json:"require_approval_for_fork_pr_workflows"`
	}{conditions.RunWorkflowsFromForkPullRequests, conditions.SendWriteTokensToWorkflows, conditions.SendSecretsAndVariables, conditions.RequireApprovalForForkPullRequestWorkflows})
	return updateRequest{
		description: "update private fork pull request workflows", method: http.MethodPut, url: c.privateForkPullRequestWorkflowsURL(reference),
		body: body, normalStatuses: []int{http.StatusNoContent},
	}
}

// retentionUpdate は、保持日数を送る値 sent にする PUT の要求を返す。上限は設定ではないため送らない。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) retentionUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: "update retention", method: http.MethodPut, url: c.retentionURL(reference),
		body: mustMarshalJSON(map[string]int{"days": value.RetentionDays()}), normalStatuses: []int{http.StatusNoContent},
	}
}

// oidcSubjectUpdate は、subject のカスタマイズを送る値 sent にする PUT の要求を返す。
func (c *Client) oidcSubjectUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: "update oidc subject", method: http.MethodPut, url: c.oidcSubjectURL(reference),
		body: encodeOIDCSubjectCustomization(value.OIDCSubjectCustomization()), normalStatuses: []int{http.StatusCreated},
	}
}

// encodeOIDCSubjectCustomization は、subject のカスタマイズの更新要求の本文を組み立てる。
// 真偽値は false も送るため、omitempty を使わずに必要な項目だけを入れる。
// key を送るのは既定の形を使わないときだけで、nil のときも null にせず空の配列で送る。
// use_immutable_subject は、宣言したときだけ送り、省略したときは GitHub が保持する値に任せる。
func encodeOIDCSubjectCustomization(customization setting.OIDCSubjectCustomization) []byte {
	body := map[string]any{"use_default": customization.UseDefault}
	if !customization.UseDefault {
		body["include_claim_keys"] = nonNil(customization.IncludeClaimKeys)
	}
	if customization.UseImmutableSubject != nil {
		body["use_immutable_subject"] = *customization.UseImmutableSubject
	}
	return mustMarshalJSON(body)
}

// dependabotAlertsUpdate は、Dependabot alerts を送る値 sent にする要求を返す。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) dependabotAlertsUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return enablementUpdate("update dependabot alerts", c.vulnerabilityAlertsURL(reference), value.Bool())
}

// dependabotSecurityUpdatesUpdate は、Dependabot security updates を送る値 sent にする要求を返す。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) dependabotSecurityUpdatesUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return enablementUpdate("update dependabot security updates", c.automatedSecurityFixesURL(reference), value.DependabotSecurityUpdates().Enabled())
}

// privateVulnerabilityReportingUpdate は、Private vulnerability reporting を送る値 sent にする要求を返す。
// 正常応答の 204 は本文を持たず、成功の判定に本文を使わない。
func (c *Client) privateVulnerabilityReportingUpdate(reference repository.Reference, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return enablementUpdate("update private vulnerability reporting", c.privateVulnerabilityReportingURL(reference), value.Bool())
}

// enablementUpdate は、u の有効化の更新エンドポイントを enabled にする、本文のない要求を返す。
func enablementUpdate(description string, u *url.URL, enabled bool) updateRequest {
	return updateRequest{description: description, method: enablementMethod(enabled), url: u, normalStatuses: []int{http.StatusNoContent}}
}

// enablementMethod は、有効にする要求と無効にする要求の HTTP メソッドを返す。
// この更新エンドポイントは、設定の値を本文ではなくメソッドで受ける。
func enablementMethod(enabled bool) string {
	if enabled {
		return http.MethodPut
	}
	return http.MethodDelete
}

// codeScanningDefaultSetupUpdate は、CodeQL Default setup の PATCH の要求を返す。本文は送る値にある設定のフィールドだけを持ち、省略したフィールドの保持に依拠する。
// 送る項目と、正常応答の 200 と 202 の本文を解釈しないことは、Security の設計の更新方式に従う。
func (c *Client) codeScanningDefaultSetupUpdate(reference repository.Reference, values []settingdef.SentValue) updateRequest {
	body := map[string]any{}
	for _, sent := range values {
		value, _ := sent.Value()
		switch key := sent.Unit().Key(); key {
		case setting.DefaultSetupState:
			body["state"] = string(value.CodeScanningDefaultSetupState())
		case setting.DefaultSetupLanguages:
			body["languages"] = value.CodeScanningLanguages()
		case setting.DefaultSetupQuerySuite:
			body["query_suite"] = string(value.CodeScanningQuerySuite())
		case setting.DefaultSetupThreatModel:
			body["threat_model"] = string(value.CodeScanningThreatModel())
		default:
			invariant.Violated[struct{}]("github: %s is not sent in the update request of code scanning default setup", key)
		}
	}
	return updateRequest{
		description: "update code scanning default setup", method: http.MethodPatch, url: c.codeScanningDefaultSetupURL(reference), body: mustMarshalJSON(body),
		normalStatuses: []int{http.StatusOK, http.StatusAccepted},
	}
}

// encodeSelectedActions は criteria を Selected actions の更新要求の本文にする。
// 許可パターンは任意の文字列のため、Go の %q ではなく JSON の規則でエスケープする。
func encodeSelectedActions(criteria setting.SelectedActionsCriteria) []byte {
	return mustMarshalJSON(struct {
		GitHubOwnedAllowed bool     `json:"github_owned_allowed"`
		VerifiedAllowed    bool     `json:"verified_allowed"`
		PatternsAllowed    []string `json:"patterns_allowed"`
	}{criteria.GitHubOwnedAllowed, criteria.VerifiedAllowed, nonNil(criteria.PatternsAllowed)})
}
