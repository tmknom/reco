package jsonresult

import (
	"errors"

	"github.com/tmknom/reco/internal/observation"
)

// Cause は、観測操作か更新要求が失敗した種類の JSON の語。開いた列挙で、種類が増えると値が増える。
type Cause string

const (
	CauseUnauthorized         Cause = "unauthorized"
	CauseForbidden            Cause = "forbidden"
	CauseRateLimited          Cause = "rate_limited"
	CauseNotFound             Cause = "not_found"
	CauseUnprocessable        Cause = "unprocessable"
	CauseConflict             Cause = "conflict"
	CauseRedirect             Cause = "redirect"
	CauseUnexpectedResponse   Cause = "unexpected_response"
	CauseCommunicationFailure Cause = "communication_failure"
	CauseArchivedRepository   Cause = "archived_repository"
)

// Causes は、すべての Cause を返す。JSON Schema の列挙と食い違えばテストで検出するために使う。
func Causes() []Cause {
	return []Cause{
		CauseUnauthorized, CauseForbidden, CauseRateLimited, CauseNotFound, CauseUnprocessable,
		CauseConflict, CauseRedirect, CauseUnexpectedResponse, CauseCommunicationFailure, CauseArchivedRepository,
	}
}

// CauseOf は、err が包む、観測操作か更新要求の失敗の種類の語と真を返す。どの種類も包まなければ偽を返す。
// 一つの err が二つの種類を包むときは、上の case から先に当たった種類にする。
func CauseOf(err error) (Cause, bool) {
	switch {
	case errors.Is(err, observation.ErrUnauthorized):
		return CauseUnauthorized, true
	case errors.Is(err, observation.ErrForbidden):
		return CauseForbidden, true
	case errors.Is(err, observation.ErrRateLimited):
		return CauseRateLimited, true
	case errors.Is(err, observation.ErrNotFound):
		return CauseNotFound, true
	case errors.Is(err, observation.ErrUnprocessable):
		return CauseUnprocessable, true
	case errors.Is(err, observation.ErrConflict):
		return CauseConflict, true
	case errors.Is(err, observation.ErrRedirect):
		return CauseRedirect, true
	case errors.Is(err, observation.ErrUnexpectedResponse):
		return CauseUnexpectedResponse, true
	case errors.Is(err, observation.ErrCommunicationFailure):
		return CauseCommunicationFailure, true
	case errors.Is(err, observation.ErrArchivedRepository):
		return CauseArchivedRepository, true
	}
	return "", false
}
