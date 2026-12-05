package apply

import (
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// unexpectedOutsideChange は、変更対象外の設定の予期しない変化。どの設定かと、更新直前と更新後の観測結果を持つ。
type unexpectedOutsideChange struct {
	setting       outsideSetting
	before, after outsideObservation
}

// outsideSetting は、更新の前後で比べた変更対象外の設定の識別。
type outsideSetting struct {
	unit setting.Unit
	// item は、unit の設定グループの省略した項目だけを比べたときの、その項目。値の全体か方式を比べたときは空。
	item optionalItem
}

// optionalItem は、設定グループの省略できる項目のキー。
type optionalItem string

// useImmutableSubjectItem は、subject のカスタマイズの省略できる項目。
const useImmutableSubjectItem optionalItem = "use_immutable_subject"

// outsideObservation は、予期しない変化とした設定の、一つの観測の時点の観測結果。観測値か、知らない値のどちらか。
// ほかの理由の観測不能を含む組は変化にならず記録に現れないため、理由を持つ観測結果の型 (github.SettingObservation) を使わない。
type outsideObservation struct {
	value    outsideValue
	observed bool
}

// outsideValue は、変更対象外の設定として比べた値。設定の値か、デプロイ元制限の方式のどちらか一方を持つ。
// 方式を setting.DeploymentBranchPolicyValue で持たないのは、方式が selected のとき個別パターンが一つもない値と区別できなくなるため。
// どちらを持つかは mode が空でないかで決まる。空の方式は定義されていないため。settingOutsideValue と observedOutsideMode でだけ作る。
type outsideValue struct {
	value setting.Value
	mode  setting.DeploymentBranchPolicyMode
}

// unexpectedOutsideChanges は、change の変更対象外の設定について、更新後の観測 after での予期しない変化を返す。
// before は、開始した更新操作の分だけの直前の観測である。
// ドメインモデルの観測の時点の定めに従い、更新エンドポイントごとに、それへ送った最初の更新操作の直前と比べる。
// Environment の PUT は、どの種類も、宛先の Environment のデプロイ元制限の方式と保護設定を、その更新操作の直前と比べる。同じ更新エンドポイントが受け付ける設定のため。
// 個別パターンの更新操作は、その更新エンドポイントで reco が観測するのが個別パターンの集合だけのため、比べない。
// Repository Variable と Environment Variable の更新操作も、その更新エンドポイントで reco が観測するのがその変数だけのため、比べない。
// Environment Variable の更新操作は Environment を宛先に含むが、Environment の保護設定は別の更新エンドポイントの設定である。
// Ruleset の更新エンドポイントが受け付けるのは Ruleset の値だけのため、ほかの設定は比べない。
// Ruleset は、作成、値の変更、削除のどれも比べない。値の変更は値の全体を送り、宛先の Ruleset の値は期待状態の確認が比べる。作成は更新直前に、削除は更新後に、比べる値がない。
// Environment の削除も比べない。その更新エンドポイントで reco が観測するのは宛先の Environment とそれに属する変数と Secret だけで、どれも削除で失われると示したもののため、更新後に比べる値がない。
// 比べる範囲はアーキテクチャ設計の未管理設定を保全する更新方式と、設定ごとの設計の更新方式に従う。
func unexpectedOutsideChanges(change changeplan.LogicalChange, before []github.ObservationResult, after github.ObservationResult) []unexpectedOutsideChange {
	var changes []unexpectedOutsideChange
	var compared []github.UpdateEndpoint
	for i, b := range before {
		operation := change.Operations[i]
		switch operation.Kind {
		case changeplan.SettingUpdate, changeplan.MergeMethodsUpdate, changeplan.DefaultSetupUpdate:
			endpoint, _ := operation.Endpoint()
			if !slices.Contains(compared, endpoint) {
				compared = append(compared, endpoint)
				changes = append(changes, outsideChangesAt(endpoint, change.ExcludedFromOutsideSettings(), b, after)...)
				changes = append(changes, oidcSubjectOmittedItemChanges(operation, b, after)...)
			}
			continue
		case changeplan.EnvironmentCreation, changeplan.EnvironmentCreationWithMode, changeplan.DeploymentBranchPolicyModeUpdate,
			changeplan.ReviewerSetUpdate, changeplan.PreventSelfReviewUpdate, changeplan.WaitTimerUpdate, changeplan.AdminBypassUpdate:
			changes = append(changes, environmentPutOutsideChanges(operation.Unit.Environment, change.ExcludedFromOutsideSettings(), b, after)...)
			continue
		case changeplan.DeploymentPatternAddition, changeplan.DeploymentPatternRemoval,
			changeplan.RepositoryVariableCreation, changeplan.RepositoryVariableValueUpdate, changeplan.RepositoryVariableDeletion,
			changeplan.EnvironmentVariableCreation, changeplan.EnvironmentVariableValueUpdate, changeplan.EnvironmentVariableDeletion,
			changeplan.RulesetCreation, changeplan.RulesetValueUpdate, changeplan.RulesetDeletion, changeplan.EnvironmentDeletion:
			continue
		}
		return invariant.UnhandledCase[[]unexpectedOutsideChange](operation.Kind)
	}
	return changes
}

// outsideChangesAt は、更新要求を送った endpoint で観測する設定のうち、変更対象外の設定から除く excluded に含まれないものについて、
// 更新直前と更新後の観測値の差を返す。
// 観測は設定の領域の単位で読むが、同じ設定の領域でも別の更新エンドポイントの設定は更新操作の影響を受けないため比べない。
// 片方でも観測不能な設定の比べ方は observationChange に従う。
func outsideChangesAt(endpoint github.UpdateEndpoint, excluded []setting.Unit, before, after github.ObservationResult) []unexpectedOutsideChange {
	var changes []unexpectedOutsideChange
	for _, key := range endpoint.ObservedSettings() {
		unit := setting.Unit{Key: key}
		if slices.ContainsFunc(excluded, unit.Same) {
			continue
		}
		if b, a, changed := observationChange(before.Setting(unit), after.Setting(unit), setting.Value.Equal, settingOutsideValue); changed {
			changes = append(changes, unexpectedOutsideChange{setting: outsideSetting{unit: unit}, before: b, after: a})
		}
	}
	return changes
}

// oidcSubjectOmittedItemChanges は、更新操作の値が省略した subject のカスタマイズの項目 (use_immutable_subject) について、更新直前と更新後の観測値の差を返す。
// 省略した項目は更新要求で送らず GitHub が保持する値に任せるため、期待状態の確認は比べない。そのため、更新操作の影響を受けていない保証をここで与える。
// 値が項目を宣言しているときは、期待状態の確認が比べるため返さない。
// どちらかの観測で値が返らなければ比べず、省略した項目を GitHub が保持した確認結果を保全の根拠にする (Actions の設計の更新方式)。
func oidcSubjectOmittedItemChanges(operation changeplan.UpdateOperation, before, after github.ObservationResult) []unexpectedOutsideChange {
	if operation.Unit.Key != setting.OIDCSubject || operation.Value.OIDCSubjectCustomization().UseImmutableSubject != nil {
		return nil
	}
	beforeCustomization, beforeOK := before.OIDCSubject.Customization.Value()
	afterCustomization, afterOK := after.OIDCSubject.Customization.Value()
	if !beforeOK || !afterOK {
		return nil
	}
	b := *beforeCustomization.UseImmutableSubject
	a := *afterCustomization.UseImmutableSubject
	if b == a {
		return nil
	}
	return []unexpectedOutsideChange{{
		setting: outsideSetting{unit: setting.Unit{Key: setting.OIDCSubject}, item: useImmutableSubjectItem},
		before:  observedOutside(setting.BoolValue(b)), after: observedOutside(setting.BoolValue(a)),
	}}
}

// environmentPutOutsideChanges は、宣言の名前 name の Environment のデプロイ元制限の方式と保護設定のうち、変更対象外の設定から除く excluded に含まれないものについて、
// 更新直前と更新後の観測の差を、方式、保護設定の項目の順に返す。
// デプロイ元制限は方式だけを比べ、個別パターンは別の更新エンドポイントの設定のため比べない。
// 比べる範囲はアーキテクチャ設計の未管理設定を保全する更新方式と、設定ごとの設計の更新方式に従う。
// どちらかの観測で存在しない Environment は、比べる値がないため返さない。作成の直前がこれに当たる。
func environmentPutOutsideChanges(name setting.EnvironmentName, excluded []setting.Unit, before, after github.ObservationResult) []unexpectedOutsideChange {
	b, beforeOK := before.Environments.Lookup(name).Existing()
	a, afterOK := after.Environments.Lookup(name).Existing()
	if !beforeOK || !afterOK {
		return nil
	}
	var changes []unexpectedOutsideChange
	policy := setting.Unit{Key: setting.EnvironmentDeploymentBranchPolicy, Environment: name}
	if !slices.ContainsFunc(excluded, policy.Same) && b.DeploymentBranchPolicyMode != a.DeploymentBranchPolicyMode {
		changes = append(changes, unexpectedOutsideChange{
			setting: outsideSetting{unit: policy},
			before:  observedOutsideMode(b.DeploymentBranchPolicyMode), after: observedOutsideMode(a.DeploymentBranchPolicyMode),
		})
	}
	return append(changes, environmentProtectionChanges(name, excluded, b.Protection, a.Protection)...)
}

// environmentProtectionChanges は、宣言の名前 name の Environment の保護設定の項目のうち、変更対象外の設定から除く excluded に含まれないものについて、
// 更新直前 before と更新後 after の差を、待機時間、担当者の集合、自己承認の禁止、管理者による迂回の順に返す。
// 担当者の集合は、管理設定の照合と同じ判定で比べる。片方でも観測不能なときの比べ方は observationChange に従う。
func environmentProtectionChanges(name setting.EnvironmentName, excluded []setting.Unit, before, after github.EnvironmentProtection) []unexpectedOutsideChange {
	unit := func(key setting.Key) setting.Unit {
		return setting.Unit{Key: key, Environment: name}
	}
	compared := func(key setting.Key) bool {
		return !slices.ContainsFunc(excluded, unit(key).Same)
	}
	var changes []unexpectedOutsideChange
	if compared(setting.EnvironmentWaitTimer) && before.WaitTimer != after.WaitTimer {
		changes = append(changes, unexpectedOutsideChange{
			setting: outsideSetting{unit: unit(setting.EnvironmentWaitTimer)},
			before:  observedOutside(setting.WaitTimerValue(before.WaitTimer)), after: observedOutside(setting.WaitTimerValue(after.WaitTimer)),
		})
	}
	if compared(setting.EnvironmentReviewerSet) {
		if b, a, changed := observationChange(before.ReviewerSet, after.ReviewerSet, sameReviewerSet, reviewerSetOutsideValue); changed {
			changes = append(changes, unexpectedOutsideChange{setting: outsideSetting{unit: unit(setting.EnvironmentReviewerSet)}, before: b, after: a})
		}
	}
	if compared(setting.EnvironmentPreventSelfReview) && before.PreventSelfReview != after.PreventSelfReview {
		changes = append(changes, unexpectedOutsideChange{
			setting: outsideSetting{unit: unit(setting.EnvironmentPreventSelfReview)},
			before:  observedOutside(setting.BoolValue(before.PreventSelfReview)), after: observedOutside(setting.BoolValue(after.PreventSelfReview)),
		})
	}
	if compared(setting.EnvironmentAdminBypass) && before.AdminBypass != after.AdminBypass {
		changes = append(changes, unexpectedOutsideChange{
			setting: outsideSetting{unit: unit(setting.EnvironmentAdminBypass)},
			before:  observedOutside(setting.BoolValue(before.AdminBypass)), after: observedOutside(setting.BoolValue(after.AdminBypass)),
		})
	}
	return changes
}

// observationChange は、変更対象外の設定の更新直前 before と更新後 after の観測結果が予期しない変化かを判定し、変化なら両側の観測結果と真を返す。
// 両方が観測値なら equal で比べ、value で比べた値に写す。片方が知らない値で、もう片方が観測値なら、知らない値は reco の知るどの値とも異なり、値が変わったことは確かなため変化とする。
// 上位の設定から理由を引き継いだ観測不能は、その設定の値が知らない値とは限らないため、比べる設定に含めない。
// それ以外の観測不能を含む組は、比べる値がなく変化としない。知らない値どうしも、同じ値かを判断できないため比べない。
func observationChange[T any](before, after github.SettingObservation[T], equal func(T, T) bool, value func(T) outsideValue) (outsideObservation, outsideObservation, bool) {
	b, beforeOK := before.Value()
	a, afterOK := after.Value()
	switch {
	case beforeOK && afterOK:
		return outsideObservation{value: value(b), observed: true}, outsideObservation{value: value(a), observed: true}, !equal(b, a)
	case beforeOK && after.HasUnknownValue():
		return outsideObservation{value: value(b), observed: true}, outsideObservation{}, true
	case afterOK && before.HasUnknownValue():
		return outsideObservation{}, outsideObservation{value: value(a), observed: true}, true
	}
	return outsideObservation{}, outsideObservation{}, false
}

// observedOutside は、設定の値 v を観測値とする観測結果を返す。
func observedOutside(v setting.Value) outsideObservation {
	return outsideObservation{value: settingOutsideValue(v), observed: true}
}

// observedOutsideMode は、デプロイ元制限の方式 mode を観測値とする観測結果を返す。
func observedOutsideMode(mode setting.DeploymentBranchPolicyMode) outsideObservation {
	return outsideObservation{value: outsideValue{mode: mode}, observed: true}
}

// settingOutsideValue は、設定の値 v を比べた値に写す。
func settingOutsideValue(v setting.Value) outsideValue {
	return outsideValue{value: v}
}

// reviewerSetOutsideValue は、担当者の集合 s を比べた値に写す。
func reviewerSetOutsideValue(s setting.ReviewerSet) outsideValue {
	return settingOutsideValue(setting.ReviewerSetValue(s))
}

// sameReviewerSet は、担当者の集合 a と b が、管理設定の照合と同じ判定で同じかを返す。
func sameReviewerSet(a, b setting.ReviewerSet) bool {
	return setting.ReviewerSetValue(a).Equal(setting.ReviewerSetValue(b))
}
