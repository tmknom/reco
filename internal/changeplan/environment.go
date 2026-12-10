package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// protectionItem は、保護設定の項目 (Environments の設計の設定と管理の単位) の一つで、作成直後の値を持つ。
// 項目ごとの属性を一か所に置き、作成への吸収、更新操作、変更前提の基準が同じ定義から決まるようにする。
type protectionItem struct {
	key     setting.Key
	created setting.Value
}

// isEnvironmentCreation は、管理の単位 unit の変更予定が Environment の作成かを返す。
// Environment はリポジトリに属するため、その作成は常に確認済みの差分である。
func isEnvironmentCreation(unit setting.Unit, result ReconciliationResult, observed observation.SettingObservation[setting.Value]) bool {
	return unit.Key() == setting.EnvironmentResource && isConfirmedCreation(result, observed)
}

// isEnvironmentDeletion は、管理の単位 unit の変更予定が Environment の削除かを返す。
func isEnvironmentDeletion(unit setting.Unit, result ReconciliationResult, desired setting.Value) bool {
	return unit.Key() == setting.EnvironmentResource && isDeletion(result, desired)
}

// declaresEnvironmentAbsent は、管理の単位 unit と期待値 desired が、存在しないことを宣言した Environment そのものかを返す。
// 判定を呼び出し元ごとに組み立てて食い違わせないため、判定をここだけに置く。
func declaresEnvironmentAbsent(unit setting.Unit, desired setting.Value) bool {
	return unit.Key() == setting.EnvironmentResource && desired.Equal(setting.Absent())
}

// environmentNamesAtUpdate は、同じ変更計画の Environment の作成と削除を実行したあとに存在する見込みの Environment の名前を、GitHub 上の綴りで返す。
// 名前の数は reco が制御しない観測値のため、引くたびに走査しないよう集合で返す。
func environmentNamesAtUpdate(settings []reconciledSetting, observed observation.Result) map[string]struct{} {
	existing := observed.Environments().Existing
	names := make(map[string]struct{}, len(existing))
	for _, e := range existing {
		names[e.Name] = struct{}{}
	}
	for _, s := range settings {
		switch {
		case isEnvironmentCreation(s.Unit, s.Result, s.Observed):
			names[s.Unit.Environment().String()] = struct{}{}
		case isEnvironmentDeletion(s.Unit, s.Result, s.Desired):
			for _, name := range observedEnvironmentNames(s.Unit.Environment(), observed) {
				delete(names, name)
			}
		}
	}
	return names
}

// observedEnvironmentNames は、計画時の Environments の一覧のうち、宣言の名前 name と同じと判定した Environment の名前を、GitHub 上の綴りで一覧の並びで返す。
// 削除する Environment の名前の判定を呼び出し元ごとに組み立てて食い違わせないため、判定をここだけに置く。
func observedEnvironmentNames(name setting.EnvironmentName, observed observation.Result) []string {
	var names []string
	for _, e := range observed.Environments().Existing {
		if name.Compare(e.Name) == setting.NameSame {
			names = append(names, e.Name)
		}
	}
	return names
}

// environmentChangeOf は、Environment の変更予定 s を、それを含む論理的な設定変更にして返す。
// Environment そのものの変更予定は、削除なら削除の、そうでなければ作成の論理的な設定変更にする。存在しないことを宣言した Environment は中の設定の計画を持たない。
// 存在しない Environment のデプロイ元制限の変更予定は、同じ名前の作成の論理的な設定変更にまとめ、単独の論理的な設定変更にしないため偽を返す。
// 更新操作の並びと基準は Environments の設計の論理的な設定変更と更新操作に従う。
// 対にならない形（作成のない存在しないことを理由にした方式、存在が一致でない方式の不一致）と適用可能な比較不能の存在は、
// reconcile と judge が作らないため止まる。
func (r RepositoryPlan) environmentChangeOf(s SettingPlan) (LogicalChange, bool) {
	if s.IsEnvironmentDeletion() {
		return environmentDeletionOf(s), true
	}
	if s.Unit.Key() == setting.EnvironmentResource {
		return r.creationOf(s), true
	}
	if p, isProtectionItem := protectionItemOf(s.Unit.Key()); isProtectionItem {
		return r.protectionItemChangeOf(s, p)
	}
	environment, createdBySamePlan := r.environmentBasisOf(s)
	if createdBySamePlan {
		return LogicalChange{}, false
	}
	return LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}, Operations: deploymentBranchPolicyOperations(s, environment)}, true
}

// environmentDeletionOf は、Environment の削除の変更予定 s を、存在しないことを期待状態にし、存在しないことを送る削除の更新操作一つからなる論理的な設定変更にして返す。
// 基準は一つで、計画時の存在と ID に加えて、承認の前に示した削除で失われるものを載せる。示した内容と比べる内容を同じ値から取るため。
// 削除で失われるもののない削除 (失われる値を示せずに適用不能のはず。judge) と、計画時に観測した ID のない削除は、承認の前の検査 (checkEnvironmentDeletionBasis) が止める。
func environmentDeletionOf(s SettingPlan) LogicalChange {
	basis := s.existenceBasis()
	basis.AnticipatedEnvironmentDeletionLoss = s.EnvironmentDeletionLoss
	return LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}},
		Operations: []UpdateOperation{{
			Endpoint: settingdef.EnvironmentDeletionEndpoint(s.Unit.Environment()), SentValues: []settingdef.SentValue{settingdef.SendValue(s.Unit, setting.Absent())},
			PreconditionBases: []PreconditionBasis{basis},
		}},
	}
}

// CreatesEnvironment は、この更新操作が Environment の作成 (Environment が存在することを送る更新操作) かを返す。
func (o UpdateOperation) CreatesEnvironment() bool {
	return o.sendsEnvironmentExistence(setting.Present())
}

// DeletesEnvironment は、この更新操作が Environment の削除 (Environment が存在しないことを送る更新操作) かを返す。
func (o UpdateOperation) DeletesEnvironment() bool {
	return o.sendsEnvironmentExistence(setting.Absent())
}

// sendsEnvironmentExistence は、この更新操作が、Environment そのものの値として existence (存在することか存在しないこと) を送るかを返す。
func (o UpdateOperation) sendsEnvironmentExistence(existence setting.Value) bool {
	return slices.ContainsFunc(o.SentValues, func(v settingdef.SentValue) bool {
		value, isValue := v.Value()
		return isValue && v.Unit().Key() == setting.EnvironmentResource && value.Equal(existence)
	})
}

// creationOf は、Environment の作成の変更予定 s と、同じ名前のデプロイ元制限の変更予定と、同じ名前の Environment の作成直後の値と同じ保護設定の項目の宣言と、
// 同じ名前の Environment の中で存在しないことを宣言した変数の変更予定を、一つにまとめた論理的な設定変更を返す。
// 期待状態は、Environment、方式、担当者の集合、自己承認の禁止、デプロイの待機時間、管理者による迂回、存在しないことを宣言した変数 (計画の並び) の順である。
// 存在しない Environment の方式、担当者の集合、変数を基準に載せないのは、存在しないことの基準が成立すれば同じ理由の観測不能に必ずなり、確かめる条件が重なるため。
// 作成でない Environment の変更予定と、存在しないことを理由にした比較不能でない方式との組は、reconcile と judge が作らないため止まる。
func (r RepositoryPlan) creationOf(s SettingPlan) LogicalChange {
	if !s.IsEnvironmentCreation() {
		return invariant.Violated[LogicalChange]("changeplan: %s is a planned change other than a creation", s.Unit.String())
	}
	change := LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}}
	existence := []PreconditionBasis{s.existenceBasis()}
	// 方式の単位は作成の綴りで作り、期待状態と更新操作が作成と同じ綴りの名前を示すようにする
	policyUnit := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, s.Unit.Environment())
	policy, ok := r.settingPlanOf(policyUnit)
	if ok && !isOfAbsentEnvironment(policy) {
		return invariant.Violated[LogicalChange]("changeplan: creation of %s is paired with %s that is not of an absent environment", s.Unit.String(), policy.Unit.String())
	}
	if ok {
		change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: policyUnit, Desired: policy.Desired})
	}
	for _, p := range protectionItems() {
		unit := setting.EnvironmentSettingUnit(p.key, s.Unit.Environment())
		if plan, declared := r.settingPlanOf(unit); declared && isOfAbsentEnvironment(plan) && plan.Desired.SatisfiedBy(p.created) {
			change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: unit, Desired: plan.Desired})
		}
	}
	for _, variable := range r.Settings {
		if isDeclaredAbsentInAbsentEnvironment(variable) && variable.Unit.Environment().EqualFold(s.Unit.Environment()) {
			change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: variable.Unit, Desired: variable.Desired})
		}
	}
	endpoint := settingdef.EnvironmentEndpoint(s.Unit.Environment())
	present := settingdef.SendValue(s.Unit, setting.Present())
	if !ok {
		change.Operations = []UpdateOperation{{Endpoint: endpoint, SentValues: []settingdef.SentValue{present}, PreconditionBases: existence}}
		return change
	}
	desired := policy.Desired.DeploymentBranchPolicy()
	change.Operations = []UpdateOperation{{Endpoint: endpoint, SentValues: []settingdef.SentValue{present, modeOnly(policyUnit, desired.Mode())}, PreconditionBases: existence}}
	if desired.Mode() != setting.DeploymentBranchPolicySelected {
		return change
	}
	created := PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: CreatedByPrecedingOperation()}
	change.Operations = append(change.Operations, deploymentPatternOperations(policyUnit, created, emptySelected(), nil, desired.Patterns())...)
	return change
}

// protectionItemChangeOf は、保護設定の項目 p の変更予定 s を、同じ名前の Environment の基準と組み、
// その設定だけを送る更新操作からなる論理的な設定変更にして返す。作成との分け方と基準は Environments の設計の論理的な設定変更と更新操作に従う。
// 作成直後の値と同じ宣言は、更新操作を持たずに作成の期待状態に加わるため (creationOf)、偽を返す。
// 担当者をすべて外す変更と重なる自己承認の禁止は、担当者の論理的な設定変更に加わるため (withPreventSelfReviewOfRemoval)、偽を返す。
func (r RepositoryPlan) protectionItemChangeOf(s SettingPlan, p protectionItem) (LogicalChange, bool) {
	environment, createdBySamePlan := r.environmentBasisOf(s)
	if createdBySamePlan {
		if s.Desired.SatisfiedBy(p.created) {
			return LogicalChange{}, false
		}
		return protectionItemChange(s, environment, PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateValue(p.created)}), true
	}
	if s.Unit.Key() == setting.EnvironmentPreventSelfReview && r.removesEveryReviewer(s) {
		return LogicalChange{}, false
	}
	change := protectionItemChange(s, environment, PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)})
	if s.Unit.Key() == setting.EnvironmentReviewerSet && s.Desired.ReviewerSet().HasNoReviewers() {
		return r.withPreventSelfReviewOfRemoval(change, s), true
	}
	return change, true
}

// protectionItemChange は、保護設定の項目の変更予定 s の期待値だけを Environment の更新エンドポイントへ送る更新操作一つからなる論理的な設定変更を、基準 bases で返す。
func protectionItemChange(s SettingPlan, bases ...PreconditionBasis) LogicalChange {
	return LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}},
		Operations: []UpdateOperation{{
			Endpoint: settingdef.EnvironmentEndpoint(s.Unit.Environment()), SentValues: []settingdef.SentValue{settingdef.SendValue(s.Unit, s.Desired)}, PreconditionBases: bases,
		}},
	}
}

// removesEveryReviewer は、自己承認の禁止の不一致 s が、同じ Environment の担当者をすべて外す変更と重なるかを返す。
// 重なるとき、担当者をすべて外す更新が自己承認の禁止を偽にし、期待値 (宣言できるのは偽だけ) に届く。
// 担当者がいないことを宣言して一致したまま自己承認の禁止だけが違う形は、観測から生じず、送れば GitHub が拒むため止まる。
func (r RepositoryPlan) removesEveryReviewer(s SettingPlan) bool {
	reviewers, declared := r.settingPlanOf(setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, s.Unit.Environment()))
	if !declared || !reviewers.Desired.ReviewerSet().HasNoReviewers() {
		return false
	}
	if reviewers.Judgment.Result() != Mismatch {
		return invariant.Violated[bool]("changeplan: %s differs while %s declares no reviewers and matches", s.Unit.String(), reviewers.Unit.String())
	}
	return true
}

// withPreventSelfReviewOfRemoval は、担当者をすべて外す論理的な設定変更 change に、GitHub が同時に偽にする同じ Environment の自己承認の禁止を、
// 計画時の値のまま変わっていないことを確かめる基準として加えて返す。宣言の有無によらず加え、承認のあとに外部主体が変えた値を示さないまま失わせないようにする。
func (r RepositoryPlan) withPreventSelfReviewOfRemoval(change LogicalChange, s SettingPlan) LogicalChange {
	operation := &change.Operations[0]
	operation.PreconditionBases = append(operation.PreconditionBases, sideEffectBases(s)...)
	change.SideEffectSettings = sideEffectSettingsOf(s)
	declared, ok := r.settingPlanOf(setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, s.Unit.Environment()))
	if !ok {
		return change
	}
	operation.PreconditionBases = append(operation.PreconditionBases, PreconditionBasis{Unit: declared.Unit, AnticipatedValue: AnticipateUnchanged(declared.Observed)})
	if declared.Judgment.Result() == Mismatch {
		change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: declared.Unit, Desired: declared.Desired})
	}
	return change
}

// environmentBasisOf は、Environment の中の設定の変更予定 s が組む、同じ名前の Environment の基準を返す。
// 計画時に存在した Environment では存在と ID の基準を、同じ変更計画が作成する Environment では先行する論理的な設定変更が作成した Environment の基準と真を返す。
// 対にならない形 (存在の計画のない設定、存在が一致なのに不一致でない設定、作成なのに存在しないことを理由にした比較不能でない設定) は、
// reconcile と judge が作らないため止まる。
func (r RepositoryPlan) environmentBasisOf(s SettingPlan) (basis PreconditionBasis, createdBySamePlan bool) {
	existence, ok := r.settingPlanOf(setting.EnvironmentUnit(s.Unit.Environment()))
	switch {
	case ok && existence.Judgment.Result() == Match && s.Judgment.Result() == Mismatch:
		return existence.existenceBasis(), false
	case ok && existence.IsEnvironmentCreation() && isOfAbsentEnvironment(s):
		return existence.createdBasis(), true
	}
	return invariant.Violated[PreconditionBasis]("changeplan: %s has no environment plan to pair with", s.Unit.String()), false
}

// protectionItems は、保護設定の項目を計画の並び (YAML 設定仕様の表の並び) で返す。
// 作成直後の値は、本文のない作成も方式だけの作成も、required_reviewers と wait_timer の保護ルールを持たず、can_admins_bypass が true の Environment を作ると
// 確かめたことから決まる (Environments の設計の論理的な設定変更と更新操作)。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func protectionItems() []protectionItem {
	return []protectionItem{
		{key: setting.EnvironmentReviewerSet, created: setting.ReviewerSetValue(setting.ReviewerSetOf(nil))},
		{key: setting.EnvironmentPreventSelfReview, created: setting.BoolValue(false)},
		{key: setting.EnvironmentWaitTimer, created: setting.WaitTimerValue(0)},
		{key: setting.EnvironmentAdminBypass, created: setting.BoolValue(true)},
	}
}

// protectionItemOf は、key が保護設定の項目のとき、その設定と真を返す。
func protectionItemOf(key setting.Key) (protectionItem, bool) {
	for _, p := range protectionItems() {
		if p.key == key {
			return p, true
		}
	}
	return protectionItem{}, false
}

// absentParentApplicability は、属する先のリポジトリリソース (種類 parent) が存在しないために比較不能な変更予定 s の適用可能性と真を返す。
// 属する先が Environment の、Environment の中の設定と変数だけを判断し、ほかの組では偽を返す。
// 作成する Environment の中の設定の更新の前提は、作成直後の値を前提の設定の観測値として判断する (observedAtUpdate)。
func absentParentApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions, parent setting.Key) (Applicability, bool) {
	key := s.Unit.Key()
	if parent == setting.EnvironmentResource && key.HasEnvironmentName() && key != setting.EnvironmentResource {
		// Environment の宣言は、方式や変数だけを書いても存在の宣言を兼ねるため、同じ変更計画が先にその Environment を作成する
		if !createsEnvironment(settings, s.Unit.Environment()) {
			return invariant.Violated[Applicability]("changeplan: %s is not comparable without the creation of its environment", s.Unit.String()), true
		}
		if a, ok := prerequisiteApplicability(s, settings, observed, definitions.PrerequisitesOf(key)); ok {
			return a, true
		}
		return Applicable(), true
	}
	return Applicability{}, false
}

// environmentDeletionLossSideEffects は、Environment の削除が失わせるもの loss のうち、一緒に消える変数と Secret を、計画時に一つ以上を観測した種類だけ、変数、Secret の順に副作用として返す。
// 副作用は一覧を持たず、示す一覧と変更前提で比べる一覧は loss だけが持つ。示す内容と比べる内容を二か所で持たないため。
// 適用不能な削除は loss を持たず、更新しないため副作用を添えない (呼び出し元が loss のある計画に限る)。
func environmentDeletionLossSideEffects(loss EnvironmentDeletionLoss) []SideEffect {
	var effects []SideEffect
	if len(loss.Variables) > 0 {
		effects = append(effects, SideEffect{Kind: settingdef.SideEffectEnvironmentVariablesDeleted})
	}
	if len(loss.Secrets) > 0 {
		effects = append(effects, SideEffect{Kind: settingdef.SideEffectEnvironmentSecretsDeleted})
	}
	return effects
}

// sendsNoUpdate は、Environment の中の設定の変更予定 s が、自分の更新操作を送らずに期待値になるかを返す。更新操作を持たない変更予定には更新の前提を当てない。
// 当たるのは、同じ変更計画が作成する Environment の保護設定の項目で、期待値が作成直後の値で充足されるもの (作成に吸収される。creationOf) と、
// 同じ変更計画のほかの変更が決める値 (valueDecidedByOtherChange) が期待値を充足するもの (protectionItemChangeOf) である。
func sendsNoUpdate(s reconciledSetting, settings []reconciledSetting) bool {
	if p, ok := protectionItemOf(s.Unit.Key()); ok && createsEnvironment(settings, s.Unit.Environment()) && s.Desired.SatisfiedBy(p.created) {
		return true
	}
	v, _, decided := valueDecidedByOtherChange(s, settings)
	return decided && s.Desired.SatisfiedBy(v)
}

// valueDecidedByOtherChange は、Environment の中の設定の変更予定 s の値を、同じ変更計画のほかの変更が最後に決めるとき、その値と、値を決める変更の設定と、真を返す。
// 決めなければ偽を返す。
// 担当者の集合を一人もいないと宣言した Environment の自己承認の禁止が当たり、値は偽、決める変更の設定は担当者の集合である。
// 担当者をすべて外す更新か作成が、GitHub に自己承認の禁止を偽にさせるため (Environments の設計の適用可能性と副作用)。
// 期待値がこの値と違えば、自分の更新を先に送っても、あとの担当者を外す変更が値を偽にして期待値にならず、後に送れば担当者がいない前提の崩れた状態で送ることになる。
func valueDecidedByOtherChange(s reconciledSetting, settings []reconciledSetting) (value setting.Value, by setting.Key, decided bool) {
	if s.Unit.Key() != setting.EnvironmentPreventSelfReview {
		return setting.Value{}, "", false
	}
	reviewers, declared := reconciledSettingOf(settings, setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, s.Unit.Environment()))
	if declared && reviewers.Desired.ReviewerSet().HasNoReviewers() {
		return setting.BoolValue(false), setting.EnvironmentReviewerSet, true
	}
	return setting.Value{}, "", false
}

// observedAtUpdate は、管理の単位 unit の設定の、更新の時点の観測結果を返す。
// 同じ変更計画が作成する Environment の保護設定の項目は、計画時には属する先がなく観測不能のため、作成直後の値の観測値に読み替える。ほかは計画時の観測結果である。
// 作成直後の値は、本文のない作成も方式だけの作成も同じ値の Environment を作ると確かめたことから決まる (protectionItems)。
func observedAtUpdate(unit setting.Unit, settings []reconciledSetting, observed observation.Result) observation.SettingObservation[setting.Value] {
	if p, ok := protectionItemOf(unit.Key()); ok && createsEnvironment(settings, unit.Environment()) {
		return observation.Observed(p.created)
	}
	return observed.Setting(unit)
}

// createsEnvironment は、照合した管理設定 settings が、name の Environment の作成を含むかを返す。
func createsEnvironment(settings []reconciledSetting, name setting.EnvironmentName) bool {
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return isEnvironmentCreation(s.Unit, s.Result, s.Observed) && s.Unit.Environment().EqualFold(name)
	})
}

// environmentVariableOperationOf は、Environment Variable の変更予定 s の更新操作を、同じ名前の Environment の存在の計画と組んで返す。
// 基準は Environments の設計の論理的な設定変更と更新操作に従い、計画時に存在した Environment では Environment (ID を含む)、変数の順、
// 同じ変更計画が作成する Environment では、先行する論理的な設定変更が作成した Environment、変数が存在しないことの順である。
// 作成する Environment の中で存在しないことを宣言した変数は、更新操作を持たずに作成の期待状態に加わるため (creationOf)、偽を返す。
func (r RepositoryPlan) environmentVariableOperationOf(s SettingPlan) (UpdateOperation, bool) {
	environment, createdBySamePlan := r.environmentBasisOf(s)
	anticipated := AnticipateUnchanged(s.Observed)
	if createdBySamePlan {
		if isDeclaredAbsentInAbsentEnvironment(s) {
			return UpdateOperation{}, false
		}
		anticipated = AnticipateValue(setting.Absent())
	}
	operation := variableOperationOf(s, anticipated)
	operation.PreconditionBases = append([]PreconditionBasis{environment}, operation.PreconditionBases...)
	return operation, true
}

// deploymentBranchPolicyOperations は、存在する Environment のデプロイ元制限の不一致 s を実現する更新操作を、実行順に返す。
// environment は、その Environment の存在と ID の基準である。
func deploymentBranchPolicyOperations(s SettingPlan, environment PreconditionBasis) []UpdateOperation {
	observed, _ := s.Observed.Value()
	before, after := observed.DeploymentBranchPolicy(), s.Desired.DeploymentBranchPolicy()
	if before.Mode() == setting.DeploymentBranchPolicySelected && after.Mode() == setting.DeploymentBranchPolicySelected {
		return deploymentPatternOperations(s.Unit, environment, before, before.PatternsNotIn(after), after.PatternsNotIn(before))
	}
	operations := []UpdateOperation{{
		Endpoint: settingdef.EnvironmentEndpoint(s.Unit.Environment()), SentValues: []settingdef.SentValue{modeOnly(s.Unit, after.Mode())},
		PreconditionBases: []PreconditionBasis{environment, {Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)}},
	}}
	if after.Mode() != setting.DeploymentBranchPolicySelected {
		return operations
	}
	return append(operations, deploymentPatternOperations(s.Unit, environment, emptySelected(), nil, after.Patterns())...)
}

// emptySelected は、方式の PUT か作成のあとに予定する、方式 selected で個別パターンが空の値を返す。
func emptySelected() setting.DeploymentBranchPolicy {
	return setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{})
}

// modeOnly は、デプロイ元制限の管理の単位 unit に、方式 mode を送る送る値を返す。Environment の更新エンドポイントは方式だけを受け、
// 個別パターンは別の更新エンドポイントで一つずつ送るため、個別パターンを持たない値にする。
func modeOnly(unit setting.Unit, mode setting.DeploymentBranchPolicyMode) settingdef.SentValue {
	return settingdef.SendValue(unit, setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(mode)))
}

// deploymentPatternOperations は、個別パターンを取り除く更新操作、加える更新操作の順に並べる。
// from は最初の更新操作の基準のデプロイ元制限で、各更新操作の基準は、直前までの更新操作を反映した値にする。
func deploymentPatternOperations(unit setting.Unit, environment PreconditionBasis, from setting.DeploymentBranchPolicy, remove, add []setting.DeploymentPattern) []UpdateOperation {
	patterns := slices.Clone(from.Patterns())
	var operations []UpdateOperation
	next := func(endpoint settingdef.UpdateEndpoint, pattern setting.DeploymentPattern) {
		base := setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy(patterns))
		operations = append(operations, UpdateOperation{
			Endpoint: endpoint, SentValues: []settingdef.SentValue{settingdef.SendDeploymentPattern(unit, pattern)},
			PreconditionBases: []PreconditionBasis{environment, {Unit: unit, AnticipatedValue: AnticipateValue(base)}},
		})
	}
	for _, pattern := range remove {
		next(settingdef.DeploymentPatternRemovalEndpoint(unit.Environment()), pattern)
		patterns = slices.DeleteFunc(patterns, func(p setting.DeploymentPattern) bool { return p == pattern })
	}
	for _, pattern := range add {
		next(settingdef.DeploymentPatternAdditionEndpoint(unit.Environment()), pattern)
		patterns = append(patterns, pattern)
	}
	return operations
}

// existenceBasis は、Environment の存在の計画 s を、計画時の存在の観測結果と ID を承認時に予定した値にした基準にして返す。
func (s SettingPlan) existenceBasis() PreconditionBasis {
	return PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed), EnvironmentIdentityBasis: s.EnvironmentIdentityBasis}
}

// createdBasis は、Environment の作成の計画 s について、後続の論理的な設定変更が、先行する論理的な設定変更 (s の作成) が作成した Environment を予定する基準を返す。
// 作り直された Environment も中の設定は作成直後の値で、変数を持たないため、中の設定や変数の基準だけでは作成のあとの作り直しを見分けられない。
func (s SettingPlan) createdBasis() PreconditionBasis {
	return PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: CreatedByPrecedingChange()}
}

// isOfAbsentEnvironment は、s が、属する Environment が存在しないことを理由に比較不能な、方式か変数の計画かを返す。
func isOfAbsentEnvironment(s SettingPlan) bool {
	return s.Judgment.Result() == NotComparable && s.Observed.UnavailableReason() == observation.ParentExistence(setting.EnvironmentResource)
}

// isDeclaredAbsentInAbsentEnvironment は、s が、属する Environment が存在しないことを理由に比較不能な、存在しないことを宣言した変数の計画かを返す。
func isDeclaredAbsentInAbsentEnvironment(s SettingPlan) bool {
	return s.Unit.Key() == setting.EnvironmentVariable && isOfAbsentEnvironment(s) && s.Desired.Equal(setting.Absent())
}
