package github

import (
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/tmknom/reco/internal/observation"
)

func TestNew(t *testing.T) {
	c := New("token")
	if c.httpClient.Timeout <= 0 {
		t.Errorf("http client timeout = %v, want a positive limit", c.httpClient.Timeout)
	}
}

// TestClientMethodPrefixes は、Client の公開メソッドが、読み取りの Observe か、lint の forbidigo 規則が internal/apply の外で禁じる更新の接頭辞で始まることを確かめる。
// 規則は更新メソッドを接頭辞で見分けるため、別の接頭辞の更新メソッドを足すと、ほかの package から呼んでも lint が検出しない。
// 接頭辞は lint の設定から読み、その接頭辞を規則に足すか、名前を合わせるまで、このテストが失敗するようにする。
//
//trace:checks INV-003
func TestClientMethodPrefixes(t *testing.T) {
	config, err := os.ReadFile("../../scripts/golangci-lint/.golangci.yml")
	if err != nil {
		t.Fatalf("read lint configuration: %v", err)
	}
	rule := regexp.MustCompile(`pattern: \^github\\\.Client\\\.\(([A-Za-z|]+)\)`).FindSubmatch(config)
	if rule == nil {
		t.Fatal("lint configuration has no forbidigo pattern for update methods of github.Client")
	}
	prefixes := regexp.MustCompile(`^(Observe|` + string(rule[1]) + `)`)
	for method := range reflect.TypeFor[*Client]().Methods() {
		if !prefixes.MatchString(method.Name) {
			t.Errorf("method %s starts with neither Observe nor a prefix of update methods forbidden outside internal/apply", method.Name)
		}
	}
}

const sendTestBody = `{"ok":true}`

// TestSendWithBodyLimitNormalStatuses は、要求ごとに渡した正常応答のステータスのどれかだけを成功とすることを確かめる。
//
//trace:checks FR-013
func TestSendWithBodyLimitNormalStatuses(t *testing.T) {
	cases := []struct {
		name           string
		normalStatuses []int
		status         int
		wantData       string
		wantErr        error
	}{
		{name: "200 for a 200 request returns the body", normalStatuses: []int{http.StatusOK}, status: http.StatusOK, wantData: sendTestBody},
		{name: "204 for a 200 request is unexpected response", normalStatuses: []int{http.StatusOK}, status: http.StatusNoContent, wantErr: observation.ErrUnexpectedResponse},
		{name: "204 for a 204 request succeeds", normalStatuses: []int{http.StatusNoContent}, status: http.StatusNoContent},
		{name: "200 for a 204 request is unexpected response", normalStatuses: []int{http.StatusNoContent}, status: http.StatusOK, wantErr: observation.ErrUnexpectedResponse},
		{name: "202 for a 200 or 202 request returns the body", normalStatuses: []int{http.StatusOK, http.StatusAccepted}, status: http.StatusAccepted, wantData: sendTestBody},
		{name: "201 for a 200 or 202 request is unexpected response", normalStatuses: []int{http.StatusOK, http.StatusAccepted}, status: http.StatusCreated, wantErr: observation.ErrUnexpectedResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(sendTestBody))
			})
			u := c.repositoryURL(mustReference(t, "owner/repo"))

			status, data, err := c.sendWithBodyLimit(t.Context(), http.MethodGet, u, nil, tc.normalStatuses, maxResponseBytes)
			if status != tc.status {
				t.Errorf("sendWithBodyLimit() status = %d, want %d", status, tc.status)
			}
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("sendWithBodyLimit() error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("sendWithBodyLimit() error = %v", err)
			}
			if string(data) != tc.wantData {
				t.Errorf("sendWithBodyLimit() data = %q, want %q", data, tc.wantData)
			}
		})
	}
}

// TestSendBodyLimit は、send が要求ごとの上限を渡さないとき、応答本文を maxResponseBytes まで読むことを確かめる。
//
//trace:checks FR-004 QR-002
func TestSendBodyLimit(t *testing.T) {
	cases := []struct {
		name    string
		size    int
		wantErr error
	}{
		{name: "body at maxResponseBytes is read", size: maxResponseBytes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(bytes.Repeat([]byte("a"), tc.size))
			})
			_, data, err := c.send(t.Context(), http.MethodGet, c.repositoryURL(mustReference(t, "owner/repo")), nil, http.StatusOK)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("send() error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("send() error = %v", err)
			}
			if len(data) != tc.size {
				t.Errorf("send() returned %d bytes, want %d", len(data), tc.size)
			}
		})
	}
}

// TestSendWithBodyLimitConnectionReuseAfterFailure は、正常応答以外の応答の本文を上限まで読み捨て、次の要求に同じ接続を使うことを確かめる。
// net/http は読み切らずに閉じた本文を 256 KiB まで裏で読み捨てて接続を戻すが、戻る前に次の要求が新しい接続を開くことがあり、
// 小さな本文ではその競合がまれにしか起きず検出できない。そのため、裏の読み捨てが及ばない大きさの本文で確かめる。
// 上限を超える本文は、上限より先を読まずに閉じるため、その接続は再利用されない。
func TestSendWithBodyLimitConnectionReuseAfterFailure(t *testing.T) {
	const limit = 1 << 20
	cases := []struct {
		name            string
		failureBodySize int
		wantConnections int
	}{
		{name: "failure body within the limit is discarded and the connection is reused", failureBodySize: 512 << 10, wantConnections: 1},
		{name: "failure body over the limit is not read to the end and the connection is not reused", failureBodySize: limit + 512<<10, wantConnections: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var connections atomic.Int32
			requests := 0
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests++
				if requests == 1 {
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write(bytes.Repeat([]byte("a"), tc.failureBodySize))
					return
				}
				_, _ = w.Write([]byte(sendTestBody))
			}))
			srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					connections.Add(1)
				}
			}
			srv.Start()
			t.Cleanup(srv.Close)
			u, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			c := New(testToken, WithBaseURL(u))
			target := c.repositoryURL(mustReference(t, "owner/repo"))

			if _, _, err := c.sendWithBodyLimit(t.Context(), http.MethodGet, target, nil, []int{http.StatusOK}, limit); !errors.Is(err, observation.ErrNotFound) {
				t.Fatalf("first sendWithBodyLimit() error = %v, want %v", err, observation.ErrNotFound)
			}
			if _, _, err := c.sendWithBodyLimit(t.Context(), http.MethodGet, target, nil, []int{http.StatusOK}, limit); err != nil {
				t.Fatalf("second sendWithBodyLimit() error = %v", err)
			}
			if got := connections.Load(); got != int32(tc.wantConnections) {
				t.Errorf("connections = %d, want %d", got, tc.wantConnections)
			}
		})
	}
}

func TestReadResponseBody(t *testing.T) {
	// maxResponseBytes と違う上限を渡し、渡した上限で判定することを確かめる
	const limit = 10
	cases := []struct {
		name    string
		size    int
		wantErr error
	}{
		{name: "body at the given limit is read", size: limit},
		{name: "body over the given limit is unexpected response", size: limit + 1, wantErr: observation.ErrUnexpectedResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := bytes.Repeat([]byte("a"), tc.size)
			got, err := readResponseBody(bytes.NewReader(body), limit)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("readResponseBody() error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("readResponseBody() error = %v", err)
			}
			if !bytes.Equal(got, body) {
				t.Errorf("readResponseBody() returned %d bytes, want %d", len(got), len(body))
			}
		})
	}

	t.Run("read failure is communication failure", func(t *testing.T) {
		readErr := errors.New("connection reset")
		_, err := readResponseBody(iotest.ErrReader(readErr), maxResponseBytes)
		if !errors.Is(err, observation.ErrCommunicationFailure) || !errors.Is(err, readErr) {
			t.Errorf("readResponseBody() error = %v, want %v wrapping %v", err, observation.ErrCommunicationFailure, readErr)
		}
	})
}
