package github

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/tmknom/reco/internal/observation"
)

// 失敗の種類ごとの次にすること。何を示すかは GitHub API 通信の設計の失敗のエラーが示す次にすることが定める。
const (
	permissionNextStep         = "the role of the token owner or the permissions of the token may be insufficient; use a token of an account with the Admin role on the repository"
	unauthorizedNextStep       = "the token may be invalid or expired; set a new token in GH_TOKEN or GITHUB_TOKEN, or log in again with gh auth login if the token comes from gh"
	repositoryNotFoundNextStep = "the repository name may be misspelled, or the account that owns the token may not have the Admin role on the repository; check the name, and the active account with gh auth status if the token comes from gh"
)

// maxWaitDigits は、待つ時間の値の桁数の上限。理由は GitHub API 通信の設計のレート制限にある。
const maxWaitDigits = 10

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
// 例外は待つ時間で、Retry-After などの値を整数として読み直し、整形した数字だけを入れる。
func classifyFailure(status int, header http.Header) error {
	var kind error
	switch {
	case 300 <= status && status < 400:
		return fmt.Errorf("%w (HTTP %d): the repository may have been renamed or transferred; specify its current name", observation.ErrRedirect, status)
	case status == http.StatusUnauthorized:
		return fmt.Errorf("%w (HTTP %d): %s", observation.ErrUnauthorized, status, unauthorizedNextStep)
	case status == http.StatusForbidden && isRateLimited(header), status == http.StatusTooManyRequests:
		return fmt.Errorf("%w (HTTP %d): %s", observation.ErrRateLimited, status, rateLimitWaitText(header))
	case status == http.StatusForbidden:
		return fmt.Errorf("%w (HTTP %d): %s", observation.ErrForbidden, status, permissionNextStep)
	case status == http.StatusNotFound:
		kind = observation.ErrNotFound
	case status == http.StatusConflict:
		kind = observation.ErrConflict
	case status == http.StatusUnprocessableEntity:
		kind = observation.ErrUnprocessable
	default:
		kind = observation.ErrUnexpectedResponse
	}
	return fmt.Errorf("%w (HTTP %d)", kind, status)
}

// withNotFoundNextStep は、読み取り要求の失敗 err が対象を見つけられないものなら、次にすること nextStep を添える。
// 更新要求の 404 には添えない。理由は GitHub API 通信の設計の失敗のエラーが示す次にすることにある。
func withNotFoundNextStep(err error, nextStep string) error {
	if !errors.Is(err, observation.ErrNotFound) {
		return err
	}
	return fmt.Errorf("%w: %s", err, nextStep)
}

// rateLimitWaitText は、レート制限のエラーが示す待ち方を、応答ヘッダー header から GitHub API 通信の設計のレート制限の順で決める。
func rateLimitWaitText(header http.Header) string {
	if seconds, ok := readableWaitValue(header.Values("Retry-After")); ok {
		return fmt.Sprintf("wait %d seconds before running reco again", seconds)
	}
	if header.Get("X-RateLimit-Remaining") == "0" {
		if epoch, ok := readableWaitValue(header.Values("X-RateLimit-Reset")); ok {
			return fmt.Sprintf("wait until %s before running reco again", time.Unix(epoch, 0).UTC().Format(time.RFC3339))
		}
	}
	return "wait at least one minute before running reco again"
}

// readableWaitValue は、1個の値が ASCII の数字だけからなる1以上の maxWaitDigits 桁以下の整数なら、その値を返す。
func readableWaitValue(values []string) (int64, bool) {
	if len(values) != 1 || len(values[0]) == 0 || len(values[0]) > maxWaitDigits {
		return 0, false
	}
	for _, r := range values[0] {
		if r < '0' || '9' < r {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(values[0], 10, 64)
	return n, err == nil && n >= 1
}

// isRateLimited は、ステータスだけでは権限不足と区別できない 403 がレート制限によるものかを、GitHub が返す応答ヘッダーで判定する。
func isRateLimited(header http.Header) bool {
	return header.Get("Retry-After") != "" || header.Get("X-RateLimit-Remaining") == "0"
}
