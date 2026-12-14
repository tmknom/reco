package github

import (
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
)

// UpdateRejection は、GitHub が更新要求を拒否した更新操作の失敗で、応答の HTTP ステータスを持つ。
type UpdateRejection struct {
	Status int
	Err    error
}

// Error は、包んだ error の文言を返す。
func (r *UpdateRejection) Error() string {
	return r.Err.Error()
}

// Unwrap は、包んだ error を返す。
func (r *UpdateRejection) Unwrap() error {
	return r.Err
}

// classifyFailure は、要求の正常応答以外の応答を失敗の種類に変換する。
// Location などのヘッダーと応答本文は、秘密情報を含み得るため文言に入れない。
func classifyFailure(status int, header http.Header) error {
	var kind error
	switch {
	case 300 <= status && status < 400:
		return fmt.Errorf("%w (HTTP %d): the repository may have been renamed or transferred; specify its current name", observation.ErrRedirect, status)
	case status == http.StatusUnauthorized:
		kind = observation.ErrUnauthorized
	case status == http.StatusForbidden && isRateLimited(header):
		kind = observation.ErrRateLimited
	case status == http.StatusForbidden:
		kind = observation.ErrForbidden
	case status == http.StatusNotFound:
		kind = observation.ErrNotFound
	case status == http.StatusConflict:
		kind = observation.ErrConflict
	case status == http.StatusUnprocessableEntity:
		kind = observation.ErrUnprocessable
	case status == http.StatusTooManyRequests:
		kind = observation.ErrRateLimited
	default:
		kind = observation.ErrUnexpectedResponse
	}
	return fmt.Errorf("%w (HTTP %d)", kind, status)
}

// isRateLimited は、ステータスだけでは権限不足と区別できない 403 がレート制限によるものかを、GitHub が返す応答ヘッダーで判定する。
func isRateLimited(header http.Header) bool {
	return header.Get("Retry-After") != "" || header.Get("X-RateLimit-Remaining") == "0"
}
