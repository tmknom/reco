package show

import (
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
)

// unknownValueText は、GitHub が reco の知らない値を返した設定の、値の位置に示す文言。
// 知らない値そのものは、reco の検証していない文字列のため示さない。
const unknownValueText = "unavailable (GitHub returned a value that reco does not know)"

// privateRepositoryText と publicRepositoryText は、リポジトリの公開範囲のために観測できない設定の、値の位置に示す文言。
const (
	privateRepositoryText = "unavailable (the repository is private)"
	publicRepositoryText  = "unavailable (the repository is public)"
)

// archivedRepositoryText は、リポジトリがアーカイブ済みのために観測できない設定の、値の位置に示す文言。
const archivedRepositoryText = "unavailable (the repository is archived)"

// visibilityOrArchiveText は、非公開かアーカイブ済みのリポジトリのために観測できない設定 key の、値の位置に示す文言を返す。
// 観測はこれらの設定をほかの理由で観測不能にしないため、ほかの理由をこれらの文言で黙って示さないよう止まる。
func visibilityOrArchiveText(key string, reason github.UnavailableReason) string {
	if reason == github.UnavailablePrivateRepository {
		return privateRepositoryText
	}
	if reason == github.UnavailableArchivedRepository {
		return archivedRepositoryText
	}
	return invariant.Violated[string]("show: undefined unavailable reason %d for %s", int(reason), key)
}

// requireUnknownValue は、観測不能の理由が知らない値であることを確かめる。
// 観測は知らない値だけをその設定の観測不能にするため、ほかの理由を知らない値の文言で黙って示さないよう止まる。
func requireUnknownValue(key string, reason github.UnavailableReason) {
	if reason != github.UnavailableUnknownValue {
		invariant.Violated[struct{}]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
}
