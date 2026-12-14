package settingdef

// PossibleCauseKind は、原因の候補の種類。GitHub の事実に基づく原因を表し、文言は表示が決める。
type PossibleCauseKind int

// ゼロ値を定義済みの種類と取り違えないよう 1 から始める。
const (
	// CauseAutoMergeUnavailable は、GitHub Free の非公開リポジトリでは Auto-merge を使えず、GitHub が更新を受け付けて値を変えないこと。
	CauseAutoMergeUnavailable PossibleCauseKind = iota + 1
	// CauseWikiUnavailable は、GitHub Free の非公開リポジトリでは Wiki を使えず、GitHub が更新を受け付けて値を変えないこと。
	CauseWikiUnavailable
	// CauseEnvironmentCreatedByWorkflow は、削除のあとに Environment を参照するワークフローが動き、GitHub が同じ名前の Environment を作ったこと。
	CauseEnvironmentCreatedByWorkflow
	// CauseProcessingNotFinished は、受け付けたあとの GitHub の処理が終わっておらず、取得に値を反映していないこと。
	// この種類は事実に持たず、更新エンドポイントの契約の ProcessedAfterAcceptance から導く。
	CauseProcessingNotFinished
	// CauseNoEligibleReviewer は、送った担当者のどれも担当者にできず、GitHub が担当者の更新を拒否したこと。
	CauseNoEligibleReviewer
	// CauseProtectionRuleUnavailableOnPlan は、所有者の料金プランが非公開リポジトリの担当者と待機時間を許さず、GitHub が外す更新も拒否したこと。
	CauseProtectionRuleUnavailableOnPlan
	// CauseAdminBypassHandlingChanged は、GitHub が、REST API のドキュメントに記載のない can_admins_bypass の扱いを変えたこと。
	CauseAdminBypassHandlingChanged
	// CauseVariableNameTaken は、同じ名前 (大文字小文字だけが違う名前を含む) の変数が、更新直前の観測のあとに作られたこと。
	CauseVariableNameTaken
	// CauseVariableLimitReached は、作成する変数の値の大きさか、変数の数が、GitHub の上限を超えたこと。
	CauseVariableLimitReached
	// CauseVariableValueTooLarge は、変数の値の大きさが GitHub の上限を超えたこと。
	CauseVariableValueTooLarge
	// CauseOIDCClaimKeyNotAccepted は、include_claim_keys に GitHub が受け付けない key があること。
	CauseOIDCClaimKeyNotAccepted
	// CauseDefaultSetupLanguageNotAccepted は、languages に GitHub の綴りでない言語か、リポジトリにない言語があること。
	CauseDefaultSetupLanguageNotAccepted
	// CauseDefaultSetupNeedsActions は、GitHub Actions が無効で、GitHub が Default setup を構成しないこと。
	CauseDefaultSetupNeedsActions
	// CauseDefaultSetupRunInProgress は、別の構成の検証の実行が進んでいて、GitHub が違う構成を拒否したこと。
	CauseDefaultSetupRunInProgress
	// CauseRulesetNameTaken は、同じ名前 (大文字小文字だけが違う名前を含む) の Ruleset が、更新直前の観測のあとに作られたこと。
	CauseRulesetNameTaken
	// CauseRulesetValueNotAccepted は、宣言した Ruleset の値 (Bypass の主体、App、Environment など) を GitHub が受け付けないこと。
	CauseRulesetValueNotAccepted
	// CausePrerequisiteNotSatisfied は、承認のあとに前提の設定が求める状態でなくなり、GitHub が依存する設定の更新を拒否したこと。
	// この種類は事実に持たず、拒否で応える更新の前提から導く。
	CausePrerequisiteNotSatisfied
	// CauseDestinationRemoved は、更新の宛先か、宛先が属するリポジトリリソースが、更新直前の観測のあとに消されたこと。
	// この種類は事実に持たず、更新エンドポイントの契約の RejectsMissingDestination から導く。
	CauseDestinationRemoved
	// CauseImmutableSubjectEnforced は、GitHub がリポジトリに immutable subject を強制し、use_immutable_subject の false を受け付けて true のまま保ったこと。
	CauseImmutableSubjectEnforced
	// CauseIneligibleReviewersDropped は、GitHub が、宣言した担当者のうち担当者にできない ID を、更新を受け付けたうえで除いたこと。
	CauseIneligibleReviewersDropped
)

// PossibleCauseKinds は、すべての原因の候補の種類を宣言の並びで返す。種類を別の形式 (表示の文言) にも持つとき、足し忘れをテストで検出するために使う。
func PossibleCauseKinds() []PossibleCauseKind {
	return []PossibleCauseKind{
		CauseAutoMergeUnavailable, CauseWikiUnavailable, CauseEnvironmentCreatedByWorkflow, CauseProcessingNotFinished,
		CauseNoEligibleReviewer, CauseProtectionRuleUnavailableOnPlan, CauseAdminBypassHandlingChanged,
		CauseVariableNameTaken, CauseVariableLimitReached, CauseVariableValueTooLarge, CauseOIDCClaimKeyNotAccepted,
		CauseDefaultSetupLanguageNotAccepted, CauseDefaultSetupNeedsActions, CauseDefaultSetupRunInProgress,
		CauseRulesetNameTaken, CauseRulesetValueNotAccepted, CausePrerequisiteNotSatisfied, CauseDestinationRemoved,
		CauseImmutableSubjectEnforced, CauseIneligibleReviewersDropped,
	}
}
