package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// UpdateOperation は、論理的な設定変更を構成する更新操作について、承認の対象になる内容。
// 何をどの形の要求で送るかは、更新エンドポイントと送る値で決まり、要求の形への対応は GitHub 連携が持つ。
type UpdateOperation struct {
	// Endpoint は、この更新操作が更新要求を送る更新エンドポイント。
	Endpoint settingdef.UpdateEndpoint
	// SentValues は、この更新操作が更新エンドポイントに求める送る値で、一つ以上を持つ。先頭が、この更新操作を示す管理の単位の値である。
	// リポジトリリソースの削除は存在しないことを、Environment の作成は存在することを送る値にする。
	SentValues []settingdef.SentValue
	// PreconditionBases は、この更新操作の変更前提の基準。変わっていたことを報告するときに優先する順に並べる。
	PreconditionBases []PreconditionBasis
}

// PreconditionBasis は、変更前提の基準で、関係する現在値に当たる設定と、その承認時に予定した値の組。
type PreconditionBasis struct {
	Unit setting.Unit
	// AnticipatedValue は、承認時に予定した値。リポジトリリソースそのものでは、存在すること (値を伴う) か存在しないことである。
	AnticipatedValue AnticipatedValue
	// EnvironmentIdentityBasis は、Environment が存在すると予定したときに、存在に加えて確かめる同一性の基準。ほかではゼロ値。
	EnvironmentIdentityBasis EnvironmentIdentityBasis
	// RulesetIdentityBasis は、Ruleset が存在すると予定したときに、存在と値に加えて確かめる同一性の基準。ほかではゼロ値。
	RulesetIdentityBasis RulesetIdentityBasis
	// AnticipatedEnvironmentDeletionLoss は、Environment の削除の基準でだけ持つ、承認の前に示した削除で失われるもの。ほかでは nil。
	AnticipatedEnvironmentDeletionLoss *EnvironmentDeletionLoss
	// AnticipatedExistingBranch は、デフォルトブランチの基準でだけ持つ、承認時に存在すると予定したブランチ (宣言したブランチ) の名前。ほかでは空文字列。
	// 計画時に存在を確かめて適用可能と判断したため、承認のあとに消えていれば更新しない (General の設計の論理的な設定変更と更新操作)。
	AnticipatedExistingBranch string
}

// Unit は、この更新操作を示す管理の単位 (送る値の先頭の設定) を返す。
func (o UpdateOperation) Unit() setting.Unit {
	if len(o.SentValues) == 0 {
		return invariant.Violated[setting.Unit]("changeplan: update operation has no value to send")
	}
	return o.SentValues[0].Unit()
}

// ReflectsAfterProcessing は、この更新操作が、GitHub が受け付けたあとも処理を続け、その処理が終わるまで取得の結果に値を反映しない更新操作かを返す
// (ドメインモデルの現在状態・観測結果・観測失敗)。
func (o UpdateOperation) ReflectsAfterProcessing() bool {
	return reflectsAfterProcessing(o, settingdef.All())
}

// reflectsAfterProcessing は、更新操作 o の送る値に、設定の定義 d の更新エンドポイントの契約が受け付けたあとも処理を続けるとする設定が一つでもあるかを返す。
// 同じ更新エンドポイントへの更新操作でも、送る設定によって当たらないことがある。
func reflectsAfterProcessing(o UpdateOperation, d settingdef.Definitions) bool {
	processed := d.ContractOf(o.Endpoint).ProcessedAfterAcceptance
	return slices.ContainsFunc(o.SentValues, func(v settingdef.SentValue) bool {
		return slices.Contains(processed, v.Unit().Key())
	})
}

// operationOf は、変更予定 s の設定の値を送る更新操作を返す。
// 基準は、s の計画時の観測結果 (自身の基準)、sideEffectBases の基準、prerequisiteBases の基準の順である。
// 自身の基準は、参照先がブランチなら、期待値が名指すブランチの存在も予定する。承認のあとに消えたブランチへの更新を送らず未実行として示すため。
// 参照先が Environment なら存在を変更前提で確かめず、承認のあとに消えていれば GitHub が拒否して更新操作の失敗になる。
func operationOf(s SettingPlan, definitions settingdef.Definitions) UpdateOperation {
	var bases []PreconditionBasis
	if anticipatesOwnValue(s, definitions) {
		basis := PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)}
		for _, r := range definitions.ReferencesOf(s.Unit.Key()) {
			if r.Target() == settingdef.ReferenceBranch {
				basis.AnticipatedExistingBranch = r.Names(s.Desired)[0]
			}
		}
		bases = append(bases, basis)
	}
	bases = append(bases, sideEffectBases(s)...)
	bases = append(bases, prerequisiteBases(s, definitions.PrerequisitesOf(s.Unit.Key()))...)
	return settingOperation([]configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}, bases, definitions)
}

// settingOperation は、リポジトリ設定の管理設定 changed を、その先頭の設定を受け付ける更新エンドポイントへ送る更新操作を、基準 bases で返す。
// 送る値は sentValuesOf の規則で決まる。
func settingOperation(changed []configuration.ManagedSetting, bases []PreconditionBasis, definitions settingdef.Definitions) UpdateOperation {
	endpoint := definitions.UpdateEndpointOf(changed[0].Unit.Key())
	return UpdateOperation{Endpoint: endpoint, SentValues: sentValuesOf(changed, bases, endpoint, definitions), PreconditionBases: bases}
}

// anticipatesOwnValue は、変更予定 s の更新操作が、s の計画時の観測結果を自身の基準に載せるかを返す。
// 上位の設定の状態の取得条件で比較不能な変更予定で、その取得条件を s 自身の期待値が含む状態ではなく、先行する別の論理的な設定変更が成り立たせるときは載せない
// (ドメインモデルの承認と変更前提)。先行する変更が上位の設定を変えたあとの値は、計画時に観測できなかったため予定できない。
// 自身の期待値が成り立たせるときは、変える前の観測不能を予定し、承認のあとに上位の設定が変わっていれば送らない。
func anticipatesOwnValue(s SettingPlan, definitions settingdef.Definitions) bool {
	reason, ok := upperSettingStateReason(s.Observed)
	if !ok {
		return true
	}
	c, ok := definitions.UpperStateRetrievalExplaining(s.Unit.Key(), reason.Upper())
	return !ok || impliesRetrievalCondition(s.Unit.Key(), c, definitions)
}

// prerequisiteBases は、変更予定 s の期待値への変更が要する更新の前提 prerequisites のうち、満たさないときの応答が拒否でないものについて、
// 前提の設定が更新直前に取っていると見込む値を予定した基準を、事実の並びで返す。
// 成功を応答して反映しないか前提の設定を変える更新を、成り立たない前提のまま送らないため。拒否なら GitHub が値を変えないため載せない (ドメインモデルの承認と変更前提)。
// 計画時に前提が成り立たなかった場合は、先行する前提の設定の変更が成り立たせることが予定どおりの変化である。
func prerequisiteBases(s SettingPlan, prerequisites []settingdef.UpdatePrerequisite) []PreconditionBasis {
	var bases []PreconditionBasis
	for _, p := range prerequisites {
		if v, ok := p.AnticipatedPrerequisite(); ok && p.AppliesTo(s.Desired) {
			bases = append(bases, PreconditionBasis{Unit: relatedUnit(s.Unit, p.Prerequisite()), AnticipatedValue: AnticipateValue(v)})
		}
	}
	return bases
}

// sentValuesOf は、管理設定 changed を更新エンドポイント endpoint へ送る更新操作の送る値を、設定の定義 d の事実から返す (ドメインモデルの変更計画・論理的な設定変更・変更結果)。
// 並びは、changed の期待値 (計画の並び)、その期待値が含む状態の設定の値、契約の必須の項目のうちまだ送る値にないものの順である。
// 必須の項目の値は、同じ更新操作の変更前提の基準 bases が予定した値から取る。更新直前の値が送る値と違うまま送ると宣言されていない設定を変えるため、
// 変更前提で確かめる値と同じ値を送る (ドメインモデルの承認と変更前提)。値を予定した基準のない必須の項目は送る値を決められないため止まる。
func sentValuesOf(changed []configuration.ManagedSetting, bases []PreconditionBasis, endpoint settingdef.UpdateEndpoint, d settingdef.Definitions) []settingdef.SentValue {
	var sent []settingdef.SentValue
	for _, c := range changed {
		sent = append(sent, settingdef.SendValue(c.Unit, c.Desired))
	}
	for _, c := range changed {
		for _, implied := range d.ImpliedStatesOf(c.Unit.Key()) {
			if unit := relatedUnit(c.Unit, implied.Implied); !sendsTo(sent, unit) {
				sent = append(sent, settingdef.SendValue(unit, implied.Value))
			}
		}
	}
	for _, key := range d.ContractOf(endpoint).Required {
		if unit := relatedUnit(changed[0].Unit, key); !sendsTo(sent, unit) {
			sent = append(sent, settingdef.SendValue(unit, anticipatedValueOf(unit, bases)))
		}
	}
	return sent
}

// sendsTo は、送る値 sent が管理の単位 unit の値を含むかを返す。
func sendsTo(sent []settingdef.SentValue, unit setting.Unit) bool {
	return slices.ContainsFunc(sent, func(v settingdef.SentValue) bool { return v.Unit().Same(unit) })
}

// anticipatedValueOf は、変更前提の基準 bases のうち、管理の単位 unit の値を予定した基準の値を返す。なければ止まる。
func anticipatedValueOf(unit setting.Unit, bases []PreconditionBasis) setting.Value {
	for _, basis := range bases {
		if v, ok := basis.AnticipatedValue.Value(); ok && basis.Unit.Same(unit) {
			return v
		}
	}
	return invariant.Violated[setting.Value]("changeplan: required %s has no anticipated value to send", unit.String())
}
