package configuration

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// freeFormValue は、値が自由な文字列の設定 (リポジトリの説明と Homepage) の宣言を読み、validate で確かめる。空文字列は値がないこと (未設定) の宣言である。
func (d document) freeFormValue(n *yaml.Node, path string, validate func(string) error) (string, error) {
	text, err := d.quotableStringValue(n, path)
	if errors.Is(err, errNullValue) {
		// 「empty」を空文字列も書けないと読まないよう、未設定の書き方を添える
		return "", fmt.Errorf(`%w; write "" to leave it unset`, err)
	}
	if err != nil {
		return "", err
	}
	if err := validate(text); err != nil {
		return "", invalid(n, path, "%v", err)
	}
	return text, nil
}

// validateDescription は、GitHub がそのまま保存しないリポジトリの説明を拒否する (YAML 設定仕様の General)。
// 制御文字を空白類だけの誤りより先に示すのは、タブや改行を含む空白類だけの値に、空白類の直し方を示さないため。
func validateDescription(text string) error {
	if i := strings.IndexFunc(text, unicode.IsControl); i >= 0 {
		r, _ := utf8.DecodeRuneInString(text[i:])
		return fmt.Errorf("must not contain control characters; found %U", r)
	}
	if text != "" && strings.TrimFunc(text, unicode.IsSpace) == "" {
		return errors.New(`must not consist only of whitespace, which GitHub saves as no description; write "" to leave it unset`)
	}
	return nil
}

// validateHomepage は、GitHub が更新を拒否する Homepage を拒否する (YAML 設定仕様の General)。
func validateHomepage(text string) error {
	for _, r := range text {
		if utf8.RuneLen(r) == 4 {
			return fmt.Errorf("must not contain characters that take 4 bytes in UTF-8, such as emoji; found %U", r)
		}
	}
	return nil
}
