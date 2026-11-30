package configuration

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/setting"
)

// actions は、Actions の階層のうち reco が受け付けるまとまりと variables だけを読み、desired の該当する領域を埋める。
// 領域ごとの戻り値を並べず desired を埋めるのは、Actions の領域が多く、領域を足すたびに戻り値とその受け取りを直さずに済ませるため。
// 失敗したときに途中まで埋まった desired は、呼び出し元が捨てる。
// どれも任意のキーだが、空のマッピングは拒否されるため、成功すればどれかは必ずある。
func (d document) actions(n *yaml.Node, path string, desired *DesiredState) error {
	entries, err := d.mappingEntries(n, path, nil, []string{"permissions", "workflow_permissions", "access", "fork_pr_contributor_approval", "fork_pr_workflows_private_repos", "artifact_and_log_retention", "oidc_subject", "variables"})
	if err != nil {
		return err
	}
	if value, ok := entries["permissions"]; ok {
		if desired.ActionsPermissions, err = d.permissions(value, path+".permissions"); err != nil {
			return err
		}
	}
	if value, ok := entries["workflow_permissions"]; ok {
		if desired.WorkflowPermissions, err = d.workflowPermissions(value, path+".workflow_permissions"); err != nil {
			return err
		}
	}
	if value, ok := entries["access"]; ok {
		if desired.ActionsAccess, err = d.access(value, path+".access"); err != nil {
			return err
		}
	}
	if value, ok := entries["fork_pr_contributor_approval"]; ok {
		if desired.ForkPullRequestApproval, err = d.forkPullRequestApproval(value, path+".fork_pr_contributor_approval"); err != nil {
			return err
		}
	}
	if value, ok := entries["fork_pr_workflows_private_repos"]; ok {
		conditions, err := d.privateForkPullRequestWorkflows(value, path+".fork_pr_workflows_private_repos")
		if err != nil {
			return err
		}
		desired.PrivateForkPullRequestWorkflows = PrivateForkPullRequestWorkflows{Conditions: &conditions}
	}
	if value, ok := entries["artifact_and_log_retention"]; ok {
		if desired.Retention, err = d.retention(value, path+".artifact_and_log_retention"); err != nil {
			return err
		}
	}
	if value, ok := entries["oidc_subject"]; ok {
		if desired.OIDCSubject, err = d.oidcSubject(value, path+".oidc_subject"); err != nil {
			return err
		}
	}
	if value, ok := entries["variables"]; ok {
		if desired.RepositoryVariables, err = d.variables(value, path+".variables"); err != nil {
			return err
		}
	}
	return nil
}

// permissions は、Actions の有効状態、Actions 許可ポリシー、選択方式の Actions 許可条件、sha_pinning_required の組み合わせを読む。
// 組み合わせの違反は各キーの値を見ずに拒否し、組み合わせの誤りを値の誤りより先に示す。
func (d document) permissions(n *yaml.Node, path string) (ActionsPermissions, error) {
	entries, err := d.mappingEntries(n, path, nil, []string{"enabled", "allowed_actions", "selected_actions", "sha_pinning_required"})
	if err != nil {
		return ActionsPermissions{}, err
	}
	enabledNode, hasEnabled := entries["enabled"]
	_, hasAllowed := entries["allowed_actions"]
	_, hasSelected := entries["selected_actions"]
	shaPinningNode, hasSHAPinning := entries["sha_pinning_required"]
	var permissions ActionsPermissions
	if hasEnabled {
		enabled, err := d.boolValue(enabledNode, path+".enabled")
		if err != nil {
			return ActionsPermissions{}, err
		}
		var declared []string
		for _, k := range []string{"allowed_actions", "selected_actions", "sha_pinning_required"} {
			if _, ok := entries[k]; ok {
				declared = append(declared, k)
			}
		}
		if !enabled && len(declared) > 0 {
			return ActionsPermissions{}, invalid(n, path, "enabled false cannot be declared with %s", strings.Join(declared, ", "))
		}
		// allowed_actions とともに宣言した enabled true は読み捨てる。ActionsPermissions.Enabled を参照。
		if !hasAllowed {
			permissions.Enabled = &enabled
		}
	}
	if hasAllowed || hasSelected {
		if permissions.AllowedActions, permissions.SelectedActions, err = d.actionsPolicy(n, path, entries); err != nil {
			return ActionsPermissions{}, err
		}
	}
	if hasSHAPinning {
		required, err := d.boolValue(shaPinningNode, path+".sha_pinning_required")
		if err != nil {
			return ActionsPermissions{}, err
		}
		permissions.SHAPinningRequired = &required
	}
	return permissions, nil
}

// actionsPolicy は、Actions 許可ポリシーと、それに従う選択方式の Actions 許可条件の組み合わせを読む。
// 許可条件は、ポリシーが selected のときだけ返し、それ以外は nil を返す。
func (d document) actionsPolicy(n *yaml.Node, path string, entries map[string]*yaml.Node) (*setting.AllowedActionsPolicy, *setting.SelectedActionsCriteria, error) {
	allowedNode, hasAllowed := entries["allowed_actions"]
	selectedNode, hasSelected := entries["selected_actions"]
	if !hasAllowed {
		return nil, nil, invalid(n, path, `selected_actions requires allowed_actions "selected"`)
	}
	policy, err := enumValue(d, allowedNode, path+".allowed_actions", setting.ParseAllowedActionsPolicy, "all, local_only, or selected")
	if err != nil {
		return nil, nil, err
	}
	switch {
	case policy == setting.AllowedActionsSelected && !hasSelected:
		return nil, nil, invalid(n, path, `allowed_actions "selected" requires selected_actions with github_owned_allowed, verified_allowed, patterns_allowed`)
	case policy != setting.AllowedActionsSelected && hasSelected:
		return nil, nil, invalid(selectedNode, path+".selected_actions", `selected_actions is allowed only when allowed_actions is "selected"; got allowed_actions %q`, policy)
	case !hasSelected:
		return &policy, nil, nil
	}
	criteria, err := d.selectedActions(selectedNode, path+".selected_actions")
	if err != nil {
		return nil, nil, err
	}
	return &policy, &criteria, nil
}

// selectedActions は、3 項目がそろった選択方式の Actions 許可条件を読む。
// 一部の項目だけの宣言は、残りの項目の期待値が決まらないため拒否し、足りない項目をすべて示す。
func (d document) selectedActions(n *yaml.Node, path string) (setting.SelectedActionsCriteria, error) {
	keys := []string{"github_owned_allowed", "verified_allowed", "patterns_allowed"}
	entries, err := d.mappingEntries(n, path, nil, keys)
	if err != nil {
		return setting.SelectedActionsCriteria{}, err
	}
	var missing []string
	for _, k := range keys {
		if _, ok := entries[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return setting.SelectedActionsCriteria{}, invalid(n, path, "missing %s; selected_actions requires all of %s", strings.Join(missing, ", "), strings.Join(keys, ", "))
	}
	githubOwned, err := d.boolValue(entries["github_owned_allowed"], path+".github_owned_allowed")
	if err != nil {
		return setting.SelectedActionsCriteria{}, err
	}
	verified, err := d.boolValue(entries["verified_allowed"], path+".verified_allowed")
	if err != nil {
		return setting.SelectedActionsCriteria{}, err
	}
	patterns, err := d.patternsAllowedValue(entries["patterns_allowed"], path+".patterns_allowed")
	if err != nil {
		return setting.SelectedActionsCriteria{}, err
	}
	return setting.SelectedActionsCriteria{GitHubOwnedAllowed: githubOwned, VerifiedAllowed: verified, PatternsAllowed: patterns}, nil
}

// patternsAllowedValue は、許可パターンの並びを宣言の順のまま返す。
func (d document) patternsAllowedValue(n *yaml.Node, path string) ([]string, error) {
	return d.uniqueStrings(n, path, "pattern", func(*yaml.Node, string, string) error { return nil })
}

func (d document) workflowPermissions(n *yaml.Node, path string) (WorkflowPermissions, error) {
	entries, err := d.mappingEntries(n, path, nil, []string{"default_workflow_permissions", "can_approve_pull_request_reviews"})
	if err != nil {
		return WorkflowPermissions{}, err
	}
	var workflow WorkflowPermissions
	if value, ok := entries["default_workflow_permissions"]; ok {
		v, err := enumValue(d, value, path+".default_workflow_permissions", setting.ParsePermissionLevel, "read or write")
		if err != nil {
			return WorkflowPermissions{}, err
		}
		workflow.DefaultWorkflowPermissions = &v
	}
	if value, ok := entries["can_approve_pull_request_reviews"]; ok {
		v, err := d.boolValue(value, path+".can_approve_pull_request_reviews")
		if err != nil {
			return WorkflowPermissions{}, err
		}
		workflow.CanApprovePullRequestReviews = &v
	}
	return workflow, nil
}

// access は、リポジトリ外のワークフローからのアクセスを読む。
// キーは access_level だけのため必須として渡す。空のマッピングは mappingEntries が拒否する。
func (d document) access(n *yaml.Node, path string) (ActionsAccess, error) {
	entries, err := d.mappingEntries(n, path, []string{"access_level"}, nil)
	if err != nil {
		return ActionsAccess{}, err
	}
	level, err := d.accessLevelValue(entries["access_level"], path+".access_level")
	if err != nil {
		return ActionsAccess{}, err
	}
	return ActionsAccess{AccessLevel: &level}, nil
}

// accessLevelValue は、取り得る値のうち宣言で受け付ける none と user だけを受理する。
// organization は show が表示し得る値のため、そのまま書いた利用者に拒否の理由を添える。
func (d document) accessLevelValue(n *yaml.Node, path string) (setting.AccessLevel, error) {
	s, err := d.stringValue(n, path)
	if err != nil {
		return "", err
	}
	switch level, _ := setting.ParseAccessLevel(s); level {
	case setting.AccessNone, setting.AccessUser:
		return level, nil
	case setting.AccessOrganization:
		return "", invalid(n, path, "must be none or user; got %q; organization is for organization-owned repositories, which reco does not support", s)
	}
	return "", invalid(n, path, "must be none or user; got %q", s)
}

// retention は、保持期間を読む。キーは days だけのため必須として渡す。空のマッピングは mappingEntries が拒否する。
// 上限はリポジトリごとに観測してはじめて分かるため確かめず、GitHub の下限の 1 だけを確かめる。
func (d document) retention(n *yaml.Node, path string) (Retention, error) {
	entries, err := d.mappingEntries(n, path, []string{"days"}, nil)
	if err != nil {
		return Retention{}, err
	}
	daysNode := entries["days"]
	days, err := d.intValue(daysNode, path+".days")
	if err != nil {
		return Retention{}, err
	}
	if days < 1 {
		return Retention{}, invalid(daysNode, path+".days", "must be a positive integer; got %d", days)
	}
	return Retention{Days: &days}, nil
}

// oidcSubject は、subject クレームのカスタマイズの3項目を一つの設定グループとして読む。
// 誤りを示す順は、YAML 設定仕様の OIDC subject の章に従う。
func (d document) oidcSubject(n *yaml.Node, path string) (OIDCSubject, error) {
	entries, err := d.mappingEntries(n, path, []string{"use_default"}, []string{"include_claim_keys", "use_immutable_subject"})
	if err != nil {
		return OIDCSubject{}, err
	}
	useDefault, err := d.boolValue(entries["use_default"], path+".use_default")
	if err != nil {
		return OIDCSubject{}, err
	}
	keysNode, hasKeys := entries["include_claim_keys"]
	keysPath := path + ".include_claim_keys"
	switch {
	case useDefault && hasKeys:
		return OIDCSubject{}, invalid(keysNode, keysPath, "include_claim_keys is not allowed when use_default is true; GitHub does not save it")
	case !useDefault && !hasKeys:
		return OIDCSubject{}, invalid(n, path, "use_default false requires include_claim_keys with at least one claim key")
	}
	customization := setting.OIDCSubjectCustomization{UseDefault: useDefault}
	if hasKeys {
		if customization.IncludeClaimKeys, err = d.claimKeys(keysNode, keysPath); err != nil {
			return OIDCSubject{}, err
		}
	}
	if value, ok := entries["use_immutable_subject"]; ok {
		immutable, err := d.boolValue(value, path+".use_immutable_subject")
		if err != nil {
			return OIDCSubject{}, err
		}
		customization.UseImmutableSubject = &immutable
	}
	return OIDCSubject{Customization: &customization}, nil
}

// claimKeys は、claim key の並びを宣言の順のまま返す。
func (d document) claimKeys(n *yaml.Node, path string) ([]string, error) {
	items, err := d.sequenceItems(n, path)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		key, err := d.stringValue(item, itemPath)
		if err != nil {
			return nil, err
		}
		if !isClaimKey(key) {
			return nil, invalid(item, itemPath, "must consist of ASCII letters, digits, and underscores; got %q", key)
		}
		if j := slices.Index(keys, key); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate claim key %q; same as %s[%d]", key, path, j)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// forkPullRequestApproval は、Fork Pull Request ワークフローの承認ポリシーを読む。キーは approval_policy だけのため必須として渡す。
// 非公開リポジトリへの宣言は、観測のあとに適用不能として扱うため、ここでは拒否しない。
func (d document) forkPullRequestApproval(n *yaml.Node, path string) (ForkPullRequestApproval, error) {
	entries, err := d.mappingEntries(n, path, []string{"approval_policy"}, nil)
	if err != nil {
		return ForkPullRequestApproval{}, err
	}
	policy, err := enumValue(d, entries["approval_policy"], path+".approval_policy", setting.ParseForkPullRequestApprovalPolicy, "first_time_contributors_new_to_github, first_time_contributors, or all_external_contributors")
	if err != nil {
		return ForkPullRequestApproval{}, err
	}
	return ForkPullRequestApproval{ApprovalPolicy: &policy}, nil
}

// privateForkPullRequestWorkflows は、4項目がそろった実行条件を読む。
// 一部の項目だけの宣言は、残りの項目の期待値が決まらないため拒否し、足りない項目をすべて示す。
// 実行を許可しないまま、ほかの項目を有効にする組み合わせは4つの真偽値で決まるため、値の誤りを先に示す。
func (d document) privateForkPullRequestWorkflows(n *yaml.Node, path string) (setting.PrivateForkPullRequestWorkflowConditions, error) {
	keys := []string{"run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows"}
	entries, err := d.mappingEntries(n, path, nil, keys)
	if err != nil {
		return setting.PrivateForkPullRequestWorkflowConditions{}, err
	}
	var missing []string
	for _, k := range keys {
		if _, ok := entries[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return setting.PrivateForkPullRequestWorkflowConditions{}, invalid(n, path, "missing %s; fork_pr_workflows_private_repos requires all of %s", strings.Join(missing, ", "), strings.Join(keys, ", "))
	}
	values := make(map[string]bool, len(keys))
	for _, k := range keys {
		v, err := d.boolValue(entries[k], path+"."+k)
		if err != nil {
			return setting.PrivateForkPullRequestWorkflowConditions{}, err
		}
		values[k] = v
	}
	if !values["run_workflows_from_fork_pull_requests"] {
		var enabled []string
		for _, k := range keys[1:] {
			if values[k] {
				enabled = append(enabled, k+" true")
			}
		}
		if len(enabled) > 0 {
			return setting.PrivateForkPullRequestWorkflowConditions{}, invalid(n, path, "run_workflows_from_fork_pull_requests false cannot be declared with %s; GitHub saves them as false", strings.Join(enabled, ", "))
		}
	}
	return setting.PrivateForkPullRequestWorkflowConditions{
		RunWorkflowsFromForkPullRequests:           values["run_workflows_from_fork_pull_requests"],
		SendWriteTokensToWorkflows:                 values["send_write_tokens_to_workflows"],
		SendSecretsAndVariables:                    values["send_secrets_and_variables"],
		RequireApprovalForForkPullRequestWorkflows: values["require_approval_for_fork_pr_workflows"],
	}, nil
}

// isClaimKey は、s が claim key の形式 (空でなく、ASCII の英数字と _ だけ) かを返す。
func isClaimKey(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'
	})
}
