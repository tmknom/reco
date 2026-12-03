package show

import (
	"io"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/jsonoutput"
	"github.com/tmknom/reco/internal/setting"
)

// showResult は、show の機械可読な結果。版と終わり方を埋め込み、同じ階層に並べる。
type showResult struct {
	jsonoutput.ResultHeader
	Repository repositoryObservation `json:"repository"`
}

// repositoryObservation は、状態確認の結果。管理の単位に当たる設定の観測結果と、存在するリポジトリリソースの一覧のまとまりからなる。
type repositoryObservation struct {
	Settings  []settingElement `json:"settings"`
	Resources []resourceGroup  `json:"resources"`
}

// settingElement は、一つの設定の識別と観測結果。
type settingElement struct {
	jsonoutput.Identifier
	jsonoutput.Observation
}

// resourceGroup は、種類と属する先ごとの、存在するリポジトリリソースの一覧か、一覧を確かめられなかった理由のちょうど一方。
// 空の一覧と観測不能を取り違えないよう、existingGroup と unavailableGroup だけで作る。
// まとまりの識別に jsonoutput.Identifier を使わないのは、Environment Variable のまとまりが Variable の名前を持たず、識別として成り立たないため。
type resourceGroup struct {
	Key         string  `json:"key"`
	Environment *string `json:"environment,omitempty"`
	// Items は、一覧を確かめたときに nil でないスライスを持つ。omitzero は nil だけを省き、空のスライスを [] で出す。
	Items             []resourceItem `json:"items,omitzero"`
	UnavailableReason string         `json:"unavailable_reason,omitempty"`
}

// resourceItem は、存在する一つのリポジトリリソース。自分の名前だけを持ち、値を持つ種類なら値の観測結果も持つ。
type resourceItem struct {
	Environment *string `json:"environment,omitempty"`
	Variable    *string `json:"variable,omitempty"`
	Ruleset     *string `json:"ruleset,omitempty"`
	jsonoutput.ItemObservation
}

// writeJSON は、観測結果 observed を、JSON 表示仕様の show の結果として w に書く。
func writeJSON(w io.Writer, observed github.ObservationResult) error {
	return jsonoutput.Write(w, showResult{
		ResultHeader: jsonoutput.NewResultHeader(jsonoutput.StatusSucceeded),
		Repository:   observationJSON(observed),
	})
}

// observationJSON は、すべての設定の領域を読み取った観測の結果 observed を、状態確認の結果の JSON の形にする。
// 設定は管理の単位の一覧から導くため、設定を足しても組み立ては変わらない。
func observationJSON(observed github.ObservationResult) repositoryObservation {
	var result repositoryObservation
	for _, area := range setting.Areas() {
		for _, key := range setting.RepositorySettingUnits() {
			if key.Area() == area {
				unit := setting.Unit{Key: key}
				result.Settings = append(result.Settings, settingElement{jsonoutput.IdentifierOf(unit), jsonoutput.ObservationOf(key, observed.Setting(unit))})
			}
		}
		switch area {
		case setting.AreaGeneral, setting.AreaActionsPermissions, setting.AreaWorkflowPermissions, setting.AreaActionsAccess, setting.AreaForkPullRequestApproval,
			setting.AreaPrivateForkPullRequestWorkflows, setting.AreaRetention, setting.AreaOIDCSubject, setting.AreaDependabot, setting.AreaSecretScanning,
			setting.AreaPrivateVulnerabilityReporting, setting.AreaCodeScanningDefaultSetup:
			// リポジトリ設定だけの領域で、管理の単位の一覧から足し終えている
		case setting.AreaRepositoryVariables:
			result.Resources = append(result.Resources, existingGroup(setting.RepositoryVariable, nil, variableItems(observed.RepositoryVariables.Existing)))
		case setting.AreaEnvironments:
			for _, environment := range observed.Environments.Existing {
				result.Settings = append(result.Settings, environmentSettings(environment)...)
			}
			result.Resources = append(result.Resources, existingGroup(setting.EnvironmentResource, nil, environmentItems(observed.Environments.Existing)))
		case setting.AreaEnvironmentVariables:
			for _, environment := range observed.Environments.Existing {
				result.Resources = append(result.Resources, existingGroup(setting.EnvironmentVariable, &environment.Name, variableItems(environment.Variables.Existing)))
			}
		case setting.AreaRulesets:
			result.Resources = append(result.Resources, rulesetGroup(*observed.Rulesets))
		}
	}
	return result
}

// environmentSettings は、Environment の中の設定を、管理の単位の並びで、GitHub が返した綴りの名前とともに返す。
func environmentSettings(environment github.Environment) []settingElement {
	var elements []settingElement
	for _, s := range environment.Settings() {
		identifier := jsonoutput.IdentifierWithNames(s.Key, jsonoutput.ResourceNames{Environment: environment.Name})
		elements = append(elements, settingElement{identifier, jsonoutput.ObservationOf(s.Key, s.Observation)})
	}
	return elements
}

// rulesetGroup は、Ruleset の一覧のまとまりを返す。一覧を確かめられなければ、空の一覧ではなく理由を持つ。
func rulesetGroup(rulesets github.Rulesets) resourceGroup {
	existing, ok := rulesets.Existing.Value()
	if !ok {
		return unavailableGroup(setting.RulesetResource, rulesets.Existing.UnavailableReason())
	}
	items := make([]resourceItem, 0, len(existing))
	for _, ruleset := range existing {
		items = append(items, resourceItem{Ruleset: &ruleset.Name, ItemObservation: jsonoutput.RulesetItemObservation(ruleset)})
	}
	return existingGroup(setting.RulesetResource, nil, items)
}

// existingGroup は、確かめた一覧 items のまとまりを返す。environment は、Environment に属する種類のときだけ持つ。
func existingGroup(key setting.Key, environment *string, items []resourceItem) resourceGroup {
	return resourceGroup{Key: string(key), Environment: environment, Items: items}
}

// unavailableGroup は、理由 reason で一覧を確かめられなかったまとまりを返す。
func unavailableGroup(key setting.Key, reason github.UnavailableReason) resourceGroup {
	return resourceGroup{Key: string(key), UnavailableReason: jsonoutput.UnavailableReason(reason)}
}

// variableItems は、存在する Variable を GitHub が返した順で要素にする。一つもなければ空の一覧を返す。
func variableItems(variables []github.Variable) []resourceItem {
	items := make([]resourceItem, 0, len(variables))
	for _, variable := range variables {
		items = append(items, resourceItem{Variable: &variable.Name, ItemObservation: jsonoutput.VariableItemObservation(variable)})
	}
	return items
}

// environmentItems は、存在する Environment を GitHub が返した順で要素にする。Environment は値を持たないため、名前だけを持つ。
func environmentItems(environments []github.Environment) []resourceItem {
	items := make([]resourceItem, 0, len(environments))
	for _, environment := range environments {
		items = append(items, resourceItem{Environment: &environment.Name})
	}
	return items
}
