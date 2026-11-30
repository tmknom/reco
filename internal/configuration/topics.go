package configuration

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// maxTopics は、GitHub が一つのリポジトリに付けられるとする Topics の件数の上限 (YAML 設定仕様の General)。
const maxTopics = 20

// topicsValue は、Topics の名前の一覧を宣言の順のまま返す。
// 空のシーケンスは Topics をすべて外す期待値で、省略 (nil) と区別するため、空でも nil にしない。
func (d document) topicsValue(n *yaml.Node, path string) ([]string, error) {
	items, err := d.sequenceContent(n, path)
	if err != nil {
		return nil, err
	}
	topics := make([]string, 0, len(items))
	seen := make(map[string]int, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		topic, err := d.topicName(item, itemPath)
		if err != nil {
			return nil, err
		}
		if j, ok := seen[topic]; ok {
			return nil, invalid(item, itemPath, "duplicate topic %q; same as %s[%d]", topic, path, j)
		}
		seen[topic] = i
		topics = append(topics, topic)
	}
	if len(topics) > maxTopics {
		return nil, invalid(n, path, "must not have more than %d topics; got %d", maxTopics, len(topics))
	}
	return topics, nil
}

// topicName は、Topics の名前を一つ読む。
// 文字列でないスカラー (引用符のない数値、日付など) は、数字だけの名前を書くつもりだったと読めるため、引用符で囲めば名前の規則に合うときに限り、囲んだ表記を直し方として添える。
// シーケンスとマッピングは Value が空で名前の規則に合わないため、直し方を添えない。
func (d document) topicName(n *yaml.Node, path string) (string, error) {
	if err := d.checkNode(n, path); err != nil {
		return "", err
	}
	if n.Tag != "!!str" {
		if validateTopicName(n.Value) == nil {
			return "", invalid(n, path, "must be a string; got %s; write %q in quotes", n.Value, n.Value)
		}
		return "", invalid(n, path, "must be a string")
	}
	if err := validateTopicName(n.Value); err != nil {
		return "", invalid(n, path, "%v", err)
	}
	return n.Value, nil
}

// validateTopicName は、GitHub が拒否するか小文字にして保存する Topics の名前を拒否する (YAML 設定仕様の General)。
// 大文字を小文字にすれば規則に合う名前には、小文字の綴りを直し方として示す。小文字にするのは ASCII の英字だけで、それ以外の文字は規則の誤りとする。
func validateTopicName(name string) error {
	lower := strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r - 'A' + 'a'
		}
		return r
	}, name)
	if !isTopicName(lower) {
		return fmt.Errorf("must start with a lowercase letter or number, consist only of lowercase letters, numbers, and hyphens, and be 50 characters or less; got %q", name)
	}
	if lower != name {
		return fmt.Errorf("must be lowercase because GitHub saves topics in lowercase; write %q", lower)
	}
	return nil
}

// isTopicName は、name が、小文字の英字か数字で始まり、小文字の英字、数字、ハイフンだけからなる 1 文字以上 50 文字以下の名前かを返す。
func isTopicName(name string) bool {
	if name == "" || len(name) > 50 || name[0] == '-' {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}
