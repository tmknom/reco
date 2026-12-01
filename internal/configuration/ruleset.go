package configuration

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// rulesetValueKeys は、Ruleset の値を構成する 5 つのキーを、誤りを示す順に並べる。
var rulesetValueKeys = []string{"target", "enforcement", "conditions", "bypass_actors", "rules"}

// rulesets は、Ruleset の宣言の並びを宣言の順のまま読む。
// 同じ Ruleset とみなす名前の宣言は一つに限る。GitHub は名前の英字の大小を区別しないため、大小だけが違う名前も重複にする。
func (d document) rulesets(n *yaml.Node, path string) ([]RulesetDeclaration, error) {
	items, err := d.sequenceItems(n, path)
	if err != nil {
		return nil, err
	}
	declarations := make([]RulesetDeclaration, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		declaration, err := d.ruleset(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(declarations, func(seen RulesetDeclaration) bool { return seen.Name.EqualFold(declaration.Name) }); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate name %q; same as %s[%d] (compared ignoring letter case)", declaration.Name.String(), path, j)
		}
		declarations = append(declarations, declaration)
	}
	return declarations, nil
}

// ruleset は、存在し値を伴うこと (値の 5 つのキー) か、存在しないこと (state: absent) を宣言する一つの Ruleset を読む。
// 判定は、キーの集合、name、state、組み合わせ、target、enforcement、conditions、bypass_actors、rules の順に行い、削除は state: absent だけが表す。
// state を書かない要素は 5 つのキーがどれも必須で、省略を補わない。欠落は state: absent を案内せず、キーの書き忘れを削除にしない。
func (d document) ruleset(n *yaml.Node, path string) (RulesetDeclaration, error) {
	entries, err := d.mappingEntries(n, path, []string{"name"}, slices.Concat(rulesetValueKeys, []string{"state"}))
	if err != nil {
		return RulesetDeclaration{}, err
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return RulesetDeclaration{}, err
	}
	rulesetName, err := setting.ParseRulesetName(name)
	if err != nil {
		return RulesetDeclaration{}, invalid(entries["name"], namePath, "%v; got %q", err, name)
	}
	if stateNode, hasState := entries["state"]; hasState {
		if err := d.declaredAbsence(stateNode, path+".state"); err != nil {
			return RulesetDeclaration{}, err
		}
		// 組み合わせによって使われない値は、中身を読まずに、書かれたキーのうち rulesetValueKeys の並びで最初のものの位置で拒否する
		for _, key := range rulesetValueKeys {
			if valueNode, ok := entries[key]; ok {
				return RulesetDeclaration{}, invalid(valueNode, path+"."+key, `%s is not allowed when state is "absent"`, key)
			}
		}
		return RulesetDeclaration{Name: rulesetName, Desired: setting.Absent()}, nil
	}
	if err := d.requireKeys(n, path, entries, rulesetValueKeys); err != nil {
		return RulesetDeclaration{}, err
	}
	var ruleset setting.Ruleset
	if ruleset.Target, err = enumValue(d, entries["target"], path+".target", setting.ParseRulesetTarget, "branch or tag"); err != nil {
		return RulesetDeclaration{}, err
	}
	if ruleset.Enforcement, err = d.rulesetEnforcement(entries["enforcement"], path+".enforcement"); err != nil {
		return RulesetDeclaration{}, err
	}
	if ruleset.Conditions, err = d.rulesetConditions(entries["conditions"], path+".conditions", ruleset.Target); err != nil {
		return RulesetDeclaration{}, err
	}
	if ruleset.BypassActors, err = d.bypassActors(entries["bypass_actors"], path+".bypass_actors", ruleset.Target); err != nil {
		return RulesetDeclaration{}, err
	}
	if ruleset.Rules, err = d.rulesetRules(entries["rules"], path+".rules", ruleset.Target); err != nil {
		return RulesetDeclaration{}, err
	}
	return RulesetDeclaration{Name: rulesetName, Desired: setting.RulesetValue(ruleset)}, nil
}

// rulesetEnforcement は、取り得る値のうち宣言で受け付ける active と disabled だけを受理する。
// evaluate は show が表示し得る値のため、そのまま書いた利用者に拒否の理由を添える。
func (d document) rulesetEnforcement(n *yaml.Node, path string) (setting.RulesetEnforcement, error) {
	s, err := d.stringValue(n, path)
	if err != nil {
		return "", err
	}
	switch enforcement, _ := setting.ParseRulesetEnforcement(s); enforcement {
	case setting.RulesetEnforcementActive, setting.RulesetEnforcementDisabled:
		return enforcement, nil
	case setting.RulesetEnforcementEvaluate:
		return "", invalid(n, path, "must be active or disabled; got %q; GitHub rejects evaluate for repositories owned by personal accounts", s)
	}
	return "", invalid(n, path, "must be active or disabled; got %q", s)
}

// rulesetConditions は、ref_name だけを持つ対象の条件を読む。ref_name は include と exclude の両方を持つ。
func (d document) rulesetConditions(n *yaml.Node, path string, target setting.RulesetTarget) (setting.RulesetConditions, error) {
	entries, err := d.mappingEntries(n, path, []string{"ref_name"}, nil)
	if err != nil {
		return setting.RulesetConditions{}, err
	}
	refNamePath := path + ".ref_name"
	refName, err := d.mappingEntries(entries["ref_name"], refNamePath, []string{"include", "exclude"}, nil)
	if err != nil {
		return setting.RulesetConditions{}, err
	}
	include, err := d.refNamePatterns(refName["include"], refNamePath+".include", target)
	if err != nil {
		return setting.RulesetConditions{}, err
	}
	exclude, err := d.refNamePatterns(refName["exclude"], refNamePath+".exclude", target)
	if err != nil {
		return setting.RulesetConditions{}, err
	}
	return setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: include, Exclude: exclude}}, nil
}

// refNamePatterns は、target の Ruleset の ref_name のパターンの並びを宣言の順のまま返す。
// 空や前後の空白、重複の規則は patterns_allowed と同じで、パターンの形の誤りは空や前後の空白より後、重複より先に示す。
// パターンは大文字小文字を区別して比べる。
func (d document) refNamePatterns(n *yaml.Node, path string, target setting.RulesetTarget) ([]string, error) {
	return d.uniqueStrings(n, path, "pattern", func(item *yaml.Node, itemPath, pattern string) error {
		if err := checkRefNamePattern(target, pattern); err != nil {
			return invalid(item, itemPath, "%v", err)
		}
		return nil
	})
}

// bypassActors は、Bypass の主体の並びを宣言の順のまま読む。空のシーケンスは「主体なし」の期待値で、空でも nil にしない。
// actor_type と actor_id が同じ主体は、bypass_mode が違っても一つに限る。DeployKey は actor_id を持たないため、二つ書けない。
func (d document) bypassActors(n *yaml.Node, path string, target setting.RulesetTarget) ([]setting.BypassActor, error) {
	items, err := d.sequenceContent(n, path)
	if err != nil {
		return nil, err
	}
	actors := make([]setting.BypassActor, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		actor, err := d.bypassActor(item, itemPath, target)
		if err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(actors, actor.SameActor); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate bypass actor %s; same as %s[%d]", bypassActorLabel(actor), path, j)
		}
		actors = append(actors, actor)
	}
	return actors, nil
}

// bypassActor は、Bypass の主体 1 件を読む。
// 判定は、キーの集合、actor_type、actor_id の有無の組み合わせ、actor_id の値、bypass_mode の順に行う。
// bypass_mode は、DeployKey の制限を target の制限より先に示す。DeployKey の制限は target によらず、より狭いため。
func (d document) bypassActor(n *yaml.Node, path string, target setting.RulesetTarget) (setting.BypassActor, error) {
	entries, err := d.mappingEntries(n, path, []string{"actor_type", "bypass_mode"}, []string{"actor_id"})
	if err != nil {
		return setting.BypassActor{}, err
	}
	actorType, err := enumValue(d, entries["actor_type"], path+".actor_type", setting.ParseBypassActorType, "RepositoryRole, User, Integration, or DeployKey")
	if err != nil {
		return setting.BypassActor{}, err
	}
	actorIDNode, hasActorID := entries["actor_id"]
	switch {
	case actorType == setting.BypassActorDeployKey && hasActorID:
		return setting.BypassActor{}, invalid(actorIDNode, path+".actor_id", `actor_id is not allowed when actor_type is "DeployKey"`)
	case actorType != setting.BypassActorDeployKey && !hasActorID:
		return setting.BypassActor{}, invalid(n, path, "actor_type %q requires actor_id", actorType)
	}
	var actorID int64
	if hasActorID {
		if actorID, err = d.actorID(actorIDNode, path+".actor_id", actorType); err != nil {
			return setting.BypassActor{}, err
		}
	}
	modePath := path + ".bypass_mode"
	mode, err := enumValue(d, entries["bypass_mode"], modePath, setting.ParseBypassMode, "always, pull_request, or exempt")
	if err != nil {
		return setting.BypassActor{}, err
	}
	switch {
	case actorType == setting.BypassActorDeployKey && mode != setting.BypassModeAlways:
		return setting.BypassActor{}, invalid(entries["bypass_mode"], modePath, `must be always when actor_type is "DeployKey"; got %q`, mode)
	case target == setting.RulesetTargetTag && mode == setting.BypassModePullRequest:
		return setting.BypassActor{}, invalid(entries["bypass_mode"], modePath, "must be always or exempt when target is %q; got %q", target, mode)
	}
	return setting.BypassActor{ActorType: actorType, ActorID: actorID, BypassMode: mode}, nil
}

// actorID は、DeployKey 以外の主体の actor_id を読む。
// RepositoryRole は GitHub が受け付ける 2、4、5 に限り、User と Integration は正の整数に限る。
func (d document) actorID(n *yaml.Node, path string, actorType setting.BypassActorType) (int64, error) {
	id, err := d.intValue(n, path)
	if err != nil {
		return 0, err
	}
	switch {
	case actorType == setting.BypassActorRepositoryRole && !slices.Contains([]int{2, 4, 5}, id):
		return 0, invalid(n, path, "must be 2, 4, or 5 when actor_type is %q; got %d", actorType, id)
	case id < 1:
		return 0, invalid(n, path, "must be a positive integer; got %d", id)
	}
	return int64(id), nil
}

// bypassActorLabel は、重複の誤りが示す主体の表記。DeployKey は actor_id を持たないため、種類だけを示す。
func bypassActorLabel(actor setting.BypassActor) string {
	if actor.ActorType == setting.BypassActorDeployKey {
		return string(actor.ActorType)
	}
	return fmt.Sprintf("%s %d", actor.ActorType, actor.ActorID)
}

// rulesetRules は、ルールの並びを宣言の順のまま読む。空のシーケンスは「ルールなし」の期待値で、空でも nil にしない。
// 同じ type のルールは、parameters が違っても一つに限る。
func (d document) rulesetRules(n *yaml.Node, path string, target setting.RulesetTarget) ([]setting.RulesetRule, error) {
	items, err := d.sequenceContent(n, path)
	if err != nil {
		return nil, err
	}
	rules := make([]setting.RulesetRule, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		rule, err := d.rulesetRule(item, itemPath, target)
		if err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(rules, func(seen setting.RulesetRule) bool { return seen.Type() == rule.Type() }); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate rule type %q; same as %s[%d]", rule.Type(), path, j)
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

// rulesetRule は、ルール 1 件を読む。
// 判定は、type、type と target の組み合わせ、parameters の有無の組み合わせ、parameters の中身の順に行う。
// target に合わない型は parameters を直しても解消しないため、parameters より先に示す。
func (d document) rulesetRule(n *yaml.Node, path string, target setting.RulesetTarget) (setting.RulesetRule, error) {
	entries, err := d.mappingEntries(n, path, []string{"type"}, []string{"parameters"})
	if err != nil {
		return setting.RulesetRule{}, err
	}
	typePath := path + ".type"
	ruleType, err := enumValue(d, entries["type"], typePath, setting.ParseRulesetRuleType, "pull_request, deletion, required_status_checks, non_fast_forward, required_signatures, required_linear_history, creation, update, required_deployments, or code_scanning")
	if err != nil {
		return setting.RulesetRule{}, err
	}
	if !ruleTypeAllowedOnTarget(ruleType, target) {
		return setting.RulesetRule{}, invalid(entries["type"], typePath, "type %q is not allowed when target is %q", ruleType, target)
	}
	parametersNode, hasParameters := entries["parameters"]
	parametersPath := path + ".parameters"
	takesParameters := ruleType.HasParameters()
	switch {
	case hasParameters && !takesParameters:
		return setting.RulesetRule{}, invalid(parametersNode, parametersPath, "parameters is not allowed when type is %q", ruleType)
	case !hasParameters && takesParameters:
		return setting.RulesetRule{}, invalid(n, path, "type %q requires parameters", ruleType)
	}
	return d.typedRulesetRule(ruleType, parametersNode, parametersPath)
}

// typedRulesetRule は、parameters の有無を確かめたルール型 ruleType のルールを、型が持つなら parametersNode を読んで作る。
// ルール型を足して case を足し忘れたことを lint の exhaustive が検出するよう、default を置かない。
func (d document) typedRulesetRule(ruleType setting.RulesetRuleType, parametersNode *yaml.Node, parametersPath string) (setting.RulesetRule, error) {
	switch ruleType {
	case setting.RulesetRuleDeletion:
		return setting.DeletionRule(), nil
	case setting.RulesetRuleNonFastForward:
		return setting.NonFastForwardRule(), nil
	case setting.RulesetRuleRequiredSignatures:
		return setting.RequiredSignaturesRule(), nil
	case setting.RulesetRuleRequiredLinearHistory:
		return setting.RequiredLinearHistoryRule(), nil
	case setting.RulesetRuleCreation:
		return setting.CreationRule(), nil
	case setting.RulesetRuleUpdate:
		return setting.UpdateRule(), nil
	case setting.RulesetRulePullRequest:
		parameters, err := d.pullRequestParameters(parametersNode, parametersPath)
		if err != nil {
			return setting.RulesetRule{}, err
		}
		return setting.PullRequestRule(parameters), nil
	case setting.RulesetRuleRequiredStatusChecks:
		parameters, err := d.requiredStatusChecksParameters(parametersNode, parametersPath)
		if err != nil {
			return setting.RulesetRule{}, err
		}
		return setting.RequiredStatusChecksRule(parameters), nil
	case setting.RulesetRuleRequiredDeployments:
		parameters, err := d.requiredDeploymentsParameters(parametersNode, parametersPath)
		if err != nil {
			return setting.RulesetRule{}, err
		}
		return setting.RequiredDeploymentsRule(parameters), nil
	case setting.RulesetRuleCodeScanning:
		parameters, err := d.codeScanningParameters(parametersNode, parametersPath)
		if err != nil {
			return setting.RulesetRule{}, err
		}
		return setting.CodeScanningRule(parameters), nil
	}
	return invariant.UnhandledCase[setting.RulesetRule](ruleType), nil
}

// pullRequestParameters は、pull_request のルールの 7 項目を読む。
// 判定は、キーの集合、承認数、4 つの真偽値、allowed_merge_methods、require_extra_approval_for_unattributed_changes の順に行う。
func (d document) pullRequestParameters(n *yaml.Node, path string) (setting.PullRequestParameters, error) {
	entries, err := d.mappingEntries(n, path, []string{
		"required_approving_review_count",
		"dismiss_stale_reviews_on_push",
		"require_code_owner_review",
		"require_last_push_approval",
		"required_review_thread_resolution",
		"allowed_merge_methods",
		"require_extra_approval_for_unattributed_changes",
	}, nil)
	if err != nil {
		return setting.PullRequestParameters{}, err
	}
	var parameters setting.PullRequestParameters
	countPath := path + ".required_approving_review_count"
	if parameters.RequiredApprovingReviewCount, err = d.intValue(entries["required_approving_review_count"], countPath); err != nil {
		return setting.PullRequestParameters{}, err
	}
	if count := parameters.RequiredApprovingReviewCount; count > 10 {
		return setting.PullRequestParameters{}, invalid(entries["required_approving_review_count"], countPath, "must be an integer from 0 to 10; got %d", count)
	}
	for _, field := range []struct {
		key string
		dst *bool
	}{
		{"dismiss_stale_reviews_on_push", &parameters.DismissStaleReviewsOnPush},
		{"require_code_owner_review", &parameters.RequireCodeOwnerReview},
		{"require_last_push_approval", &parameters.RequireLastPushApproval},
		{"required_review_thread_resolution", &parameters.RequiredReviewThreadResolution},
	} {
		if *field.dst, err = d.boolValue(entries[field.key], path+"."+field.key); err != nil {
			return setting.PullRequestParameters{}, err
		}
	}
	if parameters.AllowedMergeMethods, err = d.allowedMergeMethods(entries["allowed_merge_methods"], path+".allowed_merge_methods"); err != nil {
		return setting.PullRequestParameters{}, err
	}
	extraApprovalPath := path + ".require_extra_approval_for_unattributed_changes"
	if parameters.RequireExtraApprovalForUnattributedChanges, err = d.boolValue(entries["require_extra_approval_for_unattributed_changes"], extraApprovalPath); err != nil {
		return setting.PullRequestParameters{}, err
	}
	return parameters, nil
}

// allowedMergeMethods は、許すマージ方式の並びを宣言の順のまま読む。GitHub が空の並びを拒否するため、空を受け付けない。
// 集合として比べるため、同じ方式を二度書けない。誤りは要素ごとに、文字列であること、定義された方式であること、重複の順に示す。
func (d document) allowedMergeMethods(n *yaml.Node, path string) ([]setting.AllowedMergeMethod, error) {
	items, err := d.sequenceItems(n, path)
	if err != nil {
		return nil, err
	}
	methods := make([]setting.AllowedMergeMethod, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		method, err := enumValue(d, item, itemPath, setting.ParseAllowedMergeMethod, "merge, squash, or rebase")
		if err != nil {
			return nil, err
		}
		if j := slices.Index(methods, method); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate merge method %q; same as %s[%d]", method, path, j)
		}
		methods = append(methods, method)
	}
	return methods, nil
}

// requiredStatusChecksParameters は、required_status_checks のルールの 3 項目を読む。
// 判定は、キーの集合、チェック、strict_required_status_checks_policy、do_not_enforce_on_create の順に行う。
func (d document) requiredStatusChecksParameters(n *yaml.Node, path string) (setting.RequiredStatusChecksParameters, error) {
	entries, err := d.mappingEntries(n, path, []string{"required_status_checks", "strict_required_status_checks_policy", "do_not_enforce_on_create"}, nil)
	if err != nil {
		return setting.RequiredStatusChecksParameters{}, err
	}
	var parameters setting.RequiredStatusChecksParameters
	if parameters.RequiredStatusChecks, err = d.statusChecks(entries["required_status_checks"], path+".required_status_checks"); err != nil {
		return setting.RequiredStatusChecksParameters{}, err
	}
	strictPath := path + ".strict_required_status_checks_policy"
	if parameters.StrictRequiredStatusChecksPolicy, err = d.boolValue(entries["strict_required_status_checks_policy"], strictPath); err != nil {
		return setting.RequiredStatusChecksParameters{}, err
	}
	if parameters.DoNotEnforceOnCreate, err = d.boolValue(entries["do_not_enforce_on_create"], path+".do_not_enforce_on_create"); err != nil {
		return setting.RequiredStatusChecksParameters{}, err
	}
	return parameters, nil
}

// statusChecks は、チェックの並びを宣言の順のまま読む。空のシーケンスは「チェックなし」の期待値で、空でも nil にしない。
// context と integration_id の組が同じチェックは一つに限る。integration_id の省略も一つの値として比べる。
func (d document) statusChecks(n *yaml.Node, path string) ([]setting.StatusCheck, error) {
	items, err := d.sequenceContent(n, path)
	if err != nil {
		return nil, err
	}
	checks := make([]setting.StatusCheck, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		check, err := d.statusCheck(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j := slices.Index(checks, check); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate status check %s; same as %s[%d]", statusCheckLabel(check), path, j)
		}
		checks = append(checks, check)
	}
	return checks, nil
}

// statusCheck は、チェック 1 件を読む。context は空文字列だけを拒否し、前後の空白も大文字小文字も書いたとおりに持つ。
// GitHub が送ったとおりに保存するため、正規化すると宣言と観測が食い違う。
func (d document) statusCheck(n *yaml.Node, path string) (setting.StatusCheck, error) {
	entries, err := d.mappingEntries(n, path, []string{"context"}, []string{"integration_id"})
	if err != nil {
		return setting.StatusCheck{}, err
	}
	contextPath := path + ".context"
	context, err := d.stringValue(entries["context"], contextPath)
	if err != nil {
		return setting.StatusCheck{}, err
	}
	if context == "" {
		return setting.StatusCheck{}, invalid(entries["context"], contextPath, "must not be empty")
	}
	check := setting.StatusCheck{Context: context}
	if node, ok := entries["integration_id"]; ok {
		idPath := path + ".integration_id"
		id, err := d.intValue(node, idPath)
		if err != nil {
			return setting.StatusCheck{}, err
		}
		if id < 1 {
			return setting.StatusCheck{}, invalid(node, idPath, "must be a positive integer; got %d", id)
		}
		check.IntegrationID = int64(id)
	}
	return check, nil
}

// statusCheckLabel は、重複の誤りが示すチェックの表記。context は任意の文字を含み得るため、引用符で囲んでエスケープする。
func statusCheckLabel(check setting.StatusCheck) string {
	if check.IntegrationID == 0 {
		return strconv.Quote(check.Context)
	}
	return fmt.Sprintf("%q with integration_id %d", check.Context, check.IntegrationID)
}

// requiredDeploymentsParameters は、required_deployments のルールの required_deployment_environments を宣言の順のまま読む。
// 名前が存在するかは設定ファイルだけでは決まらないため、ここでは確かめず、変更計画の適用可能性で判断する。
func (d document) requiredDeploymentsParameters(n *yaml.Node, path string) (setting.RequiredDeploymentsParameters, error) {
	entries, err := d.mappingEntries(n, path, []string{"required_deployment_environments"}, nil)
	if err != nil {
		return setting.RequiredDeploymentsParameters{}, err
	}
	environments, err := d.uniqueStrings(entries["required_deployment_environments"], path+".required_deployment_environments", "environment", func(item *yaml.Node, itemPath, name string) error {
		if _, err := setting.ParseEnvironmentName(name); err != nil {
			return invalid(item, itemPath, "%v; got %q", err, name)
		}
		return nil
	})
	if err != nil {
		return setting.RequiredDeploymentsParameters{}, err
	}
	return setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: environments}, nil
}

// codeScanningParameters は、code_scanning のルールの code_scanning_tools を宣言の順のまま読む。
// 判定は、キーの集合、ツールの件数、ツールごとのキーと値、同じ tool の重複の順に行う。
func (d document) codeScanningParameters(n *yaml.Node, path string) (setting.CodeScanningParameters, error) {
	entries, err := d.mappingEntries(n, path, []string{"code_scanning_tools"}, nil)
	if err != nil {
		return setting.CodeScanningParameters{}, err
	}
	toolsPath := path + ".code_scanning_tools"
	items, err := d.sequenceContent(entries["code_scanning_tools"], toolsPath)
	if err != nil {
		return setting.CodeScanningParameters{}, err
	}
	if len(items) == 0 {
		return setting.CodeScanningParameters{}, invalid(entries["code_scanning_tools"], toolsPath, "must not be empty; GitHub requires at least one code scanning tool")
	}
	tools := make([]setting.CodeScanningTool, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", toolsPath, i)
		tool, err := d.codeScanningTool(item, itemPath)
		if err != nil {
			return setting.CodeScanningParameters{}, err
		}
		if j := slices.IndexFunc(tools, func(seen setting.CodeScanningTool) bool { return seen.Tool == tool.Tool }); j >= 0 {
			return setting.CodeScanningParameters{}, invalid(item, itemPath, "duplicate tool %q; same as %s[%d]", tool.Tool, toolsPath, j)
		}
		tools = append(tools, tool)
	}
	return setting.CodeScanningParameters{CodeScanningTools: tools}, nil
}

// codeScanningTool は、ツール 1 件を読む。tool は空文字列だけを拒否し、前後の空白も大文字小文字も書いたとおりに持つ。
// GitHub が送ったとおりに保存するため、正規化すると宣言と観測が食い違う。
func (d document) codeScanningTool(n *yaml.Node, path string) (setting.CodeScanningTool, error) {
	entries, err := d.mappingEntries(n, path, []string{"tool", "alerts_threshold", "security_alerts_threshold"}, nil)
	if err != nil {
		return setting.CodeScanningTool{}, err
	}
	toolPath := path + ".tool"
	name, err := d.stringValue(entries["tool"], toolPath)
	if err != nil {
		return setting.CodeScanningTool{}, err
	}
	if name == "" {
		return setting.CodeScanningTool{}, invalid(entries["tool"], toolPath, "must not be empty")
	}
	alerts, err := enumValue(d, entries["alerts_threshold"], path+".alerts_threshold", setting.ParseAlertsThreshold, "none, errors, errors_and_warnings, or all")
	if err != nil {
		return setting.CodeScanningTool{}, err
	}
	securityAlerts, err := enumValue(d, entries["security_alerts_threshold"], path+".security_alerts_threshold", setting.ParseSecurityAlertsThreshold,
		"none, critical, high_or_higher, medium_or_higher, or all")
	if err != nil {
		return setting.CodeScanningTool{}, err
	}
	return setting.CodeScanningTool{Tool: name, AlertsThreshold: alerts, SecurityAlertsThreshold: securityAlerts}, nil
}

// checkRefNamePattern は、target の Ruleset の宣言が pattern を受け付けないとき、その理由を返す。
// tag の ~DEFAULT_BRANCH は show が表示し得る値のため、書き写した利用者に拒否の理由を添える。
func checkRefNamePattern(target setting.RulesetTarget, pattern string) error {
	switch target {
	case setting.RulesetTargetBranch:
		if pattern != "~DEFAULT_BRANCH" && pattern != "~ALL" && !strings.HasPrefix(pattern, "refs/heads/") {
			return fmt.Errorf("must be ~DEFAULT_BRANCH, ~ALL, or start with refs/heads/ when target is %q; got %q", target, pattern)
		}
		return nil
	case setting.RulesetTargetTag:
		switch {
		case pattern == "~DEFAULT_BRANCH":
			return fmt.Errorf("must be ~ALL or start with refs/tags/ when target is %q; got %q; GitHub does not document what ~DEFAULT_BRANCH matches in a tag ruleset", target, pattern)
		case pattern != "~ALL" && !strings.HasPrefix(pattern, "refs/tags/"):
			return fmt.Errorf("must be ~ALL or start with refs/tags/ when target is %q; got %q", target, pattern)
		}
		return nil
	}
	return invariant.UnhandledCase[error](target)
}

// ruleTypeAllowedOnTarget は、ルール型 ruleType を target の Ruleset の宣言に書けるかを返す。
func ruleTypeAllowedOnTarget(ruleType setting.RulesetRuleType, target setting.RulesetTarget) bool {
	switch ruleType {
	case setting.RulesetRulePullRequest, setting.RulesetRuleCodeScanning:
		return target == setting.RulesetTargetBranch
	case setting.RulesetRuleDeletion, setting.RulesetRuleNonFastForward, setting.RulesetRuleRequiredStatusChecks,
		setting.RulesetRuleRequiredSignatures, setting.RulesetRuleRequiredLinearHistory, setting.RulesetRuleCreation, setting.RulesetRuleUpdate,
		setting.RulesetRuleRequiredDeployments:
		return true
	}
	return invariant.UnhandledCase[bool](ruleType)
}
