package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
)

// ArchiveTransition は、アーカイブの遷移 (General の設計の設定と管理の単位)。
type ArchiveTransition int

// ゼロ値を定義済みの遷移と取り違えないよう 1 から始める。
const (
	// ArchiveTransitionRemainsUnarchived は、アーカイブしていないリポジトリが、アーカイブしないまま残ること。
	ArchiveTransitionRemainsUnarchived ArchiveTransition = iota + 1
	// ArchiveTransitionArchive は、アーカイブしていないリポジトリを、同じ変更計画がアーカイブすること。
	ArchiveTransitionArchive
	// ArchiveTransitionRemainsArchived は、アーカイブ済みのリポジトリが、同じ変更計画で解除されずにアーカイブ済みのまま残ること。
	ArchiveTransitionRemainsArchived
	// ArchiveTransitionUnarchive は、アーカイブ済みのリポジトリを、同じ変更計画が解除すること。
	ArchiveTransitionUnarchive
)

// ArchiveTransition は、r のアーカイブの遷移を返す。
func (r RepositoryPlan) ArchiveTransition() ArchiveTransition {
	return archiveTransitionOf(r.Settings, r.ObservedArchived)
}

// archiveTransitionOf は、同じリポジトリの管理設定の計画 settings と、計画時に観測したアーカイブ状態 archived から、アーカイブの遷移を返す。
// アーカイブ状態を宣言していれば、その計画の照合結果と期待値だけで決める。照合結果は計画時の観測を含み、archived と別に読むと食い違い得るため。
func archiveTransitionOf(settings []SettingPlan, archived bool) ArchiveTransition {
	i := slices.IndexFunc(settings, func(s SettingPlan) bool { return s.Unit.Key == setting.Archived })
	if i < 0 {
		if archived {
			return ArchiveTransitionRemainsArchived
		}
		return ArchiveTransitionRemainsUnarchived
	}
	declared := settings[i]
	switch {
	case declared.IsPlannedChange() && declared.Desired.Bool():
		return ArchiveTransitionArchive
	case declared.IsPlannedChange():
		return ArchiveTransitionUnarchive
	case declared.Desired.Bool():
		return ArchiveTransitionRemainsArchived
	default:
		return ArchiveTransitionRemainsUnarchived
	}
}
