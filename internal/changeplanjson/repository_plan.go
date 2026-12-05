// Package changeplanjson は、変更計画を、JSON 表示仕様の変更予定の形にする。
//
// 出力用の型は jsonoutput と同じく MarshalJSON を持たず、埋め込みでフィールドを並べる。
package changeplanjson

import (
	"github.com/tmknom/reco/internal/changeplan"
)

// RepositoryPlan は、一つの対象リポジトリの計画の JSON 表現。
type RepositoryPlan struct {
	Name string `json:"name"`
	// Changes は、変更予定がなくても nil でないスライスを持ち、[] で出す。
	Changes []plannedChange `json:"changes"`
}

// RepositoryPlans は、変更計画 p のリポジトリの計画を、同じ並びで JSON 表現にする。一致した管理設定は含めない。
func RepositoryPlans(p changeplan.Plan) []RepositoryPlan {
	repositories := make([]RepositoryPlan, 0, len(p.Repositories))
	for _, r := range p.Repositories {
		changes := make([]plannedChange, 0, len(r.Settings))
		for _, s := range r.Settings {
			if a, ok := s.Judgment.Applicability(); ok {
				changes = append(changes, plannedChangeOf(s, a))
			}
		}
		repositories = append(repositories, RepositoryPlan{Name: r.Target.String(), Changes: changes})
	}
	return repositories
}
