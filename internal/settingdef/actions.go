package settingdef

import (
	"net/http"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// actions は、Actions の設定の事実を返す。
func actions() Definitions {
	enabled := RequiresValue(setting.BoolValue(true))
	selected := RequiresValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected))
	return Definitions{
		// GitHub は、Actions が無効のあいだポリシーと sha_pinning_required を返さず、ポリシーが selected でないあいだ許可条件を返さない。
		// Actions を無効にしてもポリシーと sha_pinning_required は保ち、ポリシーを selected 以外にすると許可条件を捨てる。
		// Actions の設計の適用可能性と副作用。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
		UpperStateRetrievals: []RetrievalUnderUpperState{
			KeptOutside(setting.AllowedActions, setting.ActionsEnabled, enabled),
			DiscardedOutside(setting.SelectedActions, setting.AllowedActions, selected, SideEffectSelectedActionsDiscarded),
			KeptOutside(setting.SHAPinningRequired, setting.ActionsEnabled, enabled),
		},
		// GitHub は、access_level を非公開リポジトリに、承認ポリシーを公開リポジトリに、実行条件を非公開リポジトリにだけ適用する。
		// 事実が持つのは、適用しない側の公開範囲 (観測できない公開範囲) である。
		// Actions の設計の設定と管理の単位、適用可能性と副作用。GitHub Actions 権限 API 仕様で、公式資料に記載があり、適用しない公開範囲への要求の 422 は実際の動作で確かめた
		VisibilityRetrievals: []RetrievalInVisibility{
			{Setting: setting.ActionsAccessLevel, UnavailableIn: repository.VisibilityPublic, Meaning: VisibilityNotAppliedByGitHub},
			{Setting: setting.ForkPullRequestApproval, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotAppliedByGitHub},
			{Setting: setting.PrivateForkPullRequestWorkflows, UnavailableIn: repository.VisibilityPublic, Meaning: VisibilityNotAppliedByGitHub},
		},
		// ポリシーの更新要求は必須の enabled に true を送るため、ポリシーの期待値は Actions の有効を含む。
		// Actions の設計の論理的な設定変更と更新操作。GitHub Actions 権限 API 仕様で、公式資料が enabled を必須と記載している
		ImpliedStates: []ImpliedState{{Setting: setting.AllowedActions, Implied: setting.ActionsEnabled, Value: setting.BoolValue(true)}},
		// GitHub は、Actions が無効のあいだ構成済みの Default setup を未構成として扱い、構成を保って、Actions を有効に戻すと構成済みに戻す。
		// Actions の設計の適用可能性と副作用。GitHub Code scanning API 仕様で、実際の動作で確かめた
		ValueSideEffects: []ValueSideEffect{
			ValueChangedOutside(SideEffectDefaultSetupTreatedAsNotConfigured, setting.ActionsEnabled, enabled, setting.DefaultSetupState,
				setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)).RestoredOnReturn(),
		},
		// 実行条件は、変更前に送っていなかったもの (実行の許可を伴わない送信は送っていないとみなす) を送る変更に、送るものごとの注記を添える。
		// 期待値は送る項目だけで比べる。入力検証が、送る宣言が実行の許可を伴うことを保証するため。
		// subject のカスタマイズは、どの項目の違いでも subject の組み立て方が変わるため、向きによらず注記を添える。
		// Actions の設計の適用可能性と副作用
		TransitionNotes: []TransitionNote{
			NoteWhen(setting.PrivateForkPullRequestWorkflows, NoteWriteTokensSentToForkWorkflows, func(observed, desired setting.Value) bool {
				before := observed.PrivateForkPullRequestWorkflowConditions()
				return !(before.RunWorkflowsFromForkPullRequests && before.SendWriteTokensToWorkflows) && desired.PrivateForkPullRequestWorkflowConditions().SendWriteTokensToWorkflows
			}),
			NoteWhen(setting.PrivateForkPullRequestWorkflows, NoteSecretsAndVariablesSentToForkWorkflows, func(observed, desired setting.Value) bool {
				before := observed.PrivateForkPullRequestWorkflowConditions()
				return !(before.RunWorkflowsFromForkPullRequests && before.SendSecretsAndVariables) && desired.PrivateForkPullRequestWorkflowConditions().SendSecretsAndVariables
			}),
			NoteOnEveryChange(setting.OIDCSubject, NoteOIDCSubjectChanged),
		},
		UpdatePrerequisites: []UpdatePrerequisite{
			// sha_pinning_required の更新要求は必須の enabled に true を送るため、Actions が無効のリポジトリでは Actions を有効にしてしまう。
			// Actions の設計の論理的な設定変更と更新操作と更新方式。GitHub Actions 権限 API 仕様で、公式資料が enabled を必須と記載している
			PrerequisiteChangedWithout(setting.SHAPinningRequired, setting.ActionsEnabled, setting.BoolValue(true)),
			// GitHub は、ポリシーが selected でないあいだ、選択方式の許可条件の更新を 409 で拒否する。
			// Actions の設計の論理的な設定変更と更新操作。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
			RejectedWithout(setting.SelectedActions, setting.AllowedActions, RequiresValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)), http.StatusConflict),
		},
		// GitHub は、同じ読み取りが返す上限を超える保持日数の更新を拒否して値を変えない。
		// Actions の設計の適用可能性と副作用。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
		ValueRanges: []ValueRange{{Setting: setting.RetentionDays, Magnitude: setting.Value.RetentionDays}},
		// ポリシーを selected にする変更と、そのあとでしか送れない許可条件を、一つの変更として承認させ、ポリシー、許可条件の順に送る。
		// Actions の設計の論理的な設定変更と更新操作
		ChangeGroupings: []ChangeGrouping{{Members: []setting.Key{setting.AllowedActions, setting.SelectedActions}, Requests: GroupedInSequentialRequests}},
		UpdateEndpointContracts: []UpdateEndpointContract{
			actionsPermissionsContract(),
			// 3項目を一つの設定グループとしてすべて送る。この PUT は allowed_actions と sha_pinning_required を変えない。
			// Actions の設計の更新方式。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointSelectedActions, setting.SelectedActions),
			// 管理する値だけを送り、省略したもう一方の値は保持される。
			// Actions の設計の更新方式。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointWorkflowPermissions, setting.DefaultWorkflowPermissions, setting.CanApprovePullRequestReviews),
			// 次の4つの更新エンドポイントは、それぞれ一つの設定 (設定グループ) だけを受け付け、ほかに観測する設定を持たない。保持日数の上限は設定ではない。
			// Actions の設計の更新方式。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointActionsAccess, setting.ActionsAccessLevel),
			wholeValueContract(EndpointForkPullRequestApproval, setting.ForkPullRequestApproval),
			wholeValueContract(EndpointPrivateForkPullRequestWorkflows, setting.PrivateForkPullRequestWorkflows),
			wholeValueContract(EndpointRetention, setting.RetentionDays),
			// Actions の設計の更新方式。GitHub Actions OIDC API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointOIDCSubject, setting.OIDCSubject),
			// 変数の作成 (POST)、値の変更 (PATCH)、削除 (DELETE) は変数ごとに別の更新エンドポイントで、ほかの変数を変えない。削除の DELETE は、名前の変数を削除する。
			// 値の変更は、宛先の変数がなければ 404 で拒否する。
			// Actions の設計の更新方式。GitHub Actions 変数 API 仕様で、実際の動作で確かめた
			resourceContract(EndpointRepositoryVariableCreation, setting.RepositoryVariable),
			rejectingMissingDestination(resourceContract(EndpointRepositoryVariableValueUpdate, setting.RepositoryVariable)),
			resourceDeletionContract(EndpointRepositoryVariableDeletion, setting.RepositoryVariable),
		},
		RejectionCauses: []RejectionCause{
			// GitHub は、同じ名前の変数の作成を 409 で、上限を超える値を 422 で拒否する。変数の数の上限を超えたときの応答は確かめておらず、推測として作成の 422 に含める。
			// Actions の設計の更新方式。GitHub Actions 変数 API 仕様で、実際の動作で確かめた
			RejectedBecause(EndpointRepositoryVariableCreation, http.StatusConflict, CauseVariableNameTaken),
			RejectedBecause(EndpointRepositoryVariableCreation, http.StatusUnprocessableEntity, CauseVariableLimitReached),
			RejectedBecause(EndpointRepositoryVariableValueUpdate, http.StatusUnprocessableEntity, CauseVariableValueTooLarge),
			// GitHub は、受け付けない key を 400 で拒否する。reco は key の形式だけを確かめる。
			// Actions の設計の更新方式。GitHub Actions OIDC API 仕様で、実際の動作で確かめた
			RejectedBecause(EndpointOIDCSubject, http.StatusBadRequest, CauseOIDCClaimKeyNotAccepted),
		},
		// GitHub は、immutable subject を強制するリポジトリで、use_immutable_subject の false を 201 で受け付けて true のまま保つ。
		// Actions の設計の更新方式。GitHub Actions OIDC API 仕様で、強制は公式資料に記載があり、true のまま保つことは名前を変えたリポジトリの実際の動作で確かめた
		MismatchCauses: []MismatchCause{MismatchedBecauseWhen(setting.OIDCSubject, CauseImmutableSubjectEnforced, immutableSubjectKept)},
	}
}

// immutableSubjectKept は、不一致が、宣言した use_immutable_subject の false が true のまま残ったことだけで説明できるかを返す。
// 条件は Actions の設計の更新方式が定める。不一致にだけ使うため、観測値の use_immutable_subject を宣言の値に置き換えて期待値を満たせば、観測値は true である。
func immutableSubjectKept(observed, desired setting.Value) bool {
	declared := desired.OIDCSubjectCustomization().UseImmutableSubject
	if declared == nil || *declared {
		return false
	}
	kept := observed.OIDCSubjectCustomization()
	kept.UseImmutableSubject = declared
	return desired.SatisfiedBy(setting.OIDCSubjectCustomizationValue(kept))
}

// actionsPermissionsContract は、Actions 権限の PUT の契約を返す。
// GitHub は enabled を必須とし、どの更新要求も enabled を送るため、Actions の有効状態は必須の項目である。
// 省略した allowed_actions と sha_pinning_required と選択方式の Actions 許可条件は保持される。
// sha_pinning_required の要求が allowed_actions を併送しないのは、selected を送ると GitHub が github_owned_allowed を true に変えるため。
// Actions の設計の更新方式。GitHub Actions 権限 API 仕様で、公式資料が enabled を必須と記載し、省略した値の保持と github_owned_allowed の変化は実際の動作で確かめた
func actionsPermissionsContract() UpdateEndpointContract {
	c := wholeValueContract(EndpointActionsPermissions, setting.ActionsEnabled, setting.AllowedActions, setting.SHAPinningRequired)
	c.Required = []setting.Key{setting.ActionsEnabled}
	return c
}
