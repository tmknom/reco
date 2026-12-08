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
		// GitHub は、担当者をすべて外す更新で、同じ Environment の自己承認の禁止の値を残さず、担当者だけを戻すと偽にする。
		// Environments の設計の適用可能性と副作用。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
		ValueSideEffects: []ValueSideEffect{
			ValueChangedOutside(SideEffectPreventSelfReviewDiscarded, setting.EnvironmentReviewerSet, RequiresReviewers(), setting.EnvironmentPreventSelfReview, setting.BoolValue(false)),
		},
		// Environment の中の設定と Environment Variable は、Environment が存在しないと GitHub が値を返さない。
		// Environments の設計の観測。GitHub デプロイ環境 API 仕様、GitHub Actions 変数 API 仕様
		ParentRetrievals: parentRetrievals(setting.EnvironmentResource, append(setting.EnvironmentSettingUnits(), setting.EnvironmentVariable)),
	}
}

// parentRetrievals は、members のそれぞれを、parent を属する先とする取得条件にして返す。
func parentRetrievals(parent setting.Key, members []setting.Key) []RetrievalUnderParent {
	retrievals := make([]RetrievalUnderParent, 0, len(members))
	for _, member := range members {
		retrievals = append(retrievals, RetrievalUnderParent{Setting: member, Parent: parent})
	}
	return retrievals
}
