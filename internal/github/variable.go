package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

const (
	// variablesPerPage は変数の一覧の1ページで求める件数。GitHub が受け付ける上限で、maxVariablesPageBytes の導出の前提である。
	variablesPerPage = 30
	// maxVariablesPageBytes は変数の一覧の1ページの応答本文を読む上限。導出は Actions の設計の「観測」にある。
	maxVariablesPageBytes = 9 << 20
	// maxRepositoryVariablesPages は Repository Variables の一覧で読むページ数の上限。導出は Actions の設計の「観測」にある。
	maxRepositoryVariablesPages = 17
	// maxEnvironmentVariablesPages は一つの Environment の Environment Variables の一覧で読むページ数の上限。導出は Environments の設計の「観測」にある。
	maxEnvironmentVariablesPages = 4
)

// observeRepositoryVariables は Repository Variables の一覧の全ページを読む。
func (c *Client) observeRepositoryVariables(ctx context.Context, reference repository.Reference) (observation.Variables, error) {
	return c.observeVariables(ctx, c.repositoryVariablesURL(reference), maxRepositoryVariablesPages)
}

// observeEnvironmentVariables は、environments の並びで、scope にあるどの Environment にも Environment Variables の一覧の全ページを読み、その Environment の Variables に入れる。
// environments は同じ観測で一覧から読んだ Environment に限る。一覧にあった Environment の 404 は、二つの要求のあいだになくなった可能性があるため、観測不能にせず error として返す。
// パスに組み込めない名前の Environment は、要求を送らずに失敗する。
// 失敗の文言に Environment の名前を入れるのは、どの Environment で失敗したかを示す対象の識別子で、秘密情報ではないため。%q で制御文字をエスケープする。
func (c *Client) observeEnvironmentVariables(ctx context.Context, reference repository.Reference, environments []observation.Environment, scope observation.Scope) error {
	for i := range environments {
		e := &environments[i]
		if !readsEnvironmentVariables(scope, e.Name) {
			continue
		}
		variables, err := c.observeVariablesOfEnvironment(ctx, reference, e.Name)
		if err != nil {
			return err
		}
		*e = e.WithVariables(variables)
	}
	return nil
}

// readsEnvironmentVariables は、範囲 scope の観測が、name の Environment の Environment Variables を Environment Variables の領域として読むかを返す。
func readsEnvironmentVariables(scope observation.Scope, name string) bool {
	return scope.IncludesArea(setting.AreaEnvironmentVariables) && scope.IncludesEnvironment(name)
}

// observeVariablesOfEnvironment は、name の Environment の Environment Variables の一覧の全ページを読む。
// パスに組み込めない名前の Environment は、要求を送らずに失敗する。失敗の文言は、どの Environment の変数かを示す。
func (c *Client) observeVariablesOfEnvironment(ctx context.Context, reference repository.Reference, name string) (observation.Variables, error) {
	environment, ok := c.environmentURL(reference, name)
	if !ok {
		return observation.Variables{}, fmt.Errorf("variables of environment %q: %w: the name cannot be sent as a path element", name, observation.ErrUnexpectedResponse)
	}
	variables, err := c.observeVariables(ctx, environmentVariablesURL(environment), maxEnvironmentVariablesPages)
	if err != nil {
		return observation.Variables{}, fmt.Errorf("variables of environment %q: %w", name, err)
	}
	return variables, nil
}

// observeVariables は、u の変数の一覧の全ページを読む。一覧ごとに違うのはページ数の上限だけで、1ページの件数と本文の上限は導出の前提として対で固定する。
func (c *Client) observeVariables(ctx context.Context, u *url.URL, maxPages int) (observation.Variables, error) {
	items, err := c.listAll(ctx, u, listPaging{itemsField: "variables", perPage: variablesPerPage, maxPageBytes: maxVariablesPageBytes, maxPages: maxPages})
	if err != nil {
		return observation.Variables{}, err
	}
	existing := make([]observation.Variable, len(items))
	seen := make(map[string]struct{}, len(items))
	for i, item := range items {
		existing[i], err = decodeVariable(item)
		if err != nil {
			return observation.Variables{}, err
		}
		// GitHub は変数の名前を大文字小文字を区別せずに比べるため、二つ並ぶとどちらの値を観測値とするかが決まらない。
		key := setting.FoldVariableName(existing[i].Name)
		if _, duplicate := seen[key]; duplicate {
			return observation.Variables{}, fmt.Errorf("%w: duplicate variable name %q", observation.ErrUnexpectedResponse, existing[i].Name)
		}
		seen[key] = struct{}{}
	}
	return observation.Variables{Existing: existing}, nil
}

// variablePayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type variablePayload struct {
	Name  *string `json:"name"`
	Value *string `json:"value"`
}

// decodeVariable は変数の一覧の要素を観測値に変換する。
// 値の欠落を空文字列で補わない。空文字列の値と、値が読めないことを取り違えないため。応答の値は文言に入れない。
func decodeVariable(data json.RawMessage) (observation.Variable, error) {
	p, fields, err := decodePayload[variablePayload](data)
	if err != nil {
		return observation.Variable{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("name", p.Name), required("value", p.Value)); err != nil {
		return observation.Variable{}, err
	}
	if *p.Name == "" {
		return observation.Variable{}, fmt.Errorf("%w: unsupported value: name", observation.ErrUnexpectedResponse)
	}
	return observation.Variable{Name: *p.Name, Value: *p.Value}, nil
}
