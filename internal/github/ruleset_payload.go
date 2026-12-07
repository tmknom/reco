package github

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// rulesetSummary は、Ruleset の一覧の要素のうち reco が読む ID と名前である。一覧の要素は値を持たないため、値は詳細で読む。
type rulesetSummary struct {
	id   observation.RulesetID
	name string
}

// rulesetSummaryPayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type rulesetSummaryPayload struct {
	ID   *int64  `json:"id"`
	Name *string `json:"name"`
}

// rulesetRequiredFields は、詳細の応答のうち欠落と null を取得契約に適合しない応答とするトップレベルのフィールドを、報告する順に並べる。
// target、conditions、rules は、公式の仕様が省略を許すため、ここに含めない。
var rulesetRequiredFields = []string{"id", "name", "enforcement", "bypass_actors"}

// decodeRulesetSummaries は Ruleset の一覧のすべての要素を、一覧の並びのまま読む。
// 詳細の要求を送る前に、すべての要素が取得契約に適合し、同じ名前が二つないことを確かめる（Rulesets の設計の読み取り要求）。
// 失敗の文言に Ruleset の名前を入れるのは、どの Ruleset で失敗したかを示す対象の識別子で、秘密情報ではないため。%q で制御文字をエスケープする。
func decodeRulesetSummaries(items []json.RawMessage) ([]rulesetSummary, error) {
	summaries := make([]rulesetSummary, len(items))
	seen := make(map[string]struct{}, len(items))
	for i, item := range items {
		p, fields, err := decodePayload[rulesetSummaryPayload](item)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
		}
		if err := requireFields(fields, "", required("id", p.ID), required("name", p.Name)); err != nil {
			return nil, err
		}
		if *p.Name == "" {
			return nil, fmt.Errorf("%w: unsupported value: name", observation.ErrUnexpectedResponse)
		}
		key := simpleFoldKey(*p.Name)
		if _, duplicate := seen[key]; duplicate {
			return nil, fmt.Errorf("%w: duplicate ruleset name %q", observation.ErrUnexpectedResponse, *p.Name)
		}
		seen[key] = struct{}{}
		summaries[i] = rulesetSummary{id: observation.RulesetID(*p.ID), name: *p.Name}
	}
	return summaries, nil
}

// decodeRuleset は Ruleset の詳細の応答本文を、値か、解釈しなかったもののどちらかを持つ観測結果に変換する。
// どの形を取得契約に適合しない応答とし、何を解釈しない部分とし、どの順に集めるかは、Rulesets の設計の取得契約と解釈しない部分に従う。
// 取得契約にないトップレベルのフィールドは読まない。取得契約に適合しない値は応答本文の一部のため、文言に入れない。
func decodeRuleset(data []byte) (observation.Ruleset, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return observation.Ruleset{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireKeys(fields, "", rulesetRequiredFields...); err != nil {
		return observation.Ruleset{}, err
	}
	id, err := decodeRequired[int64](fields["id"], "id")
	if err != nil {
		return observation.Ruleset{}, err
	}
	name, err := decodeRequired[string](fields["name"], "name")
	if err != nil {
		return observation.Ruleset{}, err
	}
	target, targetParts, err := decodeRulesetTarget(fields["target"])
	if err != nil {
		return observation.Ruleset{}, err
	}
	rawEnforcement, err := decodeRequired[string](fields["enforcement"], "enforcement")
	if err != nil {
		return observation.Ruleset{}, err
	}
	var enforcementParts []observation.UninterpretedPart
	enforcement, ok := setting.ParseRulesetEnforcement(rawEnforcement)
	if !ok {
		enforcementParts = append(enforcementParts, observation.UninterpretedPart{Kind: observation.UninterpretedEnforcement, Name: rawEnforcement})
	}
	conditions, conditionsParts, err := decodeRulesetConditions(fields["conditions"])
	if err != nil {
		return observation.Ruleset{}, err
	}
	actors, actorsParts, err := decodeBypassActors(fields["bypass_actors"])
	if err != nil {
		return observation.Ruleset{}, err
	}
	rules, rulesParts, err := decodeRulesetRules(fields["rules"])
	if err != nil {
		return observation.Ruleset{}, err
	}
	parts := slices.Concat(targetParts, enforcementParts, conditionsParts, actorsParts, rulesParts)
	if len(parts) > 0 {
		return observation.UninterpretedRuleset(observation.RulesetID(id), name, firstOfEachPart(parts)), nil
	}
	return observation.InterpretedRuleset(observation.RulesetID(id), name, setting.Ruleset{
		Target:       target,
		Enforcement:  enforcement,
		Conditions:   conditions,
		BypassActors: actors,
		Rules:        rules,
	}), nil
}

// decodeRulesetTarget は target を読む。
func decodeRulesetTarget(raw json.RawMessage) (setting.RulesetTarget, []observation.UninterpretedPart, error) {
	rawTarget, parts, err := decodeIfReturned[string](raw, "target")
	if err != nil || len(parts) > 0 {
		return "", parts, err
	}
	target, ok := setting.ParseRulesetTarget(rawTarget)
	if !ok {
		return "", []observation.UninterpretedPart{{Kind: observation.UninterpretedTarget, Name: rawTarget}}, nil
	}
	return target, nil, nil
}

// decodeRulesetConditions は conditions を読む。解釈しなかったキーは名前の順に並べる。
func decodeRulesetConditions(raw json.RawMessage) (setting.RulesetConditions, []observation.UninterpretedPart, error) {
	fields, parts, err := decodeIfReturned[map[string]json.RawMessage](raw, "conditions")
	if err != nil || len(parts) > 0 {
		return setting.RulesetConditions{}, parts, err
	}
	var conditions setting.RulesetConditions
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if key != "ref_name" {
			parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedConditionsKey, Name: key})
			continue
		}
		refName, refNameParts, err := decodeRefNameCondition(fields[key])
		if err != nil {
			return setting.RulesetConditions{}, nil, err
		}
		conditions.RefName = &refName
		parts = append(parts, refNameParts...)
	}
	return conditions, parts, nil
}

// decodeRefNameCondition は ref_name を読む。include と exclude 以外のキーは、ref_name の中のキーと分かる名前で持つ。
func decodeRefNameCondition(raw json.RawMessage) (setting.RefNameCondition, []observation.UninterpretedPart, error) {
	fields, err := decodeObject(raw, "conditions.ref_name")
	if err != nil {
		return setting.RefNameCondition{}, nil, err
	}
	include, includeParts, err := decodeRefNamePatterns(fields["include"], "conditions.ref_name.include")
	if err != nil {
		return setting.RefNameCondition{}, nil, err
	}
	exclude, excludeParts, err := decodeRefNamePatterns(fields["exclude"], "conditions.ref_name.exclude")
	if err != nil {
		return setting.RefNameCondition{}, nil, err
	}
	parts := slices.Concat(includeParts, excludeParts)
	for _, key := range unreadKeys(fields, "include", "exclude") {
		parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedConditionsKey, Name: "ref_name." + key})
	}
	return setting.RefNameCondition{Include: include, Exclude: exclude}, parts, nil
}

// decodeRefNamePatterns は include か exclude のパターンを、受け取った順のまま重複も残して読む。
// 要素を *string で受けるのは、null の要素を空文字列のパターンと読まないため。
func decodeRefNamePatterns(raw json.RawMessage, path string) ([]string, []observation.UninterpretedPart, error) {
	values, parts, err := decodeIfReturned[[]*string](raw, path)
	if err != nil || len(parts) > 0 {
		return nil, parts, err
	}
	patterns := make([]string, len(values))
	for i, v := range values {
		if v == nil {
			return nil, nil, fmt.Errorf("%w: unsupported value: %s", observation.ErrUnexpectedResponse, path)
		}
		patterns[i] = *v
	}
	return patterns, nil, nil
}

// decodeBypassActors は bypass_actors の要素を応答の順に読む。解釈しない部分を持つ要素は値にしない。
func decodeBypassActors(raw json.RawMessage) ([]setting.BypassActor, []observation.UninterpretedPart, error) {
	items, err := decodeRequired[[]json.RawMessage](raw, "bypass_actors")
	if err != nil {
		return nil, nil, err
	}
	actors := make([]setting.BypassActor, 0, len(items))
	var parts []observation.UninterpretedPart
	for _, item := range items {
		actor, actorParts, err := decodeBypassActor(item)
		if err != nil {
			return nil, nil, err
		}
		if len(actorParts) > 0 {
			parts = append(parts, actorParts...)
			continue
		}
		actors = append(actors, actor)
	}
	return actors, parts, nil
}

// decodeBypassActor は Bypass の一つの要素を読む。
// 扱わない actor_type の要素は、ほかの項目の形が主体の種類ごとに違い得るため、ほかの項目を確かめない。
func decodeBypassActor(raw json.RawMessage) (setting.BypassActor, []observation.UninterpretedPart, error) {
	fields, err := decodeObject(raw, "bypass_actors")
	if err != nil {
		return setting.BypassActor{}, nil, err
	}
	rawType, err := decodeRequired[string](fields["actor_type"], "bypass_actors.actor_type")
	if err != nil {
		return setting.BypassActor{}, nil, err
	}
	actorType, ok := setting.ParseBypassActorType(rawType)
	if !ok {
		return setting.BypassActor{}, []observation.UninterpretedPart{{Kind: observation.UninterpretedBypassActorType, Name: rawType}}, nil
	}
	actorID, idParts, err := decodeBypassActorID(actorType, fields["actor_id"])
	if err != nil {
		return setting.BypassActor{}, nil, err
	}
	mode, modeParts, err := decodeBypassMode(fields["bypass_mode"])
	if err != nil {
		return setting.BypassActor{}, nil, err
	}
	parts := slices.Concat(idParts, modeParts)
	for _, key := range unreadKeys(fields, "actor_type", "actor_id", "bypass_mode") {
		parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedBypassActorKey, Name: key})
	}
	return setting.BypassActor{ActorType: actorType, ActorID: actorID, BypassMode: mode}, parts, nil
}

// decodeBypassActorID は主体の種類ごとに actor_id を読む。DeployKey は ID を持たないため、ID を 0 とする。
func decodeBypassActorID(actorType setting.BypassActorType, raw json.RawMessage) (int64, []observation.UninterpretedPart, error) {
	switch actorType {
	case setting.BypassActorDeployKey:
		if !isAbsent(raw) {
			return 0, nil, fmt.Errorf("%w: unsupported value: bypass_actors.actor_id", observation.ErrUnexpectedResponse)
		}
		return 0, nil, nil
	case setting.BypassActorRepositoryRole, setting.BypassActorUser, setting.BypassActorIntegration:
		return decodeIfReturned[int64](raw, "bypass_actors.actor_id")
	}
	return invariant.UnhandledCase[int64](actorType), nil, nil
}

// decodeBypassMode は bypass_mode を読む。
func decodeBypassMode(raw json.RawMessage) (setting.BypassMode, []observation.UninterpretedPart, error) {
	rawMode, parts, err := decodeIfReturned[string](raw, "bypass_actors.bypass_mode")
	if err != nil || len(parts) > 0 {
		return "", parts, err
	}
	mode, ok := setting.ParseBypassMode(rawMode)
	if !ok {
		return "", []observation.UninterpretedPart{{Kind: observation.UninterpretedBypassMode, Name: rawMode}}, nil
	}
	return mode, nil, nil
}

// decodeRulesetRules は rules の要素を応答の順に読む。解釈しない部分を持つ要素は値にしない。
func decodeRulesetRules(raw json.RawMessage) ([]setting.RulesetRule, []observation.UninterpretedPart, error) {
	items, parts, err := decodeIfReturned[[]json.RawMessage](raw, "rules")
	if err != nil || len(parts) > 0 {
		return nil, parts, err
	}
	rules := make([]setting.RulesetRule, 0, len(items))
	for _, item := range items {
		rule, ruleParts, err := decodeRulesetRule(item)
		if err != nil {
			return nil, nil, err
		}
		if len(ruleParts) > 0 {
			parts = append(parts, ruleParts...)
			continue
		}
		rules = append(rules, rule)
	}
	return rules, parts, nil
}

// decodeRulesetRule はルールの一つの要素を読む。扱わないルール型の要素は、パラメータの形が型ごとに違うため、ほかの項目を確かめない。
func decodeRulesetRule(raw json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	fields, err := decodeObject(raw, "rules")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	rawType, err := decodeRequired[string](fields["type"], "rules.type")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	ruleType, ok := setting.ParseRulesetRuleType(rawType)
	if !ok {
		return setting.RulesetRule{}, []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: rawType}}, nil
	}
	return decodeHandledRulesetRule(ruleType, fields)
}

// decodeHandledRulesetRule は、reco が解釈するルール型 ruleType の要素 fields を読む。
func decodeHandledRulesetRule(ruleType setting.RulesetRuleType, fields map[string]json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	switch ruleType {
	case setting.RulesetRulePullRequest:
		return decodeRuleWithParameters(ruleType, fields, decodePullRequestRule)
	case setting.RulesetRuleDeletion:
		return setting.DeletionRule(), ruleKeyParts(fields, ruleType, "type"), nil
	case setting.RulesetRuleNonFastForward:
		return setting.NonFastForwardRule(), ruleKeyParts(fields, ruleType, "type"), nil
	case setting.RulesetRuleRequiredSignatures:
		return setting.RequiredSignaturesRule(), ruleKeyParts(fields, ruleType, "type"), nil
	case setting.RulesetRuleRequiredLinearHistory:
		return setting.RequiredLinearHistoryRule(), ruleKeyParts(fields, ruleType, "type"), nil
	case setting.RulesetRuleCreation:
		return setting.CreationRule(), ruleKeyParts(fields, ruleType, "type"), nil
	case setting.RulesetRuleUpdate:
		return setting.UpdateRule(), ruleKeyParts(fields, ruleType, "type"), nil
	case setting.RulesetRuleRequiredStatusChecks:
		return decodeRuleWithParameters(ruleType, fields, decodeRequiredStatusChecksRule)
	case setting.RulesetRuleRequiredDeployments:
		return decodeRuleWithParameters(ruleType, fields, decodeRequiredDeploymentsRule)
	case setting.RulesetRuleCodeScanning:
		return decodeRuleWithParameters(ruleType, fields, decodeCodeScanningRule)
	}
	return invariant.UnhandledCase[setting.RulesetRule](ruleType), nil, nil
}

// decodeRuleWithParameters は、パラメータを持つルール型 ruleType の要素 fields を、parameters を型ごとの decode に渡して読む。
func decodeRuleWithParameters(
	ruleType setting.RulesetRuleType,
	fields map[string]json.RawMessage,
	decode func(parameters map[string]json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error),
) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	parameters, notReturned, err := decodeIfReturned[map[string]json.RawMessage](fields["parameters"], "rules.parameters")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	keyParts := ruleKeyParts(fields, ruleType, "type", "parameters")
	if len(notReturned) > 0 {
		return setting.RulesetRule{}, slices.Concat(keyParts, notReturned), nil
	}
	rule, parameterParts, err := decode(parameters)
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	return rule, slices.Concat(keyParts, parameterParts), nil
}

// decodePullRequestRule は pull_request のルールのパラメータを読む。GitHub の API で必須の5項目は、欠けると値を作れないため、欠落を契約外の応答とする。
// 宣言できる allowed_merge_methods と require_extra_approval_for_unattributed_changes は、読めないときだけ解釈しない部分とする（Rulesets の設計の解釈しない部分）。
func decodePullRequestRule(parameters map[string]json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	count, err := decodeRequired[int](parameters["required_approving_review_count"], "rules.parameters.required_approving_review_count")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	var flags [4]bool
	for i, name := range []string{"dismiss_stale_reviews_on_push", "require_code_owner_review", "require_last_push_approval", "required_review_thread_resolution"} {
		if flags[i], err = decodeRequired[bool](parameters[name], "rules.parameters."+name); err != nil {
			return setting.RulesetRule{}, nil, err
		}
	}
	var unread []string
	methods, ok := decodeAllowedMergeMethods(parameters["allowed_merge_methods"])
	if !ok {
		unread = append(unread, "allowed_merge_methods")
	}
	extraApproval, ok := decodeOptional[bool](parameters["require_extra_approval_for_unattributed_changes"])
	if !ok {
		unread = append(unread, "require_extra_approval_for_unattributed_changes")
	}
	// 読めなかった allowed_merge_methods は方式を持たず、ルールを作ると PullRequestRule の不変条件を破るため、解釈しない部分があればルールを作らない
	parts := pullRequestParameterParts(parameters, unread)
	if len(parts) > 0 {
		return setting.RulesetRule{}, parts, nil
	}
	return setting.PullRequestRule(setting.PullRequestParameters{
		RequiredApprovingReviewCount:               count,
		DismissStaleReviewsOnPush:                  flags[0],
		RequireCodeOwnerReview:                     flags[1],
		RequireLastPushApproval:                    flags[2],
		RequiredReviewThreadResolution:             flags[3],
		AllowedMergeMethods:                        methods,
		RequireExtraApprovalForUnattributedChanges: extraApproval,
	}), nil, nil
}

// pullRequestParameterParts は、pull_request のパラメータのうち解釈しないものを、読めなかったパラメータ unread、required_reviewers、ほかのキーの名前の順で返す。
// 宣言できない required_reviewers を既定値のときだけ解釈できたとする理由は、Rulesets の設計の解釈しない部分にある。
func pullRequestParameterParts(parameters map[string]json.RawMessage, unread []string) []observation.UninterpretedPart {
	// 読めない値はゼロ値の空の配列になり、既定値の [] と区別できないため、読めたかも確かめる
	if reviewers, ok := decodeOptional[[]json.RawMessage](parameters["required_reviewers"]); !ok || len(reviewers) > 0 {
		unread = append(unread, "required_reviewers")
	}
	unread = append(unread, unreadKeys(parameters,
		"required_approving_review_count", "dismiss_stale_reviews_on_push", "require_code_owner_review", "require_last_push_approval", "required_review_thread_resolution",
		"allowed_merge_methods", "require_extra_approval_for_unattributed_changes", "required_reviewers")...)
	parts := make([]observation.UninterpretedPart, len(unread))
	for i, name := range unread {
		parts[i] = observation.UninterpretedPart{Kind: observation.UninterpretedRuleParameter, Rule: setting.RulesetRulePullRequest, Name: name}
	}
	return parts
}

// decodeRequiredStatusChecksRule は required_status_checks のルールのパラメータを読む。GitHub の API で必須の項目は、欠けると値を作れないため、欠落を契約外の応答とする。
// 宣言できる do_not_enforce_on_create は、どちらの値も値に含め、読めないときだけ解釈しない部分とする（Rulesets の設計の解釈しない部分）。
func decodeRequiredStatusChecksRule(parameters map[string]json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	items, err := decodeRequired[[]json.RawMessage](parameters["required_status_checks"], "rules.parameters.required_status_checks")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	strict, err := decodeRequired[bool](parameters["strict_required_status_checks_policy"], "rules.parameters.strict_required_status_checks_policy")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	checks := make([]setting.StatusCheck, len(items))
	var unread []string
	enforce, ok := decodeOptional[bool](parameters["do_not_enforce_on_create"])
	if !ok {
		unread = append(unread, "do_not_enforce_on_create")
	}
	for i, item := range items {
		check, checkUnread, err := decodeStatusCheck(item)
		if err != nil {
			return setting.RulesetRule{}, nil, err
		}
		checks[i] = check
		unread = append(unread, checkUnread...)
	}
	unread = append(unread, unreadKeys(parameters, "required_status_checks", "strict_required_status_checks_policy", "do_not_enforce_on_create")...)
	var parts []observation.UninterpretedPart
	for _, name := range unread {
		parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedRuleParameter, Rule: setting.RulesetRuleRequiredStatusChecks, Name: name})
	}
	return setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{
		RequiredStatusChecks:             checks,
		StrictRequiredStatusChecksPolicy: strict,
		DoNotEnforceOnCreate:             enforce,
	}), parts, nil
}

// decodeStatusCheck は、チェックの一つの要素を読み、解釈しなかったパラメータの名前を、integration_id、読まないキーの名前の順で返す。
// 解釈しなかったものの名前は、ref_name の中のキーと同じく、required_status_checks の中と分かる名前にする。
// integration_id は、キーがないことと null を区別する。GitHub は送らなかった integration_id を返さず、null と 0 を拒否したため、null と正の整数でない値の意味を定める根拠がない。
func decodeStatusCheck(raw json.RawMessage) (setting.StatusCheck, []string, error) {
	fields, err := decodeObject(raw, "rules.parameters.required_status_checks")
	if err != nil {
		return setting.StatusCheck{}, nil, err
	}
	checkContext, err := decodeRequired[string](fields["context"], "rules.parameters.required_status_checks.context")
	if err != nil {
		return setting.StatusCheck{}, nil, err
	}
	check := setting.StatusCheck{Context: checkContext}
	var unread []string
	if rawID, ok := fields["integration_id"]; ok {
		if id, ok := decodeOptional[int64](rawID); ok && id > 0 {
			check.IntegrationID = id
		} else {
			unread = append(unread, "required_status_checks.integration_id")
		}
	}
	for _, key := range unreadKeys(fields, "context", "integration_id") {
		unread = append(unread, "required_status_checks."+key)
	}
	return check, unread, nil
}

// decodeRequiredDeploymentsRule は required_deployments のルールのパラメータを読む。GitHub の API で必須の required_deployment_environments は、欠けると値を作れないため、欠落を契約外の応答とする。
// 名前は、存在しない Environment の名前も、宣言が受け付けない名前も、受け取ったまま値に含める（Rulesets の設計の解釈しない部分）。
// 要素を *string で受けるのは、null の要素を空文字列と読まないため。
func decodeRequiredDeploymentsRule(parameters map[string]json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	const environmentsPath = "rules.parameters.required_deployment_environments"
	names, err := decodeRequired[[]*string](parameters["required_deployment_environments"], environmentsPath)
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	environments := make([]string, len(names))
	for i, name := range names {
		if name == nil {
			return setting.RulesetRule{}, nil, fmt.Errorf("%w: unsupported value: %s", observation.ErrUnexpectedResponse, environmentsPath)
		}
		environments[i] = *name
	}
	var parts []observation.UninterpretedPart
	for _, name := range unreadKeys(parameters, "required_deployment_environments") {
		parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedRuleParameter, Rule: setting.RulesetRuleRequiredDeployments, Name: name})
	}
	return setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: environments}), parts, nil
}

// decodeCodeScanningRule は code_scanning のルールのパラメータを読む。GitHub の API で必須の項目は、欠けると値を作れないため、欠落を契約外の応答とする。
// 宣言できる2つのしきい値は、定義にない値のときだけ解釈しない部分とする（Rulesets の設計の解釈しない部分）。
func decodeCodeScanningRule(parameters map[string]json.RawMessage) (setting.RulesetRule, []observation.UninterpretedPart, error) {
	items, err := decodeRequired[[]json.RawMessage](parameters["code_scanning_tools"], "rules.parameters.code_scanning_tools")
	if err != nil {
		return setting.RulesetRule{}, nil, err
	}
	tools := make([]setting.CodeScanningTool, len(items))
	var unread []string
	for i, item := range items {
		tool, toolUnread, err := decodeCodeScanningTool(item)
		if err != nil {
			return setting.RulesetRule{}, nil, err
		}
		tools[i] = tool
		unread = append(unread, toolUnread...)
	}
	unread = append(unread, unreadKeys(parameters, "code_scanning_tools")...)
	var parts []observation.UninterpretedPart
	for _, name := range unread {
		parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedRuleParameter, Rule: setting.RulesetRuleCodeScanning, Name: name})
	}
	// 定義にないしきい値を持つツールでルールを作ると CodeScanningRule の不変条件を破るため、解釈しない部分があればルールを作らない
	if len(parts) > 0 {
		return setting.RulesetRule{}, parts, nil
	}
	return setting.CodeScanningRule(setting.CodeScanningParameters{CodeScanningTools: tools}), nil, nil
}

// decodeCodeScanningTool は、ツールの一つの要素を読み、解釈しなかったパラメータの名前を、alerts_threshold、security_alerts_threshold、読まないキーの名前の順で返す。
// 解釈しなかったものの名前は、required_status_checks のチェックと同じく、code_scanning_tools の中と分かる名前にする。
// tool は、存在しないツールの名前も、GitHub が作成で拒否する空文字列も受け取ったまま読む。どれも値として意味が定まるため（Rulesets の設計の解釈しない部分）。
func decodeCodeScanningTool(raw json.RawMessage) (setting.CodeScanningTool, []string, error) {
	const toolsPath = "rules.parameters.code_scanning_tools"
	fields, err := decodeObject(raw, toolsPath)
	if err != nil {
		return setting.CodeScanningTool{}, nil, err
	}
	name, err := decodeRequired[string](fields["tool"], toolsPath+".tool")
	if err != nil {
		return setting.CodeScanningTool{}, nil, err
	}
	rawAlerts, err := decodeRequired[string](fields["alerts_threshold"], toolsPath+".alerts_threshold")
	if err != nil {
		return setting.CodeScanningTool{}, nil, err
	}
	rawSecurityAlerts, err := decodeRequired[string](fields["security_alerts_threshold"], toolsPath+".security_alerts_threshold")
	if err != nil {
		return setting.CodeScanningTool{}, nil, err
	}
	var unread []string
	alerts, ok := setting.ParseAlertsThreshold(rawAlerts)
	if !ok {
		unread = append(unread, "code_scanning_tools.alerts_threshold")
	}
	securityAlerts, ok := setting.ParseSecurityAlertsThreshold(rawSecurityAlerts)
	if !ok {
		unread = append(unread, "code_scanning_tools.security_alerts_threshold")
	}
	for _, key := range unreadKeys(fields, "tool", "alerts_threshold", "security_alerts_threshold") {
		unread = append(unread, "code_scanning_tools."+key)
	}
	return setting.CodeScanningTool{Tool: name, AlertsThreshold: alerts, SecurityAlertsThreshold: securityAlerts}, unread, nil
}

// decodeAllowedMergeMethods は、allowed_merge_methods を応答の順のまま、重複も残して読む。
// 空の配列、定義にない値、null の要素を含む値、配列でない値は偽を返す（Rulesets の設計の解釈しない部分）。
// 要素を *string で受けるのは、null の要素を空文字列と読まないため。
func decodeAllowedMergeMethods(raw json.RawMessage) ([]setting.AllowedMergeMethod, bool) {
	texts, ok := decodeOptional[[]*string](raw)
	if !ok || len(texts) == 0 {
		return nil, false
	}
	methods := make([]setting.AllowedMergeMethod, len(texts))
	for i, text := range texts {
		if text == nil {
			return nil, false
		}
		if methods[i], ok = setting.ParseAllowedMergeMethod(*text); !ok {
			return nil, false
		}
	}
	return methods, true
}

// ruleKeyParts は、ルールの要素の known 以外のキーを、ルール型 ruleType の解釈しないキーとして返す。
func ruleKeyParts(fields map[string]json.RawMessage, ruleType setting.RulesetRuleType, known ...string) []observation.UninterpretedPart {
	var parts []observation.UninterpretedPart
	for _, key := range unreadKeys(fields, known...) {
		parts = append(parts, observation.UninterpretedPart{Kind: observation.UninterpretedRuleKey, Rule: ruleType, Name: key})
	}
	return parts
}

// unreadKeys は、fields の known 以外のキーを名前の順に返す。オブジェクトのキーの並びは JSON では意味を持たないため。
func unreadKeys(fields map[string]json.RawMessage, known ...string) []string {
	var keys []string
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(known, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// firstOfEachPart は、同じ種類、ルール型、名前の解釈しなかったものを、最初の一つだけ残して並びのまま返す。
func firstOfEachPart(parts []observation.UninterpretedPart) []observation.UninterpretedPart {
	seen := make(map[observation.UninterpretedPart]struct{}, len(parts))
	var unique []observation.UninterpretedPart
	for _, p := range parts {
		if _, duplicate := seen[p]; duplicate {
			continue
		}
		seen[p] = struct{}{}
		unique = append(unique, p)
	}
	return unique
}

// notReturnedPart は、返らなかったフィールド field を解釈しなかったものとして返す。
func notReturnedPart(field string) []observation.UninterpretedPart {
	return []observation.UninterpretedPart{{Kind: observation.UninterpretedFieldNotReturned, Name: field}}
}

// decodeObject は raw をオブジェクトとして読む。null も、キーを持たないオブジェクトと読まず、契約外の応答とする。
func decodeObject(raw json.RawMessage, path string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", observation.ErrUnexpectedResponse, path, err)
	}
	if fields == nil {
		return nil, fmt.Errorf("%w: unsupported value: %s", observation.ErrUnexpectedResponse, path)
	}
	return fields, nil
}

// decodeIfReturned は、公式の仕様が省略を許すが、返れば取得契約が型を求める項目 raw を T として読む。
// 欠落は、既定値で補わず、path を名前とする返らなかったフィールドにする。null と型違いは省略ではないため、decodeRequired と同じく契約外の応答とする。
func decodeIfReturned[T any](raw json.RawMessage, path string) (T, []observation.UninterpretedPart, error) {
	if raw == nil {
		var zero T
		return zero, notReturnedPart(path), nil
	}
	v, err := decodeRequired[T](raw, path)
	return v, nil, err
}

// decodeOptional は、取得契約が求めない項目 raw を T として読み、読めたかを返す。欠落、null、型違いは、契約外の応答にせず読めなかったとする。
func decodeOptional[T any](raw json.RawMessage) (T, bool) {
	var v T
	if isAbsent(raw) {
		return v, false
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, false
	}
	return v, true
}
