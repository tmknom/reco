package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/observation"
)

// logStep は、テストの時計が読まれるたびに進む時間。要求のログのかかった時間は、開始と終了の2回の読み取りの差になる。
const logStep = 7 * time.Millisecond

func TestLoggedHeaderAttrs(t *testing.T) {
	cases := []struct {
		name   string
		header http.Header
		want   []slog.Attr
	}{
		{
			name: "all listed headers are logged under lower-case names",
			header: http.Header{
				"X-Github-Request-Id":   {"ABCD:1234"},
				"X-Ratelimit-Remaining": {"59"},
				"X-Ratelimit-Reset":     {"1700000000"},
				"Retry-After":           {"60"},
			},
			want: []slog.Attr{
				slog.String("x-github-request-id", "ABCD:1234"),
				slog.String("x-ratelimit-remaining", "59"),
				slog.String("x-ratelimit-reset", "1700000000"),
				slog.String("retry-after", "60"),
			},
		},
		{
			name:   "absent listed headers are not logged",
			header: http.Header{"X-Ratelimit-Remaining": {"59"}},
			want:   []slog.Attr{slog.String("x-ratelimit-remaining", "59")},
		},
		{
			name:   "headers outside the list are not logged",
			header: http.Header{"Location": {"https://example.test/"}, "Set-Cookie": {"a=b"}, "Content-Type": {"application/json"}},
			want:   nil,
		},
		{
			name:   "empty value is logged as an empty string",
			header: http.Header{"Retry-After": {""}},
			want:   []slog.Attr{slog.String("retry-after", "")},
		},
		{
			name:   "repeated header is joined with a comma and a space",
			header: http.Header{"Retry-After": {"1", "2"}},
			want:   []slog.Attr{slog.String("retry-after", "1, 2")},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := loggedHeaderAttrs(tc.header)
			if !slices.EqualFunc(got, tc.want, slog.Attr.Equal) {
				t.Errorf("loggedHeaderAttrs() = %v, want %v", got, tc.want)
			}
		})
	}
}

// fakeNetError は、Timeout の結果を指定できる net.Error の偽物。
type fakeNetError struct{ timeout bool }

func (fakeNetError) Error() string   { return "fake net error" }
func (e fakeNetError) Timeout() bool { return e.timeout }
func (fakeNetError) Temporary() bool { return false }

func TestCommunicationFailureWord(t *testing.T) {
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	cases := []struct {
		name string
		ctx  context.Context
		err  error
		want string
	}{
		{name: "ended context is interrupted even when the error is a timeout", ctx: ended, err: fakeNetError{timeout: true}, want: "interrupted"},
		{name: "wrapped timeout on a live context is timeout", ctx: t.Context(), err: fmt.Errorf("send: %w", fakeNetError{timeout: true}), want: "timeout"},
		{name: "net error that is not a timeout is connection_failure", ctx: t.Context(), err: fakeNetError{}, want: "connection_failure"},
		{name: "plain error is connection_failure", ctx: t.Context(), err: errors.New("connection reset"), want: "connection_failure"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := communicationFailureWord(tc.ctx, tc.err); got != tc.want {
				t.Errorf("communicationFailureWord() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRequestLogBegin は、要求の結果ごとに、要求のログの1行が持つ項目を確かめる。
// msg とキーは CLI 仕様の契約ではないが、GitHub API 通信の設計が定める record の形で、値を確かめるために使う。
func TestRequestLogBegin(t *testing.T) {
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	u := &url.URL{Scheme: "https", Host: "api.github.com", Path: "/repos/owner/repo"}
	communicationFailure := fmt.Errorf("%w: %w", observation.ErrCommunicationFailure, errors.New("connection reset"))
	cases := []struct {
		name        string
		ctx         context.Context
		status      int
		header      http.Header
		err         error
		wantStatus  any
		wantHeaders map[string]any
		wantFailure any
	}{
		{
			name: "normal response logs the status and listed headers without failure", ctx: t.Context(),
			status: http.StatusOK, header: http.Header{"X-Github-Request-Id": {"ABCD:1234"}},
			wantStatus: float64(http.StatusOK), wantHeaders: map[string]any{"x-github-request-id": "ABCD:1234"},
		},
		{
			name: "failure response logs the status without failure", ctx: t.Context(),
			status: http.StatusNotFound, err: observation.ErrNotFound,
			wantStatus: float64(http.StatusNotFound),
		},
		{
			name: "communication failure in the body logs both the status and failure", ctx: t.Context(),
			status: http.StatusOK, err: communicationFailure,
			wantStatus: float64(http.StatusOK), wantFailure: "connection_failure",
		},
		{
			name: "no response logs failure without the status", ctx: t.Context(),
			err:         communicationFailure,
			wantFailure: "connection_failure",
		},
		{
			name: "request after the interruption logs interrupted", ctx: ended,
			err:         communicationFailure,
			wantFailure: "interrupted",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			end := newDebugRequestLog(&out).begin(tc.ctx, http.MethodPatch, u)
			end(tc.status, tc.header, tc.err)

			records := decodeLogLines(t, &out)
			if len(records) != 1 {
				t.Fatalf("got %d log lines, want 1: %s", len(records), out.String())
			}
			record := records[0]
			if record["level"] != "DEBUG" || record["method"] != http.MethodPatch || record["url"] != u.String() {
				t.Errorf("got level %v, method %v, url %v, want DEBUG, PATCH, %s", record["level"], record["method"], record["url"], u)
			}
			if record["duration_ms"] != float64(logStep.Milliseconds()) {
				t.Errorf("got duration_ms %v, want %d", record["duration_ms"], logStep.Milliseconds())
			}
			if record["status"] != tc.wantStatus {
				t.Errorf("got status %v, want %v", record["status"], tc.wantStatus)
			}
			gotHeaders, _ := record["response_headers"].(map[string]any)
			if len(gotHeaders) != len(tc.wantHeaders) {
				t.Errorf("got response_headers %v, want %v", record["response_headers"], tc.wantHeaders)
			}
			for name, want := range tc.wantHeaders {
				if gotHeaders[name] != want {
					t.Errorf("got response_headers[%s] %v, want %v", name, gotHeaders[name], want)
				}
			}
			if record["failure"] != tc.wantFailure {
				t.Errorf("got failure %v, want %v", record["failure"], tc.wantFailure)
			}
		})
	}

	t.Run("disabled debug level logs nothing and does not read the clock", func(t *testing.T) {
		var out bytes.Buffer
		r := requestLog{
			logger: slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelError})),
			now: func() time.Time {
				t.Error("clock was read while the debug level is disabled")
				return time.Time{}
			},
		}
		r.begin(t.Context(), http.MethodGet, u)(http.StatusOK, nil, nil)
		if out.Len() != 0 {
			t.Errorf("got log %q, want empty", out.String())
		}
	})
}

// TestSendWithBodyLimit_RequestLog は、送信が exchange の結果を要求のログに渡すことと、
// net/http が返す失敗が、要求のログの内訳の前提 (時間切れは Timeout が真の net.Error を連鎖に持つ) に合うことを確かめる。
func TestSendWithBodyLimit_RequestLog(t *testing.T) {
	cases := []struct {
		name        string
		handler     http.HandlerFunc
		httpTimeout time.Duration
		wantStatus  any
		wantHeaders map[string]any
		wantFailure any
	}{
		{
			name: "response status and headers reach the log",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-GitHub-Request-Id", "ABCD:1234")
				_, _ = w.Write([]byte(`{}`))
			},
			wantStatus:  float64(http.StatusOK),
			wantHeaders: map[string]any{"x-github-request-id": "ABCD:1234"},
		},
		{
			// レート制限の応答ヘッダーは正常応答以外で返るため、正常応答と別の経路で渡ることを確かめる
			name: "failure response status and headers reach the log",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusForbidden)
			},
			wantStatus:  float64(http.StatusForbidden),
			wantHeaders: map[string]any{"retry-after": "60"},
		},
		{
			name:        "connection cut in the body logs the status and connection_failure",
			handler:     respondTruncatedBody(t),
			wantStatus:  float64(http.StatusOK),
			wantFailure: "connection_failure",
		},
		{
			name: "no response within the client timeout logs timeout without the status",
			handler: func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			httpTimeout: 50 * time.Millisecond,
			wantFailure: "timeout",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			c, u := newLoggedClient(t, tc.handler, &out)
			if tc.httpTimeout != 0 {
				c.httpClient.Timeout = tc.httpTimeout
			}

			_, _, _ = c.sendWithBodyLimit(t.Context(), http.MethodGet, u, nil, []int{http.StatusOK}, maxResponseBytes)

			records := decodeLogLines(t, &out)
			if len(records) != 1 {
				t.Fatalf("got %d log lines, want 1: %s", len(records), out.String())
			}
			record := records[0]
			if record["method"] != http.MethodGet || record["url"] != u.String() || record["duration_ms"] != float64(logStep.Milliseconds()) {
				t.Errorf("got method %v, url %v, duration_ms %v, want GET, %s, %d", record["method"], record["url"], record["duration_ms"], u, logStep.Milliseconds())
			}
			if record["status"] != tc.wantStatus {
				t.Errorf("got status %v, want %v", record["status"], tc.wantStatus)
			}
			gotHeaders, _ := record["response_headers"].(map[string]any)
			if len(gotHeaders) != len(tc.wantHeaders) {
				t.Errorf("got response_headers %v, want %v", record["response_headers"], tc.wantHeaders)
			}
			for name, want := range tc.wantHeaders {
				if gotHeaders[name] != want {
					t.Errorf("got response_headers[%s] %v, want %v", name, gotHeaders[name], want)
				}
			}
			if record["failure"] != tc.wantFailure {
				t.Errorf("got failure %v, want %v", record["failure"], tc.wantFailure)
			}
		})
	}
}

// TestSendWithBodyLimit_RequestLogHidesSecrets は、トークン、要求と応答の本文、Location、許可一覧にないヘッダーを要求のログに出さないことを確かめる。
//
//trace:checks QR-001
func TestSendWithBodyLimit_RequestLogHidesSecrets(t *testing.T) {
	const (
		requestBodyMarker  = "marker-request-body"
		responseBodyMarker = "marker-response-body"
		locationMarker     = "marker-location"
		otherHeaderMarker  = "marker-other-header"
	)
	var out bytes.Buffer
	c, u := newLoggedClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://example.test/"+locationMarker)
		w.Header().Set("X-Other", otherHeaderMarker)
		_, _ = w.Write([]byte(responseBodyMarker))
	}, &out)

	if _, _, err := c.sendWithBodyLimit(t.Context(), http.MethodPut, u, []byte(requestBodyMarker), []int{http.StatusOK}, maxResponseBytes); err != nil {
		t.Fatalf("sendWithBodyLimit() error = %v", err)
	}

	if len(decodeLogLines(t, &out)) != 1 {
		t.Fatalf("got log %q, want one line for the request", out.String())
	}
	for _, secret := range []string{testToken, "Bearer", requestBodyMarker, responseBodyMarker, locationMarker, otherHeaderMarker} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("got log containing %q: %s", secret, out.String())
		}
	}
}

// newDebugRequestLog は、out に debug の JSON で書き、読まれるたびに logStep 進む時計を持つ requestLog を作る。
func newDebugRequestLog(out *bytes.Buffer) requestLog {
	elapsed := time.Duration(0)
	return requestLog{
		logger: slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug})),
		now: func() time.Time {
			elapsed += logStep
			return time.Unix(0, 0).Add(elapsed)
		},
	}
}

// newLoggedClient は、handler に向けて送り、要求のログを out に書く Client と、送り先のリポジトリの URL を作る。
func newLoggedClient(t *testing.T, handler http.HandlerFunc, out *bytes.Buffer) (*Client, *url.URL) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	base, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	r := newDebugRequestLog(out)
	c := New(testToken, WithBaseURL(base), WithRequestLog(r.logger, r.now))
	return c, c.repositoryURL(mustReference(t, "owner/repo"))
}

// decodeLogLines は、JSON のログを 1 行 1 record の map に復号する。
func decodeLogLines(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

// respondTruncatedBody は、Content-Length より短い本文を送って接続を切り、本文の受信の途中で失敗させる。
func respondTruncatedBody(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\nshort")
		_ = buf.Flush()
		_ = conn.Close()
	}
}
