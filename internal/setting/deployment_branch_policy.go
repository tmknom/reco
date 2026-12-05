package setting

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// DeploymentBranchPolicy は、Environment のデプロイ元制限の値。方式と、方式が selected のときに限って持つ個別パターンの集合からなる。
// 2つのコンストラクタだけで作り、selected でない方式に個別パターンを持たせる経路をなくす。
type DeploymentBranchPolicy struct {
	mode DeploymentBranchPolicyMode
	// patterns は受け取った順のまま持つ。
	patterns []DeploymentPattern
}

// DeploymentBranchPolicyMode は、デプロイ元制限の方式。値は show の表示の文字列。
type DeploymentBranchPolicyMode string

const (
	DeploymentBranchPolicyAll               DeploymentBranchPolicyMode = "all"
	DeploymentBranchPolicyProtectedBranches DeploymentBranchPolicyMode = "protected_branches"
	DeploymentBranchPolicySelected          DeploymentBranchPolicyMode = "selected"
)

// ParseDeploymentBranchPolicyMode は s が定義された方式に完全一致するときだけ、その方式と真を返す。
func ParseDeploymentBranchPolicyMode(s string) (DeploymentBranchPolicyMode, bool) {
	switch m := DeploymentBranchPolicyMode(s); m {
	case DeploymentBranchPolicyAll, DeploymentBranchPolicyProtectedBranches, DeploymentBranchPolicySelected:
		return m, true
	default:
		return "", false
	}
}

// DeploymentPattern は、デプロイ元制限の個別パターン。同じかどうかは種類と名前の組で決まり、名前は大文字と小文字を区別する。
type DeploymentPattern struct {
	Type DeploymentPatternType
	Name string
}

// DeploymentPatternType は、個別パターンの種類。値は GitHub REST API の文字列で、表示にもそのまま使う。
type DeploymentPatternType string

const (
	DeploymentPatternBranch DeploymentPatternType = "branch"
	DeploymentPatternTag    DeploymentPatternType = "tag"
)

// ParseDeploymentPatternType は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseDeploymentPatternType(s string) (DeploymentPatternType, bool) {
	switch t := DeploymentPatternType(s); t {
	case DeploymentPatternBranch, DeploymentPatternTag:
		return t, true
	default:
		return "", false
	}
}

// DeploymentPatternsString は、個別パターンを [branch "a", tag "b"] の表記で返す。
// 名前は任意の文字を含み得るため、strconv.Quote で制御文字をエスケープし、一つのパターンが複数の行に見えないようにする。
func DeploymentPatternsString(patterns []DeploymentPattern) string {
	formatted := make([]string, len(patterns))
	for i, pattern := range patterns {
		formatted[i] = string(pattern.Type) + " " + strconv.Quote(pattern.Name)
	}
	return "[" + strings.Join(formatted, ", ") + "]"
}

// DeploymentBranchPolicyOf は、個別パターンを持たない、方式 mode のデプロイ元制限を返す。
func DeploymentBranchPolicyOf(mode DeploymentBranchPolicyMode) DeploymentBranchPolicy {
	return DeploymentBranchPolicy{mode: mode}
}

// SelectedDeploymentBranchPolicy は、方式が selected で、個別パターン patterns を持つデプロイ元制限を返す。
func SelectedDeploymentBranchPolicy(patterns []DeploymentPattern) DeploymentBranchPolicy {
	return DeploymentBranchPolicy{mode: DeploymentBranchPolicySelected, patterns: patterns}
}

// Mode は、デプロイ元制限の方式を返す。
func (p DeploymentBranchPolicy) Mode() DeploymentBranchPolicyMode {
	return p.mode
}

// Patterns は、個別パターンを受け取った順で返す。方式が selected でなければ nil を返す。
func (p DeploymentBranchPolicy) Patterns() []DeploymentPattern {
	return p.patterns
}

// PatternsNotIn は、p の個別パターンのうち other にないものを、p の並びで返す。equal と同じく種類と名前の組で比べる。
func (p DeploymentBranchPolicy) PatternsNotIn(other DeploymentBranchPolicy) []DeploymentPattern {
	return elementsNotIn(p.patterns, other.patterns, identity)
}

// equal は、方式が同じで、個別パターンが種類と名前の組の集合として同じかを返す。
func (p DeploymentBranchPolicy) equal(other DeploymentBranchPolicy) bool {
	return p.mode == other.mode && slices.Equal(deploymentPatternSet(p.patterns), deploymentPatternSet(other.patterns))
}

// deploymentPatternSet は、保持する並びを表示と送信に使うため、引数を書き換えずに写しを整列する。
func deploymentPatternSet(patterns []DeploymentPattern) []DeploymentPattern {
	return slices.Compact(slices.SortedFunc(slices.Values(patterns), func(a, b DeploymentPattern) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Name, b.Name))
	}))
}
