package show

import (
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
)

// unknownValueText は、GitHub が reco の知らない値を返した設定の、値の位置に示す文言。
// 知らない値そのものは、reco の検証していない文字列のため示さない。
const unknownValueText = "unavailable (GitHub returned a value that reco does not know)"

// notReturnedText は、公式の仕様が省略を許す値を GitHub が返さなかった設定の、値の位置に示す文言。
const notReturnedText = "unavailable (GitHub did not return the value)"

// privateRepositoryText と publicRepositoryText は、リポジトリの公開範囲のために観測できない設定の、値の位置に示す文言。
const (
	privateRepositoryText = "unavailable (the repository is private)"
	publicRepositoryText  = "unavailable (the repository is public)"
)

// unknownOrNotReturnedText は、値が知らない値のときと返らなかったときのどちらでも観測不能になる設定 key の、値の位置に示す文言を理由 reason から選ぶ。
// 観測はこの二つの理由だけをこれらの設定の観測不能にするため、ほかの理由をどちらかの文言で黙って示さないよう止まる。
func unknownOrNotReturnedText(key string, reason github.UnavailableReason) string {
	switch reason {
	case github.UnavailableUnknownValue:
		return unknownValueText
	case github.UnavailableNotReturned:
		return notReturnedText
	default:
		return invariant.Violated[string]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
}

// requireUnknownValue は、観測不能の理由が知らない値であることを確かめる。
// 観測は知らない値だけをその設定の観測不能にするため、ほかの理由を知らない値の文言で黙って示さないよう止まる。
func requireUnknownValue(key string, reason github.UnavailableReason) {
	if reason != github.UnavailableUnknownValue {
		invariant.Violated[struct{}]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
}

// requireNotReturned は、観測不能の理由が、省略を許された値が返らなかったことであると確かめる。
// 観測は値の欠落だけをその設定の観測不能にするため、ほかの理由をこの文言で黙って示さないよう止まる。
func requireNotReturned(key string, reason github.UnavailableReason) {
	if reason != github.UnavailableNotReturned {
		invariant.Violated[struct{}]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
}
