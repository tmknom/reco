// Package github は GitHub REST API でリポジトリの設定を取得・更新し、要求の失敗を種類に分けて返す。
package github

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/tmknom/reco/internal/observation"
)

const (
	apiVersion     = "2026-03-10"
	userAgent      = "reco (https://github.com/tmknom/reco)"
	requestTimeout = 30 * time.Second
	// maxResponseBytes は応答本文を読む上限。リポジトリの応答は数 KB で、上限は異常な応答を読み続けないためにある。
	maxResponseBytes = 1 << 20
)

// Client は GitHub REST API へ認証付きの要求を送る。
type Client struct {
	token      string
	baseURL    *url.URL
	httpClient *http.Client
	requestLog requestLog
}

// Option は Client の省略できる設定を変える。
type Option func(*Client)

// WithBaseURL は送信先を u のオリジン (scheme と host) に変える。
// httptest のサーバへ向けるためのもので、平文 HTTP の送信先を指定できる唯一の経路である。u の path は使わない。
func WithBaseURL(u *url.URL) Option {
	return func(c *Client) {
		c.baseURL = &url.URL{Scheme: u.Scheme, Host: u.Host}
	}
}

// WithRequestLog は要求ごとの診断ログの出力先 logger と、所要時間を測る時計 now を設定する。
func WithRequestLog(logger *slog.Logger, now func() time.Time) Option {
	return func(c *Client) {
		c.requestLog = requestLog{logger: logger, now: now}
	}
}

// New は token で認証する Client を作る。
func New(token string, opts ...Option) *Client {
	c := &Client{
		token:      token,
		baseURL:    &url.URL{Scheme: "https", Host: "api.github.com"},
		requestLog: requestLog{logger: slog.New(slog.DiscardHandler)},
		httpClient: &http.Client{
			Timeout: requestTimeout,
			// リダイレクト先へ認証情報を送らず、要求を再送しないため、3xx を追従せずに受け取る
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// get は u へ本文のない GET を送り、正常応答 normalStatus の応答本文を maxResponseBytes まで読んで返す。
func (c *Client) get(ctx context.Context, u *url.URL, normalStatus int) ([]byte, error) {
	_, data, err := c.sendWithBodyLimit(ctx, http.MethodGet, u, nil, []int{normalStatus}, maxResponseBytes)
	return data, err
}

// sendWithBodyLimit は要求を送り、normalStatuses のどれかを正常応答とし、応答本文を maxBodyBytes まで読んで返す。失敗しても reco からは送り直さない。
// status は受け取った応答のステータスで、応答を受け取れなかったときは 0 になる。
// すべての要求がここを通るため、要求のログもここで出し、要求を送る経路を足しても行が漏れないようにする。
func (c *Client) sendWithBodyLimit(ctx context.Context, method string, u *url.URL, body []byte, normalStatuses []int, maxBodyBytes int) (status int, data []byte, err error) {
	end := c.requestLog.begin(ctx, method, u)
	status, header, data, err := c.exchange(ctx, method, u, body, normalStatuses, maxBodyBytes)
	end(status, header, err)
	return status, data, err
}

// exchange は要求を 1 回送って応答を受け取る。status と header は、応答を受け取れなかったとき 0 と nil になる。
func (c *Client) exchange(ctx context.Context, method string, u *url.URL, body []byte, normalStatuses []int, maxBodyBytes int) (status int, header http.Header, data []byte, err error) {
	// http.NewRequestWithContext は URL の解析に失敗し得る形をとるが、ここでは組み立て済みの URL を渡すため、到達しない失敗の分岐を作らないように直接組み立てる
	req := (&http.Request{Method: method, URL: u, Header: http.Header{}}).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", userAgent)
	if body != nil {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%w: %w", observation.ErrCommunicationFailure, err)
	}
	// 読み取りだけの応答本文で、Close の失敗は読み取った結果に影響しない
	defer func() { _ = resp.Body.Close() }()

	if !slices.Contains(normalStatuses, resp.StatusCode) {
		// 本文は使わないが、接続を次の要求に使うため上限まで読み捨てる (GitHub API 通信の設計)。
		// 読み捨ての失敗は、すでに決まった要求の失敗の種類を変えない
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, int64(maxBodyBytes)))
		return resp.StatusCode, resp.Header, nil, classifyFailure(resp.StatusCode, resp.Header)
	}
	data, err = readResponseBody(resp.Body, maxBodyBytes)
	return resp.StatusCode, resp.Header, data, err
}

// readResponseBody は応答本文を maxBytes まで読む。
// 上限で切り詰めると JSON の解析エラーになって原因が読めないため、超過を区別して返す。
func readResponseBody(r io.Reader, maxBytes int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(maxBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", observation.ErrCommunicationFailure, err)
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("%w: body exceeds %d bytes", observation.ErrUnexpectedResponse, maxBytes)
	}
	return data, nil
}
