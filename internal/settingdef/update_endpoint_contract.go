package settingdef

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// UpdateEndpointContract は更新エンドポイントの契約で、一つの更新エンドポイントについて、送り方と比べる設定を決める事実。
// 設定はリポジトリリソースの名前を持たない形で持ち、宛先の名前で管理の単位に解くのは引くメソッドが行う。
type UpdateEndpointContract struct {
	Endpoint UpdateEndpointKind
	// Accepts は、この更新エンドポイントが受け付ける設定。
	Accepts []setting.Key
	// Observed は、この更新エンドポイントへの更新操作の影響が及び得る設定のうち reco が観測するものと、観測する部分。
	// 変更対象外の設定はここから導く。並びは変更対象外の設定の変化を示す並びである。
	// 観測する部分は、この更新エンドポイントが設定の値のうち扱う部分でもあり、送る値もその部分に限る (CheckSentValues)。
	// どちらも、更新エンドポイントがその部分の外に触れないという一つの GitHub の事実から決まるため、別の事実に分けない。
	// リポジトリリソースそのものは、論理的な設定変更が変えるか、削除で失われると示したものにしかならないため挙げない。
	Observed []ObservedSetting
	// Required は、この更新エンドポイントの必須の項目で、どの設定を変える更新要求も値を送らなければならない設定。
	Required []setting.Key
	// ProcessedAfterAcceptance は、送ると GitHub が受け付けたあとも処理を続け、終わるまで取得に値を反映しない設定。
	ProcessedAfterAcceptance []setting.Key
	// Sends は、一つの更新要求が送る部分。
	Sends SentPart
	// Deletes は、この更新エンドポイントが宛先のリポジトリリソースを削除すること。削除の更新操作はリポジトリリソースそのものに存在しないことを送り、
	// ほかの更新操作は存在しないことを送らない。
	Deletes bool
	// RejectsMissingDestination は、宛先のリポジトリリソースか、宛先が属するリポジトリリソースがなければ、GitHub がこの更新エンドポイントへの更新要求を 404 で拒否すること。
	// 宛先が更新直前の観測のあとに消された可能性を、原因の候補として導くために持つ。
	RejectsMissingDestination bool
}

// ObservedSetting は、更新エンドポイントの契約の中の、reco が観測する一つの設定の形と、その値のうち観測する部分。
// 宛先の名前で管理の単位に解いたものは ObservedSettingAtEndpoint である。
type ObservedSetting struct {
	Key  setting.Key
	Part ObservedPart
}

// ObservedPart は、更新エンドポイントで reco が観測する設定の値のうち、観測する部分。
type ObservedPart int

// ゼロ値を定義済みの部分と取り違えないよう 1 から始める。
const (
	// ObservedWholeValue は、設定の値の全体。
	ObservedWholeValue ObservedPart = iota + 1
	// ObservedDeploymentBranchPolicyMode は、デプロイ元制限の方式だけ。個別パターンは別の更新エンドポイントで一つずつ加えて取り除く。
	ObservedDeploymentBranchPolicyMode
)

// ObservedSettingAtEndpoint は、更新エンドポイントで reco が観測する一つの設定を、宛先の名前で管理の単位に解いたものと、その値のうち観測する部分。
// 契約の事実からだけ作るよう、フィールドを公開せず Definitions.ObservedSettingsAt でだけ作る。
type ObservedSettingAtEndpoint struct {
	unit setting.Unit
	part ObservedPart
}

// SentPart は、更新エンドポイントへの一つの更新要求が送る部分。
type SentPart int

// ゼロ値を定義済みの部分と取り違えないよう 1 から始める。
const (
	// SentWholeValue は、設定の値の全体。
	SentWholeValue SentPart = iota + 1
	// SentElementToAdd は、加える要素 (個別パターン) 一つ。
	SentElementToAdd
	// SentElementToRemove は、取り除く要素 (個別パターン) 一つ。
	SentElementToRemove
)

// UpdateEndpointOf は、リポジトリ設定 key を受け付ける更新エンドポイントを返す。
// リポジトリリソースに関わる形は宛先の名前が要るため、名前を持たずに引くこのメソッドでは扱わずに止まる。
func (d Definitions) UpdateEndpointOf(key setting.Key) UpdateEndpoint {
	if key.HasEnvironmentName() || key.HasVariableName() || key.HasRulesetName() {
		return invariant.Violated[UpdateEndpoint]("settingdef: no update endpoint for %s without the name of its repository resource", key)
	}
	for _, c := range d.UpdateEndpointContracts {
		if slices.Contains(c.Accepts, key) {
			return UpdateEndpoint{kind: c.Endpoint}
		}
	}
	return invariant.Violated[UpdateEndpoint]("settingdef: no update endpoint accepts %s", key)
}

// ContractOf は、e の種類の更新エンドポイントの契約を返す。
func (d Definitions) ContractOf(e UpdateEndpoint) UpdateEndpointContract {
	for _, c := range d.UpdateEndpointContracts {
		if c.Endpoint == e.kind {
			return c
		}
	}
	return invariant.Violated[UpdateEndpointContract]("settingdef: no contract of update endpoint %d", e.kind)
}

// ObservedSettingsAt は、e で reco が観測する設定を、e の宛先の名前で管理の単位に解き、契約の並びで返す。なければ nil を返す。
func (d Definitions) ObservedSettingsAt(e UpdateEndpoint) []ObservedSettingAtEndpoint {
	var settings []ObservedSettingAtEndpoint
	for _, s := range d.ContractOf(e).Observed {
		settings = append(settings, ObservedSettingAtEndpoint{unit: e.unitOf(s.Key), part: s.Part})
	}
	return settings
}

// Accepts は、e が管理の単位 unit を受け付けるか (unit の形を契約が受け付け、unit が e の宛先に属するか) を返す。
func (d Definitions) Accepts(e UpdateEndpoint, unit setting.Unit) bool {
	return slices.Contains(d.ContractOf(e).Accepts, unit.Key()) && e.unitOf(unit.Key()).Same(unit)
}

// CheckSentValues は、更新エンドポイント e への送る値 values が e の契約に合うことを確かめ、合わなければ止まる。
// 承認の前の検査と要求を送る前の検査が同じ判定を使い、一方だけが契約の変更を取りこぼさないよう、判定をここに置く。
// 送る値は一つ以上で、同じ管理の単位を二度持たず、どれも e が受け付け、契約の送る部分の形をとり、要素を送る契約ではちょうど一つで、契約の必須の項目をすべて持つ。
func (d Definitions) CheckSentValues(e UpdateEndpoint, values []SentValue) {
	if len(values) == 0 {
		invariant.Violated[struct{}]("settingdef: no value to send to update endpoint %d", e.kind)
	}
	contract := d.ContractOf(e)
	if contract.Sends != SentWholeValue && len(values) != 1 {
		invariant.Violated[struct{}]("settingdef: %d elements are sent to update endpoint %d instead of one", len(values), e.kind)
	}
	for i, v := range values {
		if slices.ContainsFunc(values[:i], func(other SentValue) bool { return other.unit.Same(v.unit) }) {
			invariant.Violated[struct{}]("settingdef: %s is sent twice to update endpoint %d", v.unit.String(), e.kind)
		}
		d.checkSentValue(e, contract, v)
	}
	for _, key := range contract.Required {
		if required := e.unitOf(key); !slices.ContainsFunc(values, func(v SentValue) bool { return v.unit.Same(required) }) {
			invariant.Violated[struct{}]("settingdef: required %s is not sent to update endpoint %d", required.String(), e.kind)
		}
	}
}

// checkSentValue は、更新エンドポイント e への一つの送る値 v が、e の契約 contract に合うことを確かめ、合わなければ止まる。
// 存在しないことを送るのは削除の更新エンドポイントだけで、削除の更新エンドポイントには存在しないことだけを送る。削除の要求は本文を持たず、ほかの要求は存在しないことを送る形を持たないため。
// 存在しないことはリポジトリリソースそのものの値で、削除の更新エンドポイントが受け付けるのは宛先のリポジトリリソースそのものだけのため、ほかの設定の値には当たらない。
// 方式だけを観測する設定には個別パターンを持たない値を送る。その更新エンドポイントは値のうち方式だけを扱い、個別パターンを黙って落とすため
// (Environments の設計の更新方式)。
func (d Definitions) checkSentValue(e UpdateEndpoint, contract UpdateEndpointContract, v SentValue) {
	if !d.Accepts(e, v.unit) {
		invariant.Violated[struct{}]("settingdef: update endpoint %d does not accept %s", e.kind, v.unit.String())
	}
	if v.isPattern != (contract.Sends != SentWholeValue) {
		invariant.Violated[struct{}]("settingdef: %s to send does not have the part that update endpoint %d accepts", v.unit.String(), e.kind)
	}
	if !v.isPattern && v.value.Equal(setting.Absent()) != contract.Deletes {
		invariant.Violated[struct{}]("settingdef: %s is sent to update endpoint %d with an existence the endpoint does not make", v.unit.String(), e.kind)
	}
	if slices.Contains(contract.Observed, ObservedSetting{Key: v.unit.Key(), Part: ObservedDeploymentBranchPolicyMode}) && len(v.value.DeploymentBranchPolicy().Patterns()) > 0 {
		invariant.Violated[struct{}]("settingdef: %s to send to update endpoint %d has deployment patterns, though the endpoint takes only the mode", v.unit.String(), e.kind)
	}
}

// Unit は、観測する設定の管理の単位を返す。
func (s ObservedSettingAtEndpoint) Unit() setting.Unit {
	return s.unit
}

// Part は、観測する設定の値のうち、観測する部分を返す。
func (s ObservedSettingAtEndpoint) Part() ObservedPart {
	return s.part
}

// wholeValueContract は、リポジトリ設定 keys をこの並びで受け付けて値の全体を観測し、値の全体を送る更新エンドポイント endpoint の契約を返す。
func wholeValueContract(endpoint UpdateEndpointKind, keys ...setting.Key) UpdateEndpointContract {
	observed := make([]ObservedSetting, len(keys))
	for i, key := range keys {
		observed[i] = ObservedSetting{Key: key, Part: ObservedWholeValue}
	}
	return UpdateEndpointContract{Endpoint: endpoint, Accepts: keys, Observed: observed, Sends: SentWholeValue}
}

// resourceContract は、リポジトリリソースそのものの形 key だけを受け付け、値の全体を送る更新エンドポイント endpoint の契約を返す。
// リポジトリリソースそのものは観測する設定に挙げないため、観測する設定を持たない。
func resourceContract(endpoint UpdateEndpointKind, key setting.Key) UpdateEndpointContract {
	return UpdateEndpointContract{Endpoint: endpoint, Accepts: []setting.Key{key}, Sends: SentWholeValue}
}

// resourceDeletionContract は、リポジトリリソースそのものの形 key だけを受け付け、それを削除する更新エンドポイント endpoint の契約を返す。
// 削除の宛先は既存のリポジトリリソースのため、宛先がなければ拒否する。
func resourceDeletionContract(endpoint UpdateEndpointKind, key setting.Key) UpdateEndpointContract {
	c := rejectingMissingDestination(resourceContract(endpoint, key))
	c.Deletes = true
	return c
}

// rejectingMissingDestination は、契約 c を、宛先がなければ拒否する契約にして返す。
func rejectingMissingDestination(c UpdateEndpointContract) UpdateEndpointContract {
	c.RejectsMissingDestination = true
	return c
}
