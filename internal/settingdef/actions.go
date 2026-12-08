package settingdef

import "github.com/tmknom/reco/internal/setting"

// actions は、Actions の設定の事実を返す。
func actions() Definitions {
	return Definitions{
		UpdatePrerequisites: []UpdatePrerequisite{
			// sha_pinning_required の更新要求は必須の enabled に true を送るため、Actions が無効のリポジトリでは Actions を有効にしてしまう。
			// Actions の設計の論理的な設定変更と更新操作と更新方式。GitHub Actions 権限 API 仕様で、公式資料が enabled を必須と記載している
			PrerequisiteChangedWithout(setting.SHAPinningRequired, setting.ActionsEnabled, setting.BoolValue(true)),
			// GitHub は、ポリシーが selected でないあいだ、選択方式の許可条件の更新を 409 で拒否する。
			// Actions の設計の論理的な設定変更と更新操作。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
			RejectedWithout(setting.SelectedActions, setting.AllowedActions, RequiresValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected))),
		},
		// GitHub は、同じ読み取りが返す上限を超える保持日数の更新を拒否して値を変えない。
		// Actions の設計の適用可能性と副作用。GitHub Actions 権限 API 仕様で、実際の動作で確かめた
		ValueRanges: []ValueRange{{Setting: setting.RetentionDays, Magnitude: setting.Value.RetentionDays}},
		// ポリシーを selected にする変更と、そのあとでしか送れない許可条件を、一つの変更として承認させ、ポリシー、許可条件の順に送る。
		// Actions の設計の論理的な設定変更と更新操作
		ChangeGroupings: []ChangeGrouping{{Grouping: SelectedActionsGrouping, Members: []setting.Key{setting.AllowedActions, setting.SelectedActions}, Requests: GroupedInSequentialRequests}},
	}
}
