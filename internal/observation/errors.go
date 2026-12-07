package observation

import (
	"errors"

	"github.com/tmknom/reco/internal/repository"
)

// GitHub への要求が失敗した種類。観測操作の失敗と更新操作の失敗が同じ種類を使う。
// 観測結果の package に置く理由は、アーキテクチャ設計の package の分け方にある。
var (
	// ErrUnauthorized は、認証情報が受け入れられなかったことを表す。
	ErrUnauthorized = errors.New("authentication failed")
	// ErrForbidden は、操作が拒否されたことを表す。レート制限と判定できる拒否は含めない。
	ErrForbidden = errors.New("permission denied")
	// ErrRateLimited は、GitHub の利用枠の超過により拒否されたことを表す。
	ErrRateLimited = errors.New("rate limit exceeded")
	// ErrNotFound は、GitHub が対象を見つけられないと応答したことを表す。
	// GitHub は権限のない非公開リポジトリにも 404 を返すため、文言で不存在を断定しない。
	ErrNotFound = errors.New("not found or not accessible")
	// ErrUnprocessable は、GitHub が要求の内容を処理できないと応答したことを表す。
	// GitHub は値の検証の失敗にも過剰な要求にも 422 を返すため、文言で原因を断定しない。
	ErrUnprocessable = errors.New("request not processable")
	// ErrConflict は、GitHub が要求を対象の現在の状態と両立しないと応答したことを表す。
	// GitHub は要求の前提となる設定の状態が成り立たないときにも、所有 Organization による制限にも 409 を返すため、文言で原因を断定しない。
	ErrConflict = errors.New("request conflicts with the current state")
	// ErrRedirect は、リダイレクト応答を受けて追従しなかったことを表す。
	ErrRedirect = errors.New("redirect not followed")
	// ErrUnexpectedResponse は、取得や更新の契約に適合しない応答を受けたことを表す。
	ErrUnexpectedResponse = errors.New("unexpected response")
	// ErrCommunicationFailure は、接続の失敗、時間切れ、中断などで応答を受け取りきれなかったことを表す。
	ErrCommunicationFailure = errors.New("communication failed")
)

// ErrArchivedRepository は、対象のリポジトリがアーカイブ済みのため、reco が観測を打ち切ったことを表す。
// リポジトリの取得は成功しているため、GitHub への要求が失敗した種類には含めない。
var ErrArchivedRepository = errors.New("archived repositories are not supported; unarchive it on GitHub to manage it with reco")

// FailureKinds は、観測操作が失敗した種類 (GitHub への要求が失敗した種類と、アーカイブ済みのリポジトリ) をすべて返す。
// 更新要求が失敗した種類は、GitHub への要求が失敗した種類で、この一覧に含まれる。
// sentinel error は列挙ではなく網羅の switch を書けないため、種類を別の形式 (JSON の語など) にも持つとき、足し忘れをテストで検出するために使う。
func FailureKinds() []error {
	return []error{
		ErrUnauthorized, ErrForbidden, ErrRateLimited, ErrNotFound, ErrUnprocessable, ErrConflict, ErrRedirect, ErrUnexpectedResponse, ErrCommunicationFailure,
		ErrArchivedRepository,
	}
}

// Failure は、Repository の観測操作の失敗を表す。
// 失敗した Repository を判定に使えるよう型にしており、文言と失敗の種類は包んだ error のままにする。
type Failure struct {
	Repository repository.Reference
	Err        error
}

func (e *Failure) Error() string { return e.Err.Error() }

func (e *Failure) Unwrap() error { return e.Err }
