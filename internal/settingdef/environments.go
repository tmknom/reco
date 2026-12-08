package settingdef

import "github.com/tmknom/reco/internal/setting"

// environments は、Environments の設定の事実を返す。
func environments() Definitions {
	return Definitions{
		// GitHub は、担当者のいない状態への prevent_self_review の更新を、値によらず 422 で拒否して何も変えない。
		// Environments の設計の適用可能性と副作用。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
		UpdatePrerequisites: []UpdatePrerequisite{
			RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, RequiresReviewers()),
		},
	}
}
