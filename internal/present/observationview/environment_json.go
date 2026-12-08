package observationview

import "github.com/tmknom/reco/internal/setting"

// deploymentBranchPolicy は、Environment のデプロイ元制限の値の JSON 表現。
type deploymentBranchPolicy struct {
	Mode string `json:"mode"`
	// Patterns は、方式が selected のときだけ持つ。omitzero は nil だけを省き、長さ 0 のスライスは [] で出す。
	Patterns []deploymentPattern `json:"patterns,omitzero"`
}

// deploymentPattern は、デプロイ元制限の個別パターンの JSON 表現。
type deploymentPattern struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// reviewer は、Environment の担当者の JSON 表現。login と、担当者のいない保護ルールの印は、宣言の形にない付随情報のため持たない。
type reviewer struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

func encodeDeploymentBranchPolicy(p setting.DeploymentBranchPolicy) deploymentBranchPolicy {
	policy := deploymentBranchPolicy{Mode: string(p.Mode())}
	if p.Mode() == setting.DeploymentBranchPolicySelected {
		patterns := p.Patterns()
		policy.Patterns = make([]deploymentPattern, len(patterns))
		for i, pattern := range patterns {
			policy.Patterns[i] = deploymentPattern{Type: string(pattern.Type), Name: pattern.Name}
		}
	}
	return policy
}

func encodeReviewers(s setting.ReviewerSet) []reviewer {
	reviewers := s.Reviewers()
	encoded := make([]reviewer, len(reviewers))
	for i, r := range reviewers {
		encoded[i] = reviewer{Type: string(r.Type), ID: r.ID}
	}
	return encoded
}
