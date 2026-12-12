package setting

// PullRequestCreationPolicy は、Pull Request の作成制限が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type PullRequestCreationPolicy string

const (
	PullRequestCreationPolicyAll               PullRequestCreationPolicy = "all"
	PullRequestCreationPolicyCollaboratorsOnly PullRequestCreationPolicy = "collaborators_only"
)

// PullRequestCreationPolicies は、Pull Request の作成制限が取り得る値のすべてを、定数の宣言の並びで返す。
func PullRequestCreationPolicies() []PullRequestCreationPolicy {
	return []PullRequestCreationPolicy{PullRequestCreationPolicyAll, PullRequestCreationPolicyCollaboratorsOnly}
}

// ParsePullRequestCreationPolicy は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParsePullRequestCreationPolicy(s string) (PullRequestCreationPolicy, bool) {
	return parseEnumeration(s, PullRequestCreationPolicies())
}
