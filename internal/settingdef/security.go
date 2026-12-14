package settingdef

import (
	"net/http"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// security は、Security の設定の事実を返す。
func security() Definitions {
	enabled := setting.BoolValue(true)
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	prerequisites := []UpdatePrerequisite{
		// GitHub は、Dependabot alerts が無効のあいだ、Dependabot security updates の更新を向きによらず 422 で拒否する。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		RejectedWithout(setting.DependabotSecurityUpdates, setting.DependabotAlerts, RequiresValue(enabled), http.StatusUnprocessableEntity),
		// GitHub は、Secret scanning が無効のあいだ、push protection を有効にする更新に 200 を返して値を変えない。無効にする向きは確かめていない。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled).OnlyWhenDesired(enabled),
	}
	// Default setup の状態の下位の3設定と、状態を未構成にする変更が捨てる副作用の種類。取得条件と更新の前提を同じ並びから作る。
	lowers := []struct {
		key       setting.Key
		discarded SideEffectKind
	}{
		{key: setting.DefaultSetupLanguages, discarded: SideEffectDefaultSetupLanguagesDiscarded},
		{key: setting.DefaultSetupQuerySuite, discarded: SideEffectDefaultSetupQuerySuiteDiscarded},
		{key: setting.DefaultSetupThreatModel, discarded: SideEffectDefaultSetupThreatModelDiscarded},
	}
	var retrievals []RetrievalUnderUpperState
	var processed []setting.Key
	for _, lower := range lowers {
		// 3設定のどれかを送ると、構成の検証の実行が完了するまで取得が変更前の値を返す。状態は直後に反映される。
		// Security の設計の更新方式。GitHub Code scanning API 仕様で、実際の動作で確かめた
		processed = append(processed, lower.key)
		// 未構成の Default setup は3設定を保存せず、構成済みから未構成にすると GitHub は3設定の値を捨てる。
		// Security の設計の観測、適用可能性と副作用。GitHub Code scanning API 仕様で、実際の動作で確かめた
		retrievals = append(retrievals, DiscardedOutside(lower.key, setting.DefaultSetupState, RequiresValue(configured), lower.discarded))
		// GitHub は、未構成のリポジトリへの3設定だけの更新を 422 で拒否し、何も変えない。
		// Security の設計の適用可能性と副作用。GitHub Code scanning API 仕様で、実際の動作で確かめた
		prerequisites = append(prerequisites, RejectedWithout(lower.key, setting.DefaultSetupState, RequiresValue(configured), http.StatusUnprocessableEntity))
	}
	disabled := setting.BoolValue(false)
	return Definitions{
		UpperStateRetrievals: retrievals,
		// reco は、非公開リポジトリでは Secret scanning の2設定、Private vulnerability reporting、Default setup の状態を観測しない。
		// GitHub が設定を持ち得る非公開リポジトリもあるが、reco は公開範囲を取得条件にする。Default setup の下位の3設定は状態の条件を引き継ぐ。
		// Security の設計の観測、適用可能性と副作用。GitHub リポジトリ API 仕様、GitHub Code scanning API 仕様で、GitHub Free の非公開リポジトリで値が返らないことを実際の動作で確かめた
		VisibilityRetrievals: []RetrievalInVisibility{
			{Setting: setting.SecretScanningEnabled, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
			{Setting: setting.RepositoryPushProtection, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
			{Setting: setting.PrivateVulnerabilityReportingEnabled, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
			{Setting: setting.DefaultSetupState, UnavailableIn: repository.VisibilityPrivate, Meaning: VisibilityNotManagedByReco},
		},
		// Dependabot alerts を有効にする更新は Dependency graph を有効にし、無効にする更新は無効にする。reco は Dependency graph を観測しない。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、公式資料に記載がある
		UnobservedSideEffects: []UnobservedSideEffect{
			{Kind: SideEffectDependencyGraphEnabled, Cause: setting.DependabotAlerts, Desired: setting.BoolValue(true)},
			{Kind: SideEffectDependencyGraphDisabled, Cause: setting.DependabotAlerts, Desired: disabled},
		},
		// Dependabot security updates の取得で、reco は enabled: false と paused: true の組だけを知らない値として読む。
		// Security の設計の観測。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		UnknownValueNotations: []UnknownValueNotation{{Setting: setting.DependabotSecurityUpdates, Notation: "enabled: false with paused: true"}},
		// 前提の設定を無効にすると、GitHub が依存する設定も無効にする。並びは YAML 設定仕様の表の並び。
		// Security の設計の適用可能性と副作用。GitHub リポジトリ API 仕様で、実際の動作で確かめた
		Dependencies: []Dependency{
			{
				Prerequisite: setting.DependabotAlerts, Dependent: setting.DependabotSecurityUpdates,
				DisabledDependent: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled), DisabledKind: SideEffectDependabotSecurityUpdatesDisabled,
			},
			{Prerequisite: setting.SecretScanningEnabled, Dependent: setting.RepositoryPushProtection, DisabledDependent: disabled, DisabledKind: SideEffectPushProtectionDisabled},
		},
		UpdatePrerequisites: prerequisites,
		// GitHub は、構成の処理中の別の構成を 409 で拒否するため、Default setup の変更予定を一つの要求で送る。
		// Security の設計の論理的な設定変更と更新操作。GitHub Code scanning API 仕様で、実際の動作で確かめた
		ChangeGroupings: []ChangeGrouping{{
			Requests: GroupedInOneRequest,
			Members:  []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel},
		}},
		UpdateEndpointContracts: []UpdateEndpointContract{
			// 3つの有効化は、期待値が true なら PUT、false なら DELETE を送る。どれも、ほかの更新エンドポイントの設定を変えない
			// (Dependabot alerts の DELETE の影響は、変更に伴う副作用として設定の依存関係が持つ)。
			// Security の設計の更新方式。GitHub リポジトリ API 仕様で、実際の動作で確かめた
			wholeValueContract(EndpointDependabotAlerts, setting.DependabotAlerts),
			wholeValueContract(EndpointDependabotSecurityUpdates, setting.DependabotSecurityUpdates),
			wholeValueContract(EndpointPrivateVulnerabilityReporting, setting.PrivateVulnerabilityReportingEnabled),
			defaultSetupContract(processed),
		},
		// GitHub は、Default setup の更新を、言語が受け付けられないときと Actions が無効のときに 422 で、別の構成の検証の実行中に 409 で拒否する。
		// Actions の有効状態は更新の前提ではない (無効のあいだ Default setup は未構成に見える) ため、拒否の候補の事実として持つ。
		// Security の設計の更新方式。GitHub Code scanning API 仕様で、実際の動作で確かめた
		RejectionCauses: []RejectionCause{
			RejectedBecause(EndpointCodeScanningDefaultSetup, http.StatusUnprocessableEntity, CauseDefaultSetupLanguageNotAccepted).OnlyWhenSending(setting.DefaultSetupLanguages),
			RejectedBecause(EndpointCodeScanningDefaultSetup, http.StatusUnprocessableEntity, CauseDefaultSetupNeedsActions),
			RejectedBecause(EndpointCodeScanningDefaultSetup, http.StatusConflict, CauseDefaultSetupRunInProgress),
		},
	}
}

// defaultSetupContract は、Default setup の PATCH の契約を返す。processed は、受け付けたあとも処理を続ける設定 (下位の3設定) である。
// 変える設定だけを送り、GitHub は送らなかった項目を保存された値のまま保つ。
// Security の設計の更新方式。GitHub Code scanning API 仕様で、実際の動作で確かめた
func defaultSetupContract(processed []setting.Key) UpdateEndpointContract {
	c := wholeValueContract(EndpointCodeScanningDefaultSetup, setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel)
	c.ProcessedAfterAcceptance = processed
	return c
}
