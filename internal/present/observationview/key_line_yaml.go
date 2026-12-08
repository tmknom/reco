package observationview

import (
	"strconv"

	"github.com/tmknom/reco/internal/setting"
)

// keyLine は、設定 key の値の行を、先頭に indent を付けて返す。value は呼び出し側が表記にした文字列で、行末のコメントを含めてよい。
// コメントにしたマッピングの中の行は、indent に # を含めて渡す (例: "      #   ")。commentedKeyLine は # をキーの直前に置くため、
// # の後ろにマッピングの中の字下げを作れない。
func keyLine(indent string, key setting.Key, value string) string {
	return indent + key.DeclaredKeyName() + ": " + value + "\n"
}

// boolKeyLine は、真偽値の設定 key の値 value の行を、先頭に indent を付けて返す。
func boolKeyLine(indent string, key setting.Key, value bool) string {
	return keyLine(indent, key, strconv.FormatBool(value))
}

// commentedKeyLine は、観測不能などで値を示さない設定 key の行を、YAML のコメントにして返す。text は値の位置に示す文言。
func commentedKeyLine(indent string, key setting.Key, text string) string {
	return indent + "# " + key.DeclaredKeyName() + ": " + text + "\n"
}

// mappingLine は、キーの名前 name の下にマッピングか配列が続く行を、先頭に indent を付けて返す。
// name は、まとまりのキーか、Key.DeclaredKeyName が返す、設定グループやリソースを並べるキー。
func mappingLine(indent, name string) string {
	return indent + name + ":\n"
}
