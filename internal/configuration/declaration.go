package configuration

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// maxReviewers は、GitHub が受け付ける担当者の件数の上限。
const maxReviewers = 6

// maxWaitTimerMinutes は、デプロイの待機時間として受け付ける分数の上限。
// GitHub の公式資料は 43200 までとするが、43200 を送ると GitHub は成功を応答して値を変えなかった。
const maxWaitTimerMinutes = 43199

func (d document) declaration() (Declaration, error) {
	entries, err := d.mappingEntries(d.root, "root", []string{"repositories"}, nil)
	if err != nil {
		return Declaration{}, err
	}
	items, err := d.sequenceItems(entries["repositories"], "repositories")
	if err != nil {
		return Declaration{}, err
	}
	repositories := make([]RepositoryDeclaration, 0, len(items))
	for i, item := range items {
		path := fmt.Sprintf("repositories[%d]", i)
		r, err := d.repositoryDeclaration(item, path)
		if err != nil {
			return Declaration{}, err
		}
		if j := slices.IndexFunc(repositories, func(seen RepositoryDeclaration) bool { return seen.Reference.EqualFold(r.Reference) }); j >= 0 {
			return Declaration{}, invalid(item, path, "duplicate name %q; same as repositories[%d] (compared ignoring letter case)", r.Reference.String(), j)
		}
		repositories = append(repositories, r)
	}
	return Declaration{Repositories: repositories}, nil
}

func (d document) repositoryDeclaration(n *yaml.Node, path string) (RepositoryDeclaration, error) {
	entries, err := d.mappingEntries(n, path, []string{"name"}, []string{"general", "actions", "environments", "security", "rulesets"})
	if err != nil {
		return RepositoryDeclaration{}, err
	}
	generalNode, hasGeneral := entries["general"]
	actionsNode, hasActions := entries["actions"]
	environmentsNode, hasEnvironments := entries["environments"]
	securityNode, hasSecurity := entries["security"]
	rulesetsNode, hasRulesets := entries["rulesets"]
	if !hasGeneral && !hasActions && !hasEnvironments && !hasSecurity && !hasRulesets {
		return RepositoryDeclaration{}, invalid(n, path, "must have at least one of general, actions, environments, security, rulesets")
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return RepositoryDeclaration{}, err
	}
	reference, err := repository.ParseReference(name)
	if err != nil {
		return RepositoryDeclaration{}, invalid(entries["name"], namePath, "%v; got %q", err, name)
	}
	var desired DesiredState
	if hasGeneral {
		if desired.General, err = d.general(generalNode, path+".general"); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasActions {
		if err = d.actions(actionsNode, path+".actions", &desired); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasEnvironments {
		if desired.Environments, err = d.environments(environmentsNode, path+".environments"); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasSecurity {
		if err = d.security(securityNode, path+".security", &desired); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasRulesets {
		if desired.Rulesets, err = d.rulesets(rulesetsNode, path+".rulesets"); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	return RepositoryDeclaration{Reference: reference, DesiredState: desired}, nil
}

// environments は、Environment の宣言の並びを宣言の順のまま読む。
// 同じ Environment とみなす名前の宣言は一つに限る。GitHub は名前の英字の大小を区別しないため、大小だけが違う名前も重複にする。
func (d document) environments(n *yaml.Node, path string) ([]EnvironmentDeclaration, error) {
	items, err := d.sequenceItems(n, path)
	if err != nil {
		return nil, err
	}
	declarations := make([]EnvironmentDeclaration, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		declaration, err := d.environment(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(declarations, func(seen EnvironmentDeclaration) bool { return seen.Name.EqualFold(declaration.Name) }); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate name %q; same as %s[%d] (compared ignoring letter case)", declaration.Name.String(), path, j)
		}
		declarations = append(declarations, declaration)
	}
	return declarations, nil
}

func (d document) environment(n *yaml.Node, path string) (EnvironmentDeclaration, error) {
	// settingKeys は、Environment の中の設定のキー。任意のキーと、存在しないことの宣言と並べられないキーを、どちらもこの一覧から読む。
	// キーを足したときに拒否の側だけ足し忘れると、存在しないことの宣言に並べた宣言を黙って捨てるため
	settingKeys := []string{"deployment_branch_policy", "reviewers", "prevent_self_review", "wait_timer", "variables"}
	entries, err := d.mappingEntries(n, path, []string{"name"}, slices.Concat(settingKeys, []string{"state"}))
	if err != nil {
		return EnvironmentDeclaration{}, err
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return EnvironmentDeclaration{}, err
	}
	environmentName, err := setting.ParseEnvironmentName(name)
	if err != nil {
		return EnvironmentDeclaration{}, invalid(entries["name"], namePath, "%v; got %q", err, name)
	}
	if stateNode, ok := entries["state"]; ok {
		if err := d.declaredAbsence(stateNode, path+".state"); err != nil {
			return EnvironmentDeclaration{}, err
		}
		// 存在しない Environment には期待値を定められるものがないため、キーの中身を読む前に、表の並びで最初のキーを拒否する
		for _, key := range settingKeys {
			if value, ok := entries[key]; ok {
				return EnvironmentDeclaration{}, invalid(value, path+"."+key, `%s is not allowed when state is "absent"`, key)
			}
		}
		return EnvironmentDeclaration{Name: environmentName, DeclaredAbsent: true}, nil
	}
	declaration := EnvironmentDeclaration{Name: environmentName}
	if value, ok := entries["deployment_branch_policy"]; ok {
		policy, err := d.deploymentBranchPolicy(value, path+".deployment_branch_policy")
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.DeploymentBranchPolicy = &policy
	}
	if value, ok := entries["reviewers"]; ok {
		reviewers, err := d.reviewerSet(value, path+".reviewers")
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.ReviewerSet = &reviewers
	}
	if value, ok := entries["prevent_self_review"]; ok {
		preventSelfReview, err := d.boolValue(value, path+".prevent_self_review")
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.PreventSelfReview = &preventSelfReview
	}
	if value, ok := entries["wait_timer"]; ok {
		waitTimer, err := d.waitTimerValue(value, path+".wait_timer")
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.WaitTimer = &waitTimer
	}
	if declaration.ReviewerSet != nil && declaration.ReviewerSet.HasNoReviewers() && declaration.PreventSelfReview != nil && *declaration.PreventSelfReview {
		return EnvironmentDeclaration{}, invalid(entries["prevent_self_review"], path+".prevent_self_review", "must not be true when reviewers is []; GitHub keeps prevent_self_review only while the environment has reviewers")
	}
	if value, ok := entries["variables"]; ok {
		if declaration.Variables, err = d.variables(value, path+".variables"); err != nil {
			return EnvironmentDeclaration{}, err
		}
	}
	return declaration, nil
}

// waitTimerValue は、デプロイの待機時間の分数を 0 から maxWaitTimerMinutes までの整数として読む。
// 負の値は、符号付きの表記を受理しない intValue が拒否する。
func (d document) waitTimerValue(n *yaml.Node, path string) (int, error) {
	minutes, err := d.intValue(n, path)
	if err != nil {
		return 0, err
	}
	if minutes > maxWaitTimerMinutes {
		return 0, invalid(n, path, "must be an integer from 0 to %d; got %d", maxWaitTimerMinutes, minutes)
	}
	return minutes, nil
}

// reviewerSet は、担当者の宣言の並びを宣言の順のまま、集合として読む。
// 空のシーケンスは「担当者がいない」期待値で、省略と区別するため、空でも読み取りに成功する。
func (d document) reviewerSet(n *yaml.Node, path string) (setting.ReviewerSet, error) {
	items, err := d.sequenceContent(n, path)
	if err != nil {
		return setting.ReviewerSet{}, err
	}
	if len(items) > maxReviewers {
		return setting.ReviewerSet{}, invalid(n, path, "must have at most %d reviewers; got %d", maxReviewers, len(items))
	}
	var reviewers []setting.Reviewer
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		reviewer, err := d.reviewer(item, itemPath)
		if err != nil {
			return setting.ReviewerSet{}, err
		}
		if j := slices.Index(reviewers, reviewer); j >= 0 {
			return setting.ReviewerSet{}, invalid(item, itemPath, "duplicate reviewer %s %d; same as %s[%d]", reviewer.Type, reviewer.ID, path, j)
		}
		reviewers = append(reviewers, reviewer)
	}
	return setting.ReviewerSetOf(reviewers), nil
}

// reviewer は、種類と ID の組である担当者 1 件を読む。
func (d document) reviewer(n *yaml.Node, path string) (setting.Reviewer, error) {
	entries, err := d.mappingEntries(n, path, []string{"type", "id"}, nil)
	if err != nil {
		return setting.Reviewer{}, err
	}
	typePath := path + ".type"
	typeString, err := d.stringValue(entries["type"], typePath)
	if err != nil {
		return setting.Reviewer{}, err
	}
	switch typeString {
	case string(setting.ReviewerUser):
	case string(setting.ReviewerTeam):
		return setting.Reviewer{}, invalid(entries["type"], typePath, "must be User; got %q; team reviewers are for organization-owned repositories, which reco does not support", typeString)
	default:
		return setting.Reviewer{}, invalid(entries["type"], typePath, "must be User; got %q", typeString)
	}
	idNode := entries["id"]
	idPath := path + ".id"
	id, err := d.intValue(idNode, idPath)
	if err != nil {
		return setting.Reviewer{}, err
	}
	if id < 1 {
		return setting.Reviewer{}, invalid(idNode, idPath, "must be a positive integer; got %d", id)
	}
	return setting.Reviewer{Type: setting.ReviewerUser, ID: int64(id)}, nil
}

// deploymentBranchPolicy は、デプロイ元制限の方式と、方式が selected のときの個別パターンの一覧を読む。
func (d document) deploymentBranchPolicy(n *yaml.Node, path string) (setting.DeploymentBranchPolicy, error) {
	entries, err := d.mappingEntries(n, path, []string{"mode"}, []string{"patterns"})
	if err != nil {
		return setting.DeploymentBranchPolicy{}, err
	}
	mode, err := enumValue(d, entries["mode"], path+".mode", setting.ParseDeploymentBranchPolicyMode, "all, protected_branches, or selected")
	if err != nil {
		return setting.DeploymentBranchPolicy{}, err
	}
	patternsNode, hasPatterns := entries["patterns"]
	switch {
	case mode == setting.DeploymentBranchPolicySelected && !hasPatterns:
		return setting.DeploymentBranchPolicy{}, invalid(n, path, `mode "selected" requires patterns`)
	case mode != setting.DeploymentBranchPolicySelected && hasPatterns:
		return setting.DeploymentBranchPolicy{}, invalid(patternsNode, path+".patterns", `patterns is allowed only when mode is "selected"; got mode %q`, mode)
	case !hasPatterns:
		return setting.DeploymentBranchPolicy{Mode: mode}, nil
	}
	patterns, err := d.deploymentPatterns(patternsNode, path+".patterns")
	if err != nil {
		return setting.DeploymentBranchPolicy{}, err
	}
	return setting.DeploymentBranchPolicy{Mode: mode, Patterns: patterns}, nil
}

// deploymentPatterns は、個別パターンの一覧を宣言の順のまま返す。
// 空のシーケンスは「個別パターンなし」の期待値で、省略と区別するため、空でも nil にしない。
func (d document) deploymentPatterns(n *yaml.Node, path string) ([]setting.DeploymentPattern, error) {
	items, err := d.sequenceContent(n, path)
	if err != nil {
		return nil, err
	}
	patterns := make([]setting.DeploymentPattern, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		pattern, err := d.deploymentPattern(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j := slices.Index(patterns, pattern); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate pattern %s %q; same as %s[%d]", pattern.Type, pattern.Name, path, j)
		}
		patterns = append(patterns, pattern)
	}
	return patterns, nil
}

// deploymentPattern は、種類と名前の組である個別パターン 1 件を読む。
func (d document) deploymentPattern(n *yaml.Node, path string) (setting.DeploymentPattern, error) {
	entries, err := d.mappingEntries(n, path, []string{"type", "name"}, nil)
	if err != nil {
		return setting.DeploymentPattern{}, err
	}
	patternType, err := enumValue(d, entries["type"], path+".type", setting.ParseDeploymentPatternType, "branch or tag")
	if err != nil {
		return setting.DeploymentPattern{}, err
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return setting.DeploymentPattern{}, err
	}
	if name == "" || strings.TrimSpace(name) != name {
		return setting.DeploymentPattern{}, invalid(entries["name"], namePath, "must not be empty or have leading or trailing whitespace; got %q", name)
	}
	if strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' }) {
		return setting.DeploymentPattern{}, invalid(entries["name"], namePath, "must not contain ASCII spaces or C0 control characters; got %q", name)
	}
	return setting.DeploymentPattern{Type: patternType, Name: name}, nil
}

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

// variables は、変数の宣言の並びを宣言の順のまま読む。
// 宣言の名前は英小文字を含まないため、同じ変数を指す二つの名前は綴りも同じになり、重複は == で判定できる。
func (d document) variables(n *yaml.Node, path string) ([]VariableDeclaration, error) {
	items, err := d.sequenceItems(n, path)
	if err != nil {
		return nil, err
	}
	declarations := make([]VariableDeclaration, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		declaration, err := d.variable(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(declarations, func(seen VariableDeclaration) bool { return seen.Name == declaration.Name }); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate name %q; same as %s[%d]", declaration.Name.String(), path, j)
		}
		declarations = append(declarations, declaration)
	}
	return declarations, nil
}

// variable は、存在し値を伴うこと (value) か、存在しないこと (state: absent) を宣言する一つの変数を読む。
// 判定は、キーの集合、name、state、組み合わせ、value の順に行い、削除は state: absent だけが表す。
// value の書き忘れや null、空文字列は削除にならず、value の誤りとして拒否する。
func (d document) variable(n *yaml.Node, path string) (VariableDeclaration, error) {
	entries, err := d.mappingEntries(n, path, []string{"name"}, []string{"value", "state"})
	if err != nil {
		return VariableDeclaration{}, err
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return VariableDeclaration{}, err
	}
	variableName, err := setting.ParseVariableName(name)
	if err != nil {
		return VariableDeclaration{}, invalid(entries["name"], namePath, "%v; got %q", err, name)
	}
	stateNode, hasState := entries["state"]
	valueNode, hasValue := entries["value"]
	if hasState {
		if err := d.declaredAbsence(stateNode, path+".state"); err != nil {
			return VariableDeclaration{}, err
		}
		if hasValue {
			return VariableDeclaration{}, invalid(valueNode, path+".value", `value is not allowed when state is "absent"`)
		}
		return VariableDeclaration{Name: variableName, Desired: setting.Absent()}, nil
	}
	if err := d.requireKeys(n, path, entries, []string{"value"}); err != nil {
		return VariableDeclaration{}, err
	}
	valuePath := path + ".value"
	value, err := d.quotableStringValue(valueNode, valuePath)
	if err != nil {
		return VariableDeclaration{}, err
	}
	// GitHub は空文字列の値の作成も更新も拒否する (YAML 設定仕様の変数の値)
	if value == "" {
		return VariableDeclaration{}, invalid(valueNode, valuePath, "must not be an empty string")
	}
	return VariableDeclaration{Name: variableName, Desired: setting.VariableValue(value)}, nil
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

// isClaimKey は、s が claim key の形式 (空でなく、ASCII の英数字と _ だけ) かを返す。
func isClaimKey(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'
	})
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

// boolField は、general の真偽値のキーと、読んだ値を書き込む先の組。
type boolField struct {
	key string
	dst **bool
}

// general は general の設定を読む。マージ方式の組み合わせの規則は 3 つの値で決まるため、すべての値の誤りを先に示す。
// 誤りは YAML 設定仕様の General の表の並びで示すため、真偽値の設定を、表で間に挟まるほかの設定の前後に分けて読む。
func (d document) general(n *yaml.Node, path string) (General, error) {
	entries, err := d.mappingEntries(n, path, nil, []string{"delete_branch_on_merge", "allow_auto_merge", "allow_squash_merge", "allow_merge_commit", "allow_rebase_merge", "allow_update_branch", "squash_merge_commit", "merge_commit", "has_issues", "has_projects", "has_wiki", "web_commit_signoff_required", "description", "homepage", "topics", "is_template", "has_pull_requests", "pull_request_creation_policy"})
	if err != nil {
		return General{}, err
	}
	var general General
	if err := d.boolFields(entries, path, []boolField{
		{"delete_branch_on_merge", &general.DeleteBranchOnMerge},
		{"allow_auto_merge", &general.AllowAutoMerge},
		{"allow_squash_merge", &general.AllowSquashMerge},
		{"allow_merge_commit", &general.AllowMergeCommit},
		{"allow_rebase_merge", &general.AllowRebaseMerge},
		{"allow_update_branch", &general.AllowUpdateBranch},
	}); err != nil {
		return General{}, err
	}
	if value, ok := entries["squash_merge_commit"]; ok {
		v, err := d.squashMergeCommit(value, path+".squash_merge_commit")
		if err != nil {
			return General{}, err
		}
		general.SquashMergeCommit = &v
	}
	if value, ok := entries["merge_commit"]; ok {
		v, err := d.mergeCommit(value, path+".merge_commit")
		if err != nil {
			return General{}, err
		}
		general.MergeCommit = &v
	}
	if err := d.boolFields(entries, path, []boolField{
		{"has_issues", &general.HasIssues},
		{"has_projects", &general.HasProjects},
		{"has_wiki", &general.HasWiki},
		{"web_commit_signoff_required", &general.WebCommitSignoffRequired},
	}); err != nil {
		return General{}, err
	}
	if value, ok := entries["description"]; ok {
		v, err := d.freeFormValue(value, path+".description", validateDescription)
		if err != nil {
			return General{}, err
		}
		general.Description = &v
	}
	if value, ok := entries["homepage"]; ok {
		v, err := d.freeFormValue(value, path+".homepage", validateHomepage)
		if err != nil {
			return General{}, err
		}
		general.Homepage = &v
	}
	if value, ok := entries["topics"]; ok {
		if general.Topics, err = d.topicsValue(value, path+".topics"); err != nil {
			return General{}, err
		}
	}
	if err := d.boolFields(entries, path, []boolField{{"is_template", &general.IsTemplate}, {"has_pull_requests", &general.HasPullRequests}}); err != nil {
		return General{}, err
	}
	if value, ok := entries["pull_request_creation_policy"]; ok {
		v, err := enumValue(d, value, path+".pull_request_creation_policy", setting.ParsePullRequestCreationPolicy, "all or collaborators_only")
		if err != nil {
			return General{}, err
		}
		general.PullRequestCreationPolicy = &v
	}
	if disablesEveryMergeMethod(general) {
		return General{}, invalid(n, path, "allow_squash_merge, allow_merge_commit, and allow_rebase_merge cannot all be false; GitHub requires at least one merge method")
	}
	return general, nil
}

// boolFields は、entries にある fields のキーを並びの順に真偽値として読み、最初の誤りを返す。
func (d document) boolFields(entries map[string]*yaml.Node, path string, fields []boolField) error {
	for _, field := range fields {
		value, ok := entries[field.key]
		if !ok {
			continue
		}
		v, err := d.boolValue(value, path+"."+field.key)
		if err != nil {
			return err
		}
		*field.dst = &v
	}
	return nil
}

// squashMergeCommit は squash merge のコミットメッセージの設定グループを読む。必須のキーと誤りを示す順は YAML 設定仕様の General が定める。
func (d document) squashMergeCommit(n *yaml.Node, path string) (setting.SquashMergeCommitDefault, error) {
	entries, err := d.mappingEntries(n, path, []string{"title", "message"}, nil)
	if err != nil {
		return setting.SquashMergeCommitDefault{}, err
	}
	title, err := enumValue(d, entries["title"], path+".title", setting.ParseSquashMergeCommitTitle, "PR_TITLE or COMMIT_OR_PR_TITLE")
	if err != nil {
		return setting.SquashMergeCommitDefault{}, err
	}
	message, err := enumValue(d, entries["message"], path+".message", setting.ParseSquashMergeCommitMessage, "PR_BODY, COMMIT_MESSAGES, or BLANK")
	if err != nil {
		return setting.SquashMergeCommitDefault{}, err
	}
	declared := setting.SquashMergeCommitDefault{Title: title, Message: message}
	accepted := setting.AcceptedSquashMergeCommitDefaults()
	if !slices.Contains(accepted, declared) {
		combinations := make([]string, len(accepted))
		for i, a := range accepted {
			combinations[i] = fmt.Sprintf("%s with %s", a.Title, a.Message)
		}
		return setting.SquashMergeCommitDefault{}, invalid(n, path, "title %s cannot be declared with message %s; GitHub accepts %s", title, message, joinAlternatives(combinations))
	}
	return declared, nil
}

// mergeCommit は merge commit のコミットメッセージの設定グループを読む。規則は squashMergeCommit と同じで、値の列挙と受け付ける組み合わせが異なる。
func (d document) mergeCommit(n *yaml.Node, path string) (setting.MergeCommitDefault, error) {
	entries, err := d.mappingEntries(n, path, []string{"title", "message"}, nil)
	if err != nil {
		return setting.MergeCommitDefault{}, err
	}
	title, err := enumValue(d, entries["title"], path+".title", setting.ParseMergeCommitTitle, "PR_TITLE or MERGE_MESSAGE")
	if err != nil {
		return setting.MergeCommitDefault{}, err
	}
	message, err := enumValue(d, entries["message"], path+".message", setting.ParseMergeCommitMessage, "PR_BODY, PR_TITLE, or BLANK")
	if err != nil {
		return setting.MergeCommitDefault{}, err
	}
	declared := setting.MergeCommitDefault{Title: title, Message: message}
	accepted := setting.AcceptedMergeCommitDefaults()
	if !slices.Contains(accepted, declared) {
		combinations := make([]string, len(accepted))
		for i, a := range accepted {
			combinations[i] = fmt.Sprintf("%s with %s", a.Title, a.Message)
		}
		return setting.MergeCommitDefault{}, invalid(n, path, "title %s cannot be declared with message %s; GitHub accepts %s", title, message, joinAlternatives(combinations))
	}
	return declared, nil
}

// joinAlternatives は、3 つ以上の選択肢を「A, B, or C」の形に連ねる。
func joinAlternatives(items []string) string {
	last := len(items) - 1
	return strings.Join(items[:last], ", ") + ", or " + items[last]
}

// disablesEveryMergeMethod は、3 つのマージ方式をすべて宣言し、すべて false としているかを返す。
// GitHub はこの状態を受け付けないため (YAML 設定仕様の General)、観測によらず拒否する。
func disablesEveryMergeMethod(general General) bool {
	desired := DesiredState{General: general}
	for _, key := range setting.MergeMethods() {
		if v, ok := desired.value(key); !ok || v.Bool() {
			return false
		}
	}
	return true
}

// security は security の設定を読んで desired に入れる。組み合わせの規則は 2 つの値で決まるため、すべての値の誤りを先に示す。
func (d document) security(n *yaml.Node, path string, desired *DesiredState) error {
	entries, err := d.mappingEntries(n, path, nil, []string{"dependabot_alerts", "dependabot_security_updates", "secret_scanning", "secret_scanning_push_protection", "private_vulnerability_reporting", "code_scanning_default_setup"})
	if err != nil {
		return err
	}
	for _, field := range []struct {
		key string
		dst **bool
	}{
		{"dependabot_alerts", &desired.Dependabot.Alerts},
		{"dependabot_security_updates", &desired.Dependabot.SecurityUpdates},
		{"secret_scanning", &desired.SecretScanning.Enabled},
		{"secret_scanning_push_protection", &desired.SecretScanning.PushProtection},
		{"private_vulnerability_reporting", &desired.PrivateVulnerabilityReporting.Enabled},
	} {
		value, ok := entries[field.key]
		if !ok {
			continue
		}
		v, err := d.boolValue(value, path+"."+field.key)
		if err != nil {
			return err
		}
		*field.dst = &v
	}
	if value, ok := entries["code_scanning_default_setup"]; ok {
		if desired.CodeScanningDefaultSetup, err = d.codeScanningDefaultSetup(value, path+".code_scanning_default_setup"); err != nil {
			return err
		}
	}
	for _, dependency := range setting.Dependencies() {
		if disablesPrerequisiteOfEnabled(*desired, dependency) {
			return invalid(n, path, "%s false cannot be declared with %s true", dependency.Prerequisite.DeclaredKeyName(), dependency.Dependent.DeclaredKeyName())
		}
	}
	if value, ok := entries["code_scanning_default_setup"]; ok && declaresSettingsUnderNotConfiguredState(desired.CodeScanningDefaultSetup) {
		return invalid(value, path+".code_scanning_default_setup", "state not-configured cannot be declared with languages, query_suite, or threat_model")
	}
	return nil
}

// codeScanningDefaultSetup は、CodeQL Default setup を読む。4つのキーはどれも省略できる。空のマッピングは mappingEntries が拒否する。
// 組み合わせの規則は、security がほかの組み合わせの規則と並べて、すべての値の誤りのあとに確かめる。
func (d document) codeScanningDefaultSetup(n *yaml.Node, path string) (CodeScanningDefaultSetup, error) {
	entries, err := d.mappingEntries(n, path, nil, []string{"state", "languages", "query_suite", "threat_model"})
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	var setup CodeScanningDefaultSetup
	if value, ok := entries["state"]; ok {
		state, err := enumValue(d, value, path+".state", setting.ParseCodeScanningDefaultSetupState, "configured or not-configured")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.State = &state
	}
	if value, ok := entries["languages"]; ok {
		if setup.Languages, err = d.languagesValue(value, path+".languages"); err != nil {
			return CodeScanningDefaultSetup{}, err
		}
	}
	if value, ok := entries["query_suite"]; ok {
		suite, err := enumValue(d, value, path+".query_suite", setting.ParseCodeScanningQuerySuite, "default or extended")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.QuerySuite = &suite
	}
	if value, ok := entries["threat_model"]; ok {
		model, err := enumValue(d, value, path+".threat_model", setting.ParseCodeScanningThreatModel, "remote or remote_and_local")
		if err != nil {
			return CodeScanningDefaultSetup{}, err
		}
		setup.ThreatModel = &model
	}
	return setup, nil
}

// declaresSettingsUnderNotConfiguredState は、state を not-configured とし、状態の下位の設定 (解析する言語、Query suite、Threat model) のどれかを宣言しているかを返す。
// 未構成の Default setup は3設定を保存せず、宣言した値を実現できないため (YAML 設定仕様の Security) 拒否する。
func declaresSettingsUnderNotConfiguredState(setup CodeScanningDefaultSetup) bool {
	notConfigured := setup.State != nil && *setup.State == setting.CodeScanningDefaultSetupNotConfigured
	return notConfigured && (setup.Languages != nil || setup.QuerySuite != nil || setup.ThreatModel != nil)
}

// disablesPrerequisiteOfEnabled は、設定の依存関係 d の前提の設定を false、依存する設定を有効と宣言しているかを返す。
// GitHub はこの状態を保てないため (YAML 設定仕様の Security)、どの設定の依存関係でも拒否する。
func disablesPrerequisiteOfEnabled(desired DesiredState, d setting.Dependency) bool {
	prerequisite, ok := desired.value(d.Prerequisite)
	if !ok || prerequisite.Bool() {
		return false
	}
	dependent, ok := desired.value(d.Dependent)
	return ok && !dependent.Equal(d.DisabledDependent)
}
