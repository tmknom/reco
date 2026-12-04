package changeplan

import "errors"

// ErrInvalidInput は、設定ファイルの読み込みか対象の選択が失敗し、GitHub へ要求を送る前に変更計画を作れなかったこと。
// 観測操作の失敗は含まない。
var ErrInvalidInput = errors.New("invalid input")

// ErrNotApplicable は、適用不能な変更予定があり、承認の対象を導けないこと。
var ErrNotApplicable = errors.New("plan cannot be applied")

// invalidInputError は、利用者が直す入力の失敗 err を、文言を変えずに ErrInvalidInput としても判定できるようにする。
// 文言は設定ファイルのパスか対象名を含み、利用者向けの文言として確定しているため、ErrInvalidInput の文言を足さない。
type invalidInputError struct {
	err error
}

func (e *invalidInputError) Error() string {
	return e.err.Error()
}

func (e *invalidInputError) Unwrap() []error {
	return []error{ErrInvalidInput, e.err}
}
