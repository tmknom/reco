package setting

// MergeMessage は、マージメッセージである。タイトルと本文の組を一つの値として持つ。
// squash merge と merge commit で取り得る値が違うため、タイトルと本文の型を型引数で受ける。
type MergeMessage[T, M ~string] struct {
	Title   T
	Message M
}

// SquashMergeCommitDefault は、squash merge のマージメッセージである。
type SquashMergeCommitDefault = MergeMessage[SquashMergeCommitTitle, SquashMergeCommitMessage]

// MergeCommitDefault は、merge commit のマージメッセージである。
type MergeCommitDefault = MergeMessage[MergeCommitTitle, MergeCommitMessage]

// SquashMergeCommitTitle は、squash merge のマージメッセージのタイトルが取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type SquashMergeCommitTitle string

// SquashMergeCommitMessage は、squash merge のマージメッセージの本文が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type SquashMergeCommitMessage string

// MergeCommitTitle は、merge commit のマージメッセージのタイトルが取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type MergeCommitTitle string

// MergeCommitMessage は、merge commit のマージメッセージの本文が取り得る値。値は GitHub REST API の文字列で、表示にもそのまま使う。
type MergeCommitMessage string

const (
	SquashMergeCommitTitlePRTitle         SquashMergeCommitTitle = "PR_TITLE"
	SquashMergeCommitTitleCommitOrPRTitle SquashMergeCommitTitle = "COMMIT_OR_PR_TITLE"
)

const (
	SquashMergeCommitMessagePRBody         SquashMergeCommitMessage = "PR_BODY"
	SquashMergeCommitMessageCommitMessages SquashMergeCommitMessage = "COMMIT_MESSAGES"
	SquashMergeCommitMessageBlank          SquashMergeCommitMessage = "BLANK"
)

const (
	MergeCommitTitlePRTitle      MergeCommitTitle = "PR_TITLE"
	MergeCommitTitleMergeMessage MergeCommitTitle = "MERGE_MESSAGE"
)

const (
	MergeCommitMessagePRBody  MergeCommitMessage = "PR_BODY"
	MergeCommitMessagePRTitle MergeCommitMessage = "PR_TITLE"
	MergeCommitMessageBlank   MergeCommitMessage = "BLANK"
)

// AcceptedSquashMergeCommitDefaults は、GitHub が更新で受け付ける squash merge のタイトルと本文の組を、YAML 設定仕様の表の並びで返す。
// 観測値は受け付けない組にもなるため、組の型やコンストラクタはこの制約を確かめない。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func AcceptedSquashMergeCommitDefaults() []SquashMergeCommitDefault {
	return []SquashMergeCommitDefault{
		{Title: SquashMergeCommitTitlePRTitle, Message: SquashMergeCommitMessagePRBody},
		{Title: SquashMergeCommitTitlePRTitle, Message: SquashMergeCommitMessageBlank},
		{Title: SquashMergeCommitTitlePRTitle, Message: SquashMergeCommitMessageCommitMessages},
		{Title: SquashMergeCommitTitleCommitOrPRTitle, Message: SquashMergeCommitMessageCommitMessages},
	}
}

// AcceptedMergeCommitDefaults は、GitHub が更新で受け付ける merge commit のタイトルと本文の組を、YAML 設定仕様の表の並びで返す。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func AcceptedMergeCommitDefaults() []MergeCommitDefault {
	return []MergeCommitDefault{
		{Title: MergeCommitTitlePRTitle, Message: MergeCommitMessagePRBody},
		{Title: MergeCommitTitlePRTitle, Message: MergeCommitMessageBlank},
		{Title: MergeCommitTitleMergeMessage, Message: MergeCommitMessagePRTitle},
	}
}

// SquashMergeCommitTitles は、squash merge のマージメッセージのタイトルが取り得る値のすべてを、定数の宣言の並びで返す。
func SquashMergeCommitTitles() []SquashMergeCommitTitle {
	return []SquashMergeCommitTitle{SquashMergeCommitTitlePRTitle, SquashMergeCommitTitleCommitOrPRTitle}
}

// ParseSquashMergeCommitTitle は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseSquashMergeCommitTitle(s string) (SquashMergeCommitTitle, bool) {
	return parseEnumeration(s, SquashMergeCommitTitles())
}

// SquashMergeCommitMessages は、squash merge のマージメッセージの本文が取り得る値のすべてを、定数の宣言の並びで返す。
func SquashMergeCommitMessages() []SquashMergeCommitMessage {
	return []SquashMergeCommitMessage{SquashMergeCommitMessagePRBody, SquashMergeCommitMessageCommitMessages, SquashMergeCommitMessageBlank}
}

// ParseSquashMergeCommitMessage は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseSquashMergeCommitMessage(s string) (SquashMergeCommitMessage, bool) {
	return parseEnumeration(s, SquashMergeCommitMessages())
}

// MergeCommitTitles は、merge commit のマージメッセージのタイトルが取り得る値のすべてを、定数の宣言の並びで返す。
func MergeCommitTitles() []MergeCommitTitle {
	return []MergeCommitTitle{MergeCommitTitlePRTitle, MergeCommitTitleMergeMessage}
}

// ParseMergeCommitTitle は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseMergeCommitTitle(s string) (MergeCommitTitle, bool) {
	return parseEnumeration(s, MergeCommitTitles())
}

// MergeCommitMessages は、merge commit のマージメッセージの本文が取り得る値のすべてを、定数の宣言の並びで返す。
func MergeCommitMessages() []MergeCommitMessage {
	return []MergeCommitMessage{MergeCommitMessagePRBody, MergeCommitMessagePRTitle, MergeCommitMessageBlank}
}

// ParseMergeCommitMessage は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseMergeCommitMessage(s string) (MergeCommitMessage, bool) {
	return parseEnumeration(s, MergeCommitMessages())
}
