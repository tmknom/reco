package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// environmentUpdate は、宛先 d の Environment への PUT の要求を返す。本文は送る値にある設定のフィールドだけを持ち、GitHub は本文にない設定を保つ。
// 送る値が Environment の存在だけなら本文を送らない。d の Environment が存在すれば、この要求は何も変えずに成功を応答する。
// 自己承認の禁止、待機時間、管理者による迂回だけの PUT が、ほかの保護設定、方式、個別パターンを保つことを実際の動作で確かめている。
// false と 0 も省略せずに送る。省略すると本文が空になり、禁止を解く要求にならないため。待機時間の 0 は、GitHub が保存せず保護ルールをなくす。
// 成功応答の本文は、Environment の取得の契約に適合するかを確かめるためだけに解釈する。
func (c *Client) environmentUpdate(reference repository.Reference, d environmentDestination, values []settingdef.SentValue) updateRequest {
	fields := make([]environmentField, len(values))
	body := map[string]any{}
	for i, sent := range values {
		fields[i] = environmentFieldOf(d, sent)
		if fields[i].name != "" {
			body[fields[i].name] = fields[i].value
		}
	}
	var encoded []byte
	if len(body) > 0 {
		encoded = mustMarshalJSON(body)
	}
	return updateRequest{
		description: fmt.Sprintf("%s %q", environmentOperation(fields), d.name), method: http.MethodPut, url: c.destinationURL(reference, d), body: encoded,
		normalStatuses: []int{http.StatusOK}, decode: decodeEnvironmentUpdateResponse,
	}
}

// environmentField は、Environment の PUT が送る一つの値の写し方。本文のフィールドの名前と値と、その設定の変更として失敗に示す操作の文言を持つ。
// 存在することは PUT そのものが表すため、本文のフィールドを持たず name が空になる。
type environmentField struct {
	key       setting.Key
	name      string
	value     any
	operation string
}

// environmentFieldOf は、宛先 d の Environment の PUT が送る値 sent の写し方を返す。
// 写し方を持たない設定は、契約との照合 (settingdef.Definitions.CheckSentValues) を通らないため届かず、届けば黙って落とさずに止まる。
func environmentFieldOf(d environmentDestination, sent settingdef.SentValue) environmentField {
	value, _ := sent.Value()
	switch key := sent.Unit().Key(); key {
	case setting.EnvironmentResource:
		return environmentField{key: key, operation: "create environment"}
	case setting.EnvironmentDeploymentBranchPolicy:
		return environmentField{key: key, name: "deployment_branch_policy", value: json.RawMessage(encodeDeploymentBranchPolicy(value.DeploymentBranchPolicy())), operation: "set deployment branch policy of environment"}
	case setting.EnvironmentReviewerSet:
		return environmentField{key: key, name: "reviewers", value: reviewerElements(d, value.ReviewerSet()), operation: "set required reviewers of environment"}
	case setting.EnvironmentPreventSelfReview:
		return environmentField{key: key, name: "prevent_self_review", value: value.Bool(), operation: "set prevent_self_review of environment"}
	case setting.EnvironmentWaitTimer:
		return environmentField{key: key, name: "wait_timer", value: value.WaitTimer(), operation: "set wait_timer of environment"}
	case setting.EnvironmentAdminBypass:
		return environmentField{key: key, name: "can_admins_bypass", value: value.Bool(), operation: "set can_admins_bypass of environment"}
	default:
		return invariant.Violated[environmentField]("github: %s is not sent in the update request of environment %q", key, d.name)
	}
}

// environmentDeletion は、宛先 d の Environment を削除する、本文のない DELETE の要求を返す。送る値は存在しないことで、本文に写すものはない。
// 削除は Environment の変数と Secret も消すため、呼び出し元は承認の前に示した Environment にだけ送る。
// 404 はすでにないことの確認として成功にせず、ほかの更新要求と同じく拒否にする。存在しないことは更新後の観測で確かめる。
func (c *Client) environmentDeletion(reference repository.Reference, d environmentDestination) updateRequest {
	return updateRequest{
		description: fmt.Sprintf("delete environment %q", d.name), method: http.MethodDelete, url: c.destinationURL(reference, d),
		normalStatuses: []int{http.StatusNoContent},
	}
}

// deploymentPatternAddition は、宛先 d の Environment に、送る値 sent の個別パターンを加える POST の要求を返す。
// 応答の扱いはアーキテクチャ設計の HTTP 通信とリダイレクトの信頼境界と、Environments の設計の更新方式に従う。
func (c *Client) deploymentPatternAddition(reference repository.Reference, d environmentDestination, sent settingdef.SentValue) updateRequest {
	pattern, _ := sent.DeploymentPattern()
	return updateRequest{
		description: fmt.Sprintf("add deployment pattern %s %q to environment %q", pattern.Type, pattern.Name, d.name),
		method:      http.MethodPost, url: deploymentBranchPoliciesURL(c.destinationURL(reference, d)), body: encodeDeploymentPattern(pattern),
		normalStatuses: []int{http.StatusOK}, decode: decodeDeploymentPatternAdditionResponse,
		seeOther: "GitHub returns this when the pattern already exists",
	}
}

// deploymentPatternRemoval は、名前 name の Environment から、送る値 sent の個別パターンを取り除く、本文のない DELETE の要求を返す。
// 宛先の綴りと個別パターンの ID は、宛先の材料 destination の更新直前の観測から引く。
// 個別パターンは error で取り除く要素を示すためにも使う。ID だけでは、どの種類と名前の要素かが分からないため。
func (c *Client) deploymentPatternRemoval(reference repository.Reference, name setting.EnvironmentName, destination UpdateDestination, sent settingdef.SentValue) updateRequest {
	pattern, _ := sent.DeploymentPattern()
	d := destination.environment(name)
	id := destination.deploymentPatternID(name, pattern)
	return updateRequest{
		description: fmt.Sprintf("remove deployment pattern %s %q (id %d) from environment %q", pattern.Type, pattern.Name, id, d.name),
		method:      http.MethodDelete, url: deploymentBranchPolicyURL(c.destinationURL(reference, d), id),
		normalStatuses: []int{http.StatusNoContent},
	}
}

// environmentOperation は、Environment の PUT の写し方 fields から、失敗に示す操作の文言を返す。
// 存在を送る要求は、方式を伴っても作成として示す。利用者が承認したのは作成で、方式の変更ではないため。
// ほかの要求は、送る値の先頭の設定 (更新操作を示す管理の単位) の変更として示す。送る値の組は reco の判断で決まり、GitHub の事実ではないため、組で止まらない。
func environmentOperation(fields []environmentField) string {
	if sendsKey(fields, setting.EnvironmentResource) {
		if sendsKey(fields, setting.EnvironmentDeploymentBranchPolicy) {
			return "create environment with deployment branch policy"
		}
		return "create environment"
	}
	return fields[0].operation
}

// sendsKey は、写し方 fields が形 key の設定の値を含むかを返す。
func sendsKey(fields []environmentField, key setting.Key) bool {
	return slices.ContainsFunc(fields, func(f environmentField) bool { return f.key == key })
}

// encodeDeploymentBranchPolicy は、Environment のデプロイ元制限 policy を、Environment の PUT の本文の deployment_branch_policy の値にする。
// 方式だけを送り、個別パターンは登録しない。個別パターンは一つずつ加えるため、個別パターンを持つデプロイ元制限は契約との照合 (settingdef.Definitions.CheckSentValues) が送る前に止める。
func encodeDeploymentBranchPolicy(policy setting.DeploymentBranchPolicy) []byte {
	switch policy.Mode() {
	case setting.DeploymentBranchPolicyAll:
		return []byte(`null`)
	case setting.DeploymentBranchPolicyProtectedBranches:
		return []byte(`{"protected_branches":true,"custom_branch_policies":false}`)
	case setting.DeploymentBranchPolicySelected:
		return []byte(`{"protected_branches":false,"custom_branch_policies":true}`)
	}
	return invariant.UnhandledCase[[]byte](policy.Mode())
}

// reviewerElement は、Environment の PUT の本文の reviewers の要素。
type reviewerElement struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

// reviewerElements は、宛先 d の Environment の担当者 reviewers を、Environment の PUT の本文の reviewers の値にする。担当者は宣言の順のまま、種類と ID だけを送る。
// 空の集合は、担当者をすべて外す。担当者のいない保護ルールは宣言できない値で、空の集合として送ると保護ルールを外す要求になるため止まる。
func reviewerElements(d environmentDestination, reviewers setting.ReviewerSet) []reviewerElement {
	if reviewers.IsRuleWithoutReviewers() {
		return invariant.Violated[[]reviewerElement]("github: cannot send a rule without reviewers as the reviewers of environment %q", d.name)
	}
	// encoding/json は nil のスライスを null にするため、空の集合を [] として送るよう長さ 0 のスライスにする
	declared := reviewers.Reviewers()
	elements := make([]reviewerElement, 0, len(declared))
	for _, r := range declared {
		elements = append(elements, reviewerElement{string(r.Type), r.ID})
	}
	return elements
}

// decodeEnvironmentUpdateResponse は、Environment の PUT の 200 の本文が、Environment の取得の契約に適合するかを確かめる。
func decodeEnvironmentUpdateResponse(data []byte) error {
	_, err := decodeEnvironment(data)
	return err
}

// decodeDeploymentPatternAdditionResponse は、個別パターンを加える POST の 200 の本文が、個別パターンの取得の契約に適合するかを確かめる。
// 応答の type が知らない値でも取得契約に適合し、更新は成功とする。加えた値は更新後の観測で確かめる。
func decodeDeploymentPatternAdditionResponse(data []byte) error {
	_, err := decodeDeploymentPattern(data)
	return err
}

// encodeDeploymentPattern は pattern を個別パターンを加える POST の本文にする。
// type は省略すると GitHub が branch として作るため、種類によらず必ず送る。名前は任意の文字列のため、JSON の規則でエスケープする。
func encodeDeploymentPattern(pattern setting.DeploymentPattern) []byte {
	return mustMarshalJSON(struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}{pattern.Name, string(pattern.Type)})
}
