package setting

// AccessLevel は、リポジトリ外のワークフローからのアクセスの範囲が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
// GitHub が返す値をすべて持つ。
type AccessLevel string

const (
	AccessNone         AccessLevel = "none"
	AccessUser         AccessLevel = "user"
	AccessOrganization AccessLevel = "organization"
)

// AccessLevels は、リポジトリ外のワークフローからのアクセスの範囲が取り得る値のすべてを、定数の宣言の並びで返す。
func AccessLevels() []AccessLevel {
	return []AccessLevel{AccessNone, AccessUser, AccessOrganization}
}

// ParseAccessLevel は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseAccessLevel(s string) (AccessLevel, bool) {
	return parseEnumeration(s, AccessLevels())
}
