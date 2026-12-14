package settingdef

import (
	"net/http"

	"github.com/tmknom/reco/internal/setting"
)

// environments は、Environments の設定の事実を返す。
func environments() Definitions {
	return Definitions{
		// GitHub は、担当者のいない状態への prevent_self_review の更新を、値によらず 422 で拒否して何も変えない。
		// Environments の設計の適用可能性と副作用。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
		UpdatePrerequisites: []UpdatePrerequisite{
			RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, RequiresReviewers(), http.StatusUnprocessableEntity),
		},
		// GitHub は、担当者をすべて外す更新で、同じ Environment の自己承認の禁止の値を残さず、担当者だけを戻すと偽にする。
		// Environments の設計の適用可能性と副作用。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
		ValueSideEffects: []ValueSideEffect{
			ValueChangedOutside(SideEffectPreventSelfReviewDiscarded, setting.EnvironmentReviewerSet, RequiresReviewers(), setting.EnvironmentPreventSelfReview, setting.BoolValue(false)),
		},
		// Environment の中の設定と Environment Variable は、Environment が存在しないと GitHub が値を返さない。
		// Environments の設計の観測。GitHub デプロイ環境 API 仕様、GitHub Actions 変数 API 仕様で、実際の動作で確かめた
		ParentRetrievals: parentRetrievals(setting.EnvironmentResource, append(setting.EnvironmentSettingUnits(), setting.EnvironmentVariable)),
		// GitHub は、存在しない Environment を参照するワークフローが動くと、同じ名前の Environment を作る。削除のあとに残っていれば、その可能性がある。
		// Environments の設計の更新方式。GitHub デプロイ環境 API 仕様で、公式資料に記載がある
		MismatchCauses: []MismatchCause{
			MismatchedBecause(setting.EnvironmentResource, CauseEnvironmentCreatedByWorkflow, setting.Absent()),
			// GitHub は、担当者にできない ID を、受け付けたうえで黙って除く。権限を持たない利用者だけなら、担当者のいない保護ルールを残す。
			// Environments の設計の更新方式。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
			MismatchedBecauseWhen(setting.EnvironmentReviewerSet, CauseIneligibleReviewersDropped, declaredReviewersDropped),
		},
		UpdateEndpointContracts: []UpdateEndpointContract{
			// Environment の PUT は、Environment を作り、送った方式と保護設定の項目だけを変える。個別パターンは別の更新エンドポイントのため、方式だけを観測する。
			// Environments の設計の更新方式。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
			{
				Endpoint: EndpointEnvironment,
				Accepts:  append([]setting.Key{setting.EnvironmentResource}, setting.EnvironmentSettingUnits()...),
				Observed: []ObservedSetting{
					{Key: setting.EnvironmentDeploymentBranchPolicy, Part: ObservedDeploymentBranchPolicyMode},
					{Key: setting.EnvironmentWaitTimer, Part: ObservedWholeValue},
					{Key: setting.EnvironmentReviewerSet, Part: ObservedWholeValue},
					{Key: setting.EnvironmentPreventSelfReview, Part: ObservedWholeValue},
					{Key: setting.EnvironmentAdminBypass, Part: ObservedWholeValue},
				},
				Sends: SentWholeValue,
			},
			// Environment の DELETE は、名前の Environment を削除する。失わせるものは、削除の変更予定が示すため、観測する設定を持たない。
			// Environments の設計の更新方式。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
			resourceDeletionContract(EndpointEnvironmentDeletion, setting.EnvironmentResource),
			// 個別パターンは POST で一つ加え、DELETE で一つ取り除く。reco が観測するのは個別パターンの集合だが、個別パターンだけを観測する部分を設けず、
			// デプロイ元制限の値の全体とする。個別パターンを送る論理的な設定変更は必ずデプロイ元制限を変えるため、変更対象外の設定として比べることがない。
			// Environments の設計の更新方式。GitHub デプロイ元パターン API 仕様で、実際の動作で確かめた
			deploymentPatternContract(EndpointDeploymentPatternAddition, SentElementToAdd),
			deploymentPatternContract(EndpointDeploymentPatternRemoval, SentElementToRemove),
			// 変数の作成、値の変更、削除は、同じ Environment のほかの変数と Environment を変えない。削除の DELETE は、名前の変数を削除する。
			// 作成は宛先の Environment がなければ、値の変更は宛先の変数がなければ、404 で拒否する。
			// Environments の設計の更新方式。GitHub Actions 変数 API 仕様で、実際の動作で確かめた
			rejectingMissingDestination(resourceContract(EndpointEnvironmentVariableCreation, setting.EnvironmentVariable)),
			rejectingMissingDestination(resourceContract(EndpointEnvironmentVariableValueUpdate, setting.EnvironmentVariable)),
			resourceDeletionContract(EndpointEnvironmentVariableDeletion, setting.EnvironmentVariable),
		},
		RejectionCauses: []RejectionCause{
			// GitHub は、担当者にできる ID のない担当者の更新と、料金プランが許さない非公開リポジトリの担当者と待機時間の更新 (外す更新を含む) を 422 で拒否する。
			// Environments の設計の更新方式。GitHub デプロイ環境 API 仕様で、実際の動作で確かめた
			RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseNoEligibleReviewer).OnlyWhenSendingState(setting.EnvironmentReviewerSet, RequiresReviewers()),
			RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseProtectionRuleUnavailableOnPlan).OnlyWhenSending(setting.EnvironmentReviewerSet),
			RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseProtectionRuleUnavailableOnPlan).OnlyWhenSending(setting.EnvironmentWaitTimer),
			// can_admins_bypass の真偽値が 422 になったことは確かめていない。記載のないフィールドの扱いが変わったときの推測として添える。
			// Environments の設計の更新方式
			RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseAdminBypassHandlingChanged).OnlyWhenSending(setting.EnvironmentAdminBypass),
			// 拒否の候補は Repository Variable と同じ。Actions の設計の更新方式、GitHub Actions 変数 API 仕様
			RejectedBecause(EndpointEnvironmentVariableCreation, http.StatusConflict, CauseVariableNameTaken),
			RejectedBecause(EndpointEnvironmentVariableCreation, http.StatusUnprocessableEntity, CauseVariableLimitReached),
			RejectedBecause(EndpointEnvironmentVariableValueUpdate, http.StatusUnprocessableEntity, CauseVariableValueTooLarge),
		},
	}
}

// deploymentPatternContract は、個別パターンの要素 sends を一つ送る更新エンドポイント endpoint の契約を返す。
// 宛先は既存の Environment (取り除くときは既存の個別パターン) のため、宛先がなければ拒否する。
func deploymentPatternContract(endpoint UpdateEndpointKind, sends SentPart) UpdateEndpointContract {
	c := rejectingMissingDestination(wholeValueContract(endpoint, setting.EnvironmentDeploymentBranchPolicy))
	c.Sends = sends
	return c
}

// parentRetrievals は、members のそれぞれを、parent を属する先とする取得条件にして返す。
func parentRetrievals(parent setting.Key, members []setting.Key) []RetrievalUnderParent {
	retrievals := make([]RetrievalUnderParent, 0, len(members))
	for _, member := range members {
		retrievals = append(retrievals, RetrievalUnderParent{Setting: member, Parent: parent})
	}
	return retrievals
}

// declaredReviewersDropped は、担当者の集合の不一致が、宣言した担当者を GitHub が除いたことで説明できるかを返す。条件は Environments の設計の更新方式が定める。
func declaredReviewersDropped(observed, desired setting.Value) bool {
	declared, current := desired.ReviewerSet(), observed.ReviewerSet()
	return !declared.NotIn(current).HasNoReviewers() && current.NotIn(declared).HasNoReviewers()
}
