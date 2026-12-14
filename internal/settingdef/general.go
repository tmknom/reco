package settingdef

import (
	"net/http"

	"github.com/tmknom/reco/internal/setting"
)

// MergeMethodsConstraint は、マージ方式の組み合わせの制約を返す。メンバーは YAML 設定仕様の表の並びの3つのマージ方式である。
// GitHub は、3つのマージ方式をすべて無効にする更新を 422 で拒否し、どのマージ方式の値も変えない。
// General の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた。
// 理由の文がマージ方式を名指すため、名指して引けるようにする。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しい値を返す。
func MergeMethodsConstraint() CombinationConstraint {
	return CombinationConstraint{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}
}

// general は、General の設定の事実を返す。
func general() Definitions {
	enabled := setting.BoolValue(true)
	return Definitions{
		// GitHub は、対応するマージ方式が無効のあいだ、マージメッセージの更新を 422 で拒否して値を変えない。
		// General の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		UpdatePrerequisites: []UpdatePrerequisite{
			RejectedWithout(setting.SquashMergeCommit, setting.AllowSquashMerge, RequiresValue(enabled), http.StatusUnprocessableEntity),
			RejectedWithout(setting.MergeCommit, setting.AllowMergeCommit, RequiresValue(enabled), http.StatusUnprocessableEntity),
		},
		CombinationConstraints: []CombinationConstraint{MergeMethodsConstraint()},
		// GitHub は、存在しないブランチの名前を送る更新を 422 で拒否して値を変えない。reco はブランチを作らない。
		// General の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		References: []Reference{ReferenceToBranch(setting.DefaultBranch, setting.Value.DefaultBranch)},
		// デフォルトブランチを前提にするものが新しいブランチに移るため、向きによらず注記を添える。
		// General の設計の適用可能性と副作用
		TransitionNotes: []TransitionNote{NoteOnEveryChange(setting.DefaultBranch, NoteDefaultBranchChanged)},
		// 変更予定ごとに送ると、先に送る無効化が全無効の要求になって拒否されるが、一つの要求なら両方が反映される。
		// General の設計の論理的な設定変更と更新操作。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		ChangeGroupings: []ChangeGrouping{{Members: MergeMethodsConstraint().Members, Requests: GroupedInOneRequest}},
		// GitHub Free の非公開リポジトリでは、GitHub は Auto-merge と Wiki を有効にする更新に 200 を返しても値を変えない。無効にする更新の不一致はこの原因で説明できない。
		// General の設計の更新方式。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		MismatchCauses: []MismatchCause{
			MismatchedBecause(setting.AllowAutoMerge, CauseAutoMergeUnavailable, enabled),
			MismatchedBecause(setting.HasWiki, CauseWikiUnavailable, enabled),
		},
		UpdateEndpointContracts: []UpdateEndpointContract{
			// PATCH /repos/{owner}/{repo} は、変える設定だけを送る要求で、送らなかった General の設定を変えない。
			// Secret scanning の2設定は security_and_analysis の項目として同じ PATCH で送るため、この更新エンドポイントに含める。
			// General の設計の更新方式、Security の設計の更新方式。GitHub リポジトリ API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointRepository,
				setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch,
				setting.SquashMergeCommit, setting.MergeCommit,
				setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired,
				setting.Description, setting.Homepage, setting.IsTemplate, setting.HasPullRequests, setting.PullRequestCreation, setting.DefaultBranch,
				setting.SecretScanningEnabled, setting.RepositoryPushProtection,
			),
			// PATCH の本文の topics では Topics が変わらないため、PUT /repos/{owner}/{repo}/topics で送る。この PUT はほかの設定を変えない。
			// General の設計の更新方式。GitHub リポジトリ API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointTopics, setting.Topics),
		},
	}
}
