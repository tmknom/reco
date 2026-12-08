package github

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// repositoryVariableCreation は、reference のリポジトリに Repository Variable variable を、送る値 sent の値で作る POST の要求を返す。値は error に含めない。
func (c *Client) repositoryVariableCreation(reference repository.Reference, variable setting.Unit, sent settingdef.SentValue) updateRequest {
	name := variable.Variable()
	return variableCreation(fmt.Sprintf("create repository variable %q", name.String()), c.repositoryVariablesURL(reference), name, sent)
}

// repositoryVariableValueUpdate は、reference のリポジトリの Repository Variable variable の値を、送る値 sent の値にする PATCH の要求を返す。値は error に含めない。
func (c *Client) repositoryVariableValueUpdate(reference repository.Reference, variable setting.Unit, sent settingdef.SentValue) updateRequest {
	name := variable.Variable()
	return variableValueUpdate(fmt.Sprintf("update repository variable %q", name.String()), c.repositoryVariableURL(reference, name.String()), sent)
}

// repositoryVariableDeletion は、reference のリポジトリの Repository Variable variable を削除する DELETE の要求を返す。
// 存在しない名前への 404 は、存在しないことの確認にせず、更新操作の失敗として扱う。
func (c *Client) repositoryVariableDeletion(reference repository.Reference, variable setting.Unit) updateRequest {
	name := variable.Variable()
	return variableDeletion(fmt.Sprintf("delete repository variable %q", name.String()), c.repositoryVariableURL(reference, name.String()))
}

// environmentVariableCreation は、宛先 d の Environment に Environment Variable variable を、送る値 sent の値で作る POST の要求を返す。
func (c *Client) environmentVariableCreation(reference repository.Reference, d environmentDestination, variable setting.Unit, sent settingdef.SentValue) updateRequest {
	name := variable.Variable()
	u := environmentVariablesURL(c.destinationURL(reference, d))
	return variableCreation(fmt.Sprintf("create environment variable %q in environment %q", name.String(), d.name), u, name, sent)
}

// environmentVariableValueUpdate は、宛先 d の Environment の Environment Variable variable の値を、送る値 sent の値にする PATCH の要求を返す。
func (c *Client) environmentVariableValueUpdate(reference repository.Reference, d environmentDestination, variable setting.Unit, sent settingdef.SentValue) updateRequest {
	name := variable.Variable()
	u := environmentVariableURL(c.destinationURL(reference, d), name.String())
	return variableValueUpdate(fmt.Sprintf("update environment variable %q in environment %q", name.String(), d.name), u, sent)
}

// environmentVariableDeletion は、宛先 d の Environment の Environment Variable variable を削除する DELETE の要求を返す。
func (c *Client) environmentVariableDeletion(reference repository.Reference, d environmentDestination, variable setting.Unit) updateRequest {
	name := variable.Variable()
	u := environmentVariableURL(c.destinationURL(reference, d), name.String())
	return variableDeletion(fmt.Sprintf("delete environment variable %q in environment %q", name.String(), d.name), u)
}

// variableCreation は、変数の一覧の u へ、名前が name で値が送る値 sent の値の変数を作る POST の要求を返す。Repository Variable と Environment Variable で、本文と応答の扱いは同じ。
// 正常応答の 201 の本文は変数を含まないため、解釈しない。
func variableCreation(description string, u *url.URL, name setting.VariableName, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: description, method: http.MethodPost, url: u, body: encodeVariableCreation(name, value.VariableValue()),
		normalStatuses: []int{http.StatusCreated},
	}
}

// variableValueUpdate は、変数の u へ、値を送る値 sent の値にする PATCH の要求を返す。Repository Variable と Environment Variable で、本文と応答の扱いは同じ。
// 本文は value だけで、name を送らない。reco は変数の名前を変えないため。
func variableValueUpdate(description string, u *url.URL, sent settingdef.SentValue) updateRequest {
	value, _ := sent.Value()
	return updateRequest{
		description: description, method: http.MethodPatch, url: u, body: encodeVariableValue(value.VariableValue()),
		normalStatuses: []int{http.StatusNoContent},
	}
}

// variableDeletion は、変数の u へ、変数を削除する DELETE の要求を本文なしで返す。Repository Variable と Environment Variable で、応答の扱いは同じ。
// 本文と Content-Type を送らず、正常応答は本文のない 204 である。送る値は存在しないことで、本文に写すものはない。
func variableDeletion(description string, u *url.URL) updateRequest {
	return updateRequest{description: description, method: http.MethodDelete, url: u, normalStatuses: []int{http.StatusNoContent}}
}

// encodeVariableCreation は、変数を作る POST の本文にする。値は任意の文字列のため、JSON の規則でエスケープする。
func encodeVariableCreation(name setting.VariableName, value string) []byte {
	return mustMarshalJSON(struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}{name.String(), value})
}

// encodeVariableValue は、変数の値だけを送る PATCH の本文にする。
func encodeVariableValue(value string) []byte {
	return mustMarshalJSON(struct {
		Value string `json:"value"`
	}{value})
}
