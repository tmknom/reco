package github

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
)

//trace:checks FR-004
func TestIsRateLimited(t *testing.T) {
	cases := []struct {
		name   string
		header http.Header
		want   bool
	}{
		{name: "retry-after present is rate limited", header: http.Header{"Retry-After": {"60"}}, want: true},
		{name: "remaining zero is rate limited", header: http.Header{"X-Ratelimit-Remaining": {"0"}}, want: true},
		{name: "remaining non-zero is not rate limited", header: http.Header{"X-Ratelimit-Remaining": {"42"}}, want: false},
		{name: "empty retry-after is not rate limited", header: http.Header{"Retry-After": {""}}, want: false},
		{name: "no rate limit headers is not rate limited", header: http.Header{}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRateLimited(tc.header); got != tc.want {
				t.Errorf("isRateLimited() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-003 FR-004 FR-013
func TestClassifyFailure(t *testing.T) {
	const renameStep = "the repository may have been renamed or transferred; specify its current name"
	cases := []struct {
		name   string
		status int
		header http.Header
		want   error
		// wantNextStep は、エラーが何が起きたかに続けて示す次にすること。空なら、エラーは (HTTP n) で終わる。
		wantNextStep string
		// wantAbsent は、エラーに含めない文。
		wantAbsent string
	}{
		{name: "300 is redirect suggesting the current name", status: 300, want: observation.ErrRedirect, wantNextStep: renameStep},
		{name: "399 is redirect suggesting the current name", status: 399, want: observation.ErrRedirect, wantNextStep: renameStep},
		{name: "204 is unexpected response", status: 204, want: observation.ErrUnexpectedResponse},
		{name: "400 is unexpected response", status: 400, want: observation.ErrUnexpectedResponse},
		{
			name: "401 is unauthorized and says the token may be invalid and how to log in again", status: 401, want: observation.ErrUnauthorized,
			wantNextStep: "the token may be invalid or expired; set a new token in GH_TOKEN or GITHUB_TOKEN, or log in again with gh auth login if the token comes from gh",
		},
		{
			name: "403 without rate limit headers is forbidden and names the Admin role", status: 403, header: http.Header{}, want: observation.ErrForbidden,
			wantNextStep: "the role of the token owner or the permissions of the token may be insufficient; use a token of an account with the Admin role on the repository",
			wantAbsent:   "wait",
		},
		{
			name: "403 with retry-after is rate limited and says how long to wait", status: 403, header: http.Header{"Retry-After": {"60"}}, want: observation.ErrRateLimited,
			wantNextStep: "wait 60 seconds before running reco again",
			wantAbsent:   "Admin role",
		},
		{name: "404 is not found", status: 404, want: observation.ErrNotFound},
		{name: "409 is conflict", status: 409, want: observation.ErrConflict},
		{name: "422 is unprocessable", status: 422, want: observation.ErrUnprocessable},
		{
			name: "429 without rate limit headers is rate limited and says to wait a minute", status: 429, header: http.Header{}, want: observation.ErrRateLimited,
			wantNextStep: "wait at least one minute before running reco again",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := classifyFailure(tc.status, tc.header)
			for _, kind := range observation.FailureKinds() {
				if got, want := errors.Is(err, kind), errors.Is(tc.want, kind); got != want {
					t.Errorf("errors.Is(%v, %v) = %v, want %v", err, kind, got, want)
				}
			}
			if want := fmt.Sprintf("HTTP %d", tc.status); !strings.Contains(err.Error(), want) {
				t.Errorf("classifyFailure() error = %q, want it to contain %q", err, want)
			}
			switch {
			case tc.wantNextStep == "":
				if want := fmt.Sprintf("(HTTP %d)", tc.status); !strings.HasSuffix(err.Error(), want) {
					t.Errorf("classifyFailure() error = %q, want it to end with %q and carry no next step", err, want)
				}
			case !strings.Contains(err.Error(), "): "+tc.wantNextStep):
				t.Errorf("classifyFailure() error = %q, want the next step %q after the status", err, tc.wantNextStep)
			}
			if tc.wantAbsent != "" && strings.Contains(err.Error(), tc.wantAbsent) {
				t.Errorf("classifyFailure() error = %q, must not contain %q", err, tc.wantAbsent)
			}
		})
	}
}

// TestRateLimitWaitText は、待つ時間を示す文が、読める値だけを整数として読み直した形で示し、
// 読めない値の文字列をそのまま入れないことを確かめる。
//
//trace:checks FR-004 QR-001
func TestRateLimitWaitText(t *testing.T) {
	const fixed = "wait at least one minute before running reco again"
	cases := []struct {
		name   string
		header http.Header
		want   string
		// wantAbsent は、文に含めない文字列。ヘッダーの値そのものを入れないことを確かめる。
		wantAbsent string
	}{
		{name: "retry-after seconds are shown as seconds", header: http.Header{"Retry-After": {"60"}}, want: "wait 60 seconds before running reco again"},
		{name: "non-numeric retry-after is not echoed", header: http.Header{"Retry-After": {"abc"}}, want: fixed, wantAbsent: "abc"},
		{name: "signed retry-after is not read", header: http.Header{"Retry-After": {"+5"}}, want: fixed, wantAbsent: "5"},
		{name: "zero retry-after is not read", header: http.Header{"Retry-After": {"0"}}, want: fixed, wantAbsent: "0"},
		{name: "fractional retry-after is not read", header: http.Header{"Retry-After": {"1.5"}}, want: fixed, wantAbsent: "1.5"},
		{name: "two retry-after values are not read", header: http.Header{"Retry-After": {"30", "60"}}, want: fixed, wantAbsent: "30"},
		{name: "retry-after of eleven digits is not read", header: http.Header{"Retry-After": {"12345678901"}}, want: fixed, wantAbsent: "12345678901"},
		{
			name:   "exhausted limit with a reset time is shown as a UTC time",
			header: http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1797217445"}},
			want:   "wait until 2026-12-14T03:04:05Z before running reco again",
		},
		{
			name:   "non-numeric reset is not echoed",
			header: http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"soon"}},
			want:   fixed, wantAbsent: "soon",
		},
		{
			name:   "two reset values are not read",
			header: http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1797217445", "1797217446"}},
			want:   fixed, wantAbsent: "2026",
		},
		{
			name:   "reset with remaining above zero is not read",
			header: http.Header{"X-Ratelimit-Remaining": {"42"}, "X-Ratelimit-Reset": {"1797217445"}},
			want:   fixed, wantAbsent: "2026",
		},
		{
			name:   "retry-after wins over a readable reset",
			header: http.Header{"Retry-After": {"30"}, "X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1797217445"}},
			want:   "wait 30 seconds before running reco again", wantAbsent: "2026",
		},
		{
			name:   "unreadable retry-after falls back to a readable reset",
			header: http.Header{"Retry-After": {"abc"}, "X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1797217445"}},
			want:   "wait until 2026-12-14T03:04:05Z before running reco again", wantAbsent: "abc",
		},
		{name: "no headers is the fixed wait", header: nil, want: fixed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rateLimitWaitText(tc.header)
			if got != tc.want {
				t.Errorf("rateLimitWaitText() = %q, want %q", got, tc.want)
			}
			if tc.wantAbsent != "" && strings.Contains(got, tc.wantAbsent) {
				t.Errorf("rateLimitWaitText() = %q, must not contain %q", got, tc.wantAbsent)
			}
		})
	}
}

// TestWithNotFoundNextStep は、404 にだけ次にすることを添え、失敗の種類を変えないことを確かめる。
// 失敗の種類を足したときは、この表に足すまでテストが失敗する。
//
//trace:checks FR-003
func TestWithNotFoundNextStep(t *testing.T) {
	const nextStep = "check the name"
	withNextStep := map[error]bool{
		observation.ErrUnauthorized:         false,
		observation.ErrForbidden:            false,
		observation.ErrRateLimited:          false,
		observation.ErrNotFound:             true,
		observation.ErrUnprocessable:        false,
		observation.ErrConflict:             false,
		observation.ErrRedirect:             false,
		observation.ErrUnexpectedResponse:   false,
		observation.ErrCommunicationFailure: false,
		observation.ErrArchivedRepository:   false,
	}
	for _, kind := range observation.FailureKinds() {
		want, ok := withNextStep[kind]
		if !ok {
			t.Errorf("failure kind %v is not in the table of next steps", kind)
			continue
		}
		t.Run(kind.Error(), func(t *testing.T) {
			in := fmt.Errorf("fetch repository owner/repo: %w (HTTP 1)", kind)
			got := withNotFoundNextStep(in, nextStep)
			if !errors.Is(got, kind) {
				t.Errorf("errors.Is(%v, %v) = false, want the kind kept", got, kind)
			}
			if has := strings.HasSuffix(got.Error(), ": "+nextStep); has != want {
				t.Errorf("withNotFoundNextStep(%v) = %q, ends with the next step = %v, want %v", in, got, has, want)
			}
			if !want && got.Error() != in.Error() {
				t.Errorf("withNotFoundNextStep(%v) = %v, want the error returned as is", in, got)
			}
		})
	}
}
