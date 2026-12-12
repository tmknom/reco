package github

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tmknom/reco/internal/observation"
)

// loggedResponseHeaders はログに出す応答ヘッダーの許可一覧。小文字の名前で持ち、一覧にないヘッダーは出さない。
var loggedResponseHeaders = []string{"x-github-request-id", "x-ratelimit-remaining", "x-ratelimit-reset", "retry-after"}

type requestLog struct {
	logger *slog.Logger
	now    func() time.Time
}

type requestEnd func(status int, header http.Header, err error)

// begin は要求の開始を記録し、要求が終わったときに呼ぶ requestEnd を返す。
// レベルが debug でなければ、時計を読まず、何も出さない requestEnd を返す。行を組み立てる費用を、ログを出さない実行に負わせないため。
func (r requestLog) begin(ctx context.Context, method string, u *url.URL) requestEnd {
	if !r.logger.Enabled(ctx, slog.LevelDebug) {
		return func(int, http.Header, error) {}
	}
	started := r.now()
	return func(status int, header http.Header, err error) {
		r.write(ctx, method, u, r.now().Sub(started), status, header, err)
	}
}

func (r requestLog) write(ctx context.Context, method string, u *url.URL, elapsed time.Duration, status int, header http.Header, err error) {
	attrs := []slog.Attr{slog.String("method", method), slog.String("url", u.String())}
	if status != 0 {
		attrs = append(attrs, slog.Int("status", status))
	}
	attrs = append(attrs, slog.Int64("duration_ms", elapsed.Milliseconds()))
	attrs = append(attrs, slog.Attr{Key: "response_headers", Value: slog.GroupValue(loggedHeaderAttrs(header)...)})
	if errors.Is(err, observation.ErrCommunicationFailure) {
		attrs = append(attrs, slog.String("failure", communicationFailureWord(ctx, err)))
	}
	r.logger.LogAttrs(ctx, slog.LevelDebug, "github request", attrs...)
}

// loggedHeaderAttrs は許可一覧のヘッダーだけを、一覧の順に小文字の名前の attribute にして返す。
// 空の値も、ヘッダーがあった事実として出す。
func loggedHeaderAttrs(header http.Header) []slog.Attr {
	var attrs []slog.Attr
	for _, name := range loggedResponseHeaders {
		values := header.Values(name)
		if len(values) == 0 {
			continue
		}
		attrs = append(attrs, slog.String(name, strings.Join(values, ", ")))
	}
	return attrs
}

// communicationFailureWord は通信の失敗の内訳を返す。
// 判定の順は GitHub API 通信の設計の要求のログが定める。
func communicationFailureWord(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return "interrupted"
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return "timeout"
	}
	return "connection_failure"
}
