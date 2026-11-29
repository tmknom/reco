package setting

// PullRequestCreationPolicy は、Pull Request の作成制限が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type PullRequestCreationPolicy string

const (
	PullRequestCreationPolicyAll               PullRequestCreationPolicy = "all"
	PullRequestCreationPolicyCollaboratorsOnly PullRequestCreationPolicy = "collaborators_only"
)

// ParsePullRequestCreationPolicy は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParsePullRequestCreationPolicy(s string) (PullRequestCreationPolicy, bool) {
	switch policy := PullRequestCreationPolicy(s); policy {
	case PullRequestCreationPolicyAll, PullRequestCreationPolicyCollaboratorsOnly:
		return policy, true
	default:
		return "", false
	}
}
