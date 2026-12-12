package configuration

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// maxReviewers は、GitHub が受け付ける担当者の件数の上限。
const maxReviewers = 6

// maxWaitTimerMinutes は、デプロイの待機時間として受け付ける分数の上限。
// GitHub の公式資料は 43200 までとするが、43200 を送ると GitHub は成功を応答して値を変えなかった。
const maxWaitTimerMinutes = 43199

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
	policyKey := setting.EnvironmentDeploymentBranchPolicy.DeclaredKeyName()
	reviewersKey := setting.EnvironmentReviewerSet.DeclaredKeyName()
	preventSelfReviewKey := setting.EnvironmentPreventSelfReview.DeclaredKeyName()
	waitTimerKey := setting.EnvironmentWaitTimer.DeclaredKeyName()
	adminBypassKey := setting.EnvironmentAdminBypass.DeclaredKeyName()
	variablesKey := setting.EnvironmentVariable.DeclaredKeyName()
	settingKeys := []string{policyKey, reviewersKey, preventSelfReviewKey, waitTimerKey, adminBypassKey, variablesKey}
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
		return EnvironmentDeclaration{Name: environmentName, Desired: setting.Absent()}, nil
	}
	declaration := EnvironmentDeclaration{Name: environmentName, Desired: setting.Present()}
	if value, ok := entries[policyKey]; ok {
		policy, err := d.deploymentBranchPolicy(value, path+"."+policyKey)
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.DeploymentBranchPolicy = &policy
	}
	if value, ok := entries[reviewersKey]; ok {
		reviewers, err := d.reviewerSet(value, path+"."+reviewersKey)
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.ReviewerSet = &reviewers
	}
	if value, ok := entries[preventSelfReviewKey]; ok {
		preventSelfReview, err := d.boolValue(value, path+"."+preventSelfReviewKey)
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.PreventSelfReview = &preventSelfReview
	}
	if value, ok := entries[waitTimerKey]; ok {
		waitTimer, err := d.waitTimerValue(value, path+"."+waitTimerKey)
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.WaitTimer = &waitTimer
	}
	if value, ok := entries[adminBypassKey]; ok {
		adminBypass, err := d.boolValue(value, path+"."+adminBypassKey)
		if err != nil {
			return EnvironmentDeclaration{}, err
		}
		declaration.AdminBypass = &adminBypass
	}
	if declaration.ReviewerSet != nil && declaration.ReviewerSet.HasNoReviewers() && declaration.PreventSelfReview != nil && *declaration.PreventSelfReview {
		return EnvironmentDeclaration{}, invalid(entries[preventSelfReviewKey], path+"."+preventSelfReviewKey,
			"must not be true when %s is []; GitHub keeps %s only while the environment has reviewers", reviewersKey, preventSelfReviewKey)
	}
	if value, ok := entries[variablesKey]; ok {
		if declaration.Variables, err = d.variables(value, path+"."+variablesKey); err != nil {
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
	reviewerType, err := enumValueRejecting(d, entries["type"], path+".type", acceptedValues(setting.ReviewerTypes(), declarableReviewerType), setting.ReviewerTeam,
		"team reviewers are for organization-owned repositories, which reco does not support")
	if err != nil {
		return setting.Reviewer{}, err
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
	return setting.Reviewer{Type: reviewerType, ID: int64(id)}, nil
}

// declarableReviewerType は、担当者の種類 reviewerType を宣言で受け付けるかを返す。
func declarableReviewerType(reviewerType setting.ReviewerType) bool {
	switch reviewerType {
	case setting.ReviewerUser:
		return true
	case setting.ReviewerTeam:
		return false
	}
	return invariant.UnhandledCase[bool](reviewerType)
}

// deploymentBranchPolicy は、デプロイ元制限の方式と、方式が selected のときの個別パターンの一覧を読む。
func (d document) deploymentBranchPolicy(n *yaml.Node, path string) (setting.DeploymentBranchPolicy, error) {
	entries, err := d.mappingEntries(n, path, []string{"mode"}, []string{"patterns"})
	if err != nil {
		return setting.DeploymentBranchPolicy{}, err
	}
	mode, err := enumValue(d, entries["mode"], path+".mode", setting.DeploymentBranchPolicyModes())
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
		return setting.DeploymentBranchPolicyOf(mode), nil
	}
	patterns, err := d.deploymentPatterns(patternsNode, path+".patterns")
	if err != nil {
		return setting.DeploymentBranchPolicy{}, err
	}
	return setting.SelectedDeploymentBranchPolicy(patterns), nil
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
	patternType, err := enumValue(d, entries["type"], path+".type", setting.DeploymentPatternTypes())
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
