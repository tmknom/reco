package configuration

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/setting"
)

// variables は、変数の宣言の並びを宣言の順のまま読む。
// 宣言の名前は英小文字を含まないため、同じ変数を指す二つの名前は綴りも同じになり、重複は == で判定できる。
func (d document) variables(n *yaml.Node, path string) ([]VariableDeclaration, error) {
	items, err := d.sequenceItems(n, path)
	if err != nil {
		return nil, err
	}
	declarations := make([]VariableDeclaration, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		declaration, err := d.variable(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j := slices.IndexFunc(declarations, func(seen VariableDeclaration) bool { return seen.Name == declaration.Name }); j >= 0 {
			return nil, invalid(item, itemPath, "duplicate name %q; same as %s[%d]", declaration.Name.String(), path, j)
		}
		declarations = append(declarations, declaration)
	}
	return declarations, nil
}

// variable は、存在し値を伴うこと (value) か、存在しないこと (state: absent) を宣言する一つの変数を読む。
// 判定は、キーの集合、name、state、組み合わせ、value の順に行い、削除は state: absent だけが表す。
// value の書き忘れや null、空文字列は削除にならず、value の誤りとして拒否する。
func (d document) variable(n *yaml.Node, path string) (VariableDeclaration, error) {
	entries, err := d.mappingEntries(n, path, []string{"name"}, []string{"value", "state"})
	if err != nil {
		return VariableDeclaration{}, err
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return VariableDeclaration{}, err
	}
	variableName, err := setting.ParseVariableName(name)
	if err != nil {
		return VariableDeclaration{}, invalid(entries["name"], namePath, "%v; got %q", err, name)
	}
	stateNode, hasState := entries["state"]
	valueNode, hasValue := entries["value"]
	if hasState {
		if err := d.declaredAbsence(stateNode, path+".state"); err != nil {
			return VariableDeclaration{}, err
		}
		if hasValue {
			return VariableDeclaration{}, invalid(valueNode, path+".value", `value is not allowed when state is "absent"`)
		}
		return VariableDeclaration{Name: variableName, Desired: setting.Absent()}, nil
	}
	if err := d.requireKeys(n, path, entries, []string{"value"}); err != nil {
		return VariableDeclaration{}, err
	}
	valuePath := path + ".value"
	value, err := d.quotableStringValue(valueNode, valuePath)
	if err != nil {
		return VariableDeclaration{}, err
	}
	// GitHub は空文字列の値の作成も更新も拒否する (YAML 設定仕様の変数の値)
	if value == "" {
		return VariableDeclaration{}, invalid(valueNode, valuePath, "must not be an empty string")
	}
	return VariableDeclaration{Name: variableName, Desired: setting.VariableValue(value)}, nil
}
