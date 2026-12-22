package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/tmknom/reco/internal/invariant"
)

//trace:checks QR-002
func TestWriteErrorLine(t *testing.T) {
	first := invariant.Catch(func() { _ = invariant.Violated[string]("first") })
	second := invariant.Catch(func() { _ = invariant.Violated[string]("second") })
	cases := []struct {
		name string
		err  error
		want string
	}{
		{name: "error is written as one line", err: errors.New("load configuration ./reco.yaml: not found"), want: "Error: load configuration ./reco.yaml: not found\n"},
		{
			name: "joined internal errors stay in one line and all their stacks follow it as they are",
			err:  errors.Join(first, second),
			want: "Error: " + first.Error() + " | " + second.Error() + "\n" + invariant.Stacks(first)[0] + invariant.Stacks(second)[0],
		},
		{
			name: "only newlines between joined errors become separators",
			err:  fmt.Errorf("change a\nb: %w; retry\n", errors.Join(errors.New("c\nd"), fmt.Errorf("e: %w", errors.Join(errors.New("f"), errors.New("g"))))),
			want: `Error: change a\nb: c\nd | e: f | g; retry\n` + "\n",
		},
		{
			name: "wrapped error whose text is not shown does not drop the text",
			err:  &hiddenCauseError{cause: errors.New("hidden")},
			want: `Error: shown\ntext` + "\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			writeErrorLine(&out, tc.err)
			if out.String() != tc.want {
				t.Errorf("writeErrorLine() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// hiddenCauseError は、包む cause の文を自分の文に含めない error である。
type hiddenCauseError struct{ cause error }

func (e *hiddenCauseError) Error() string { return "shown\ntext" }

func (e *hiddenCauseError) Unwrap() error { return e.cause }

//trace:checks QR-002
func TestEscapeUnprintable(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "quotes and backslashes are kept", in: `create variable "A\n" in C:\repo 'x'`, want: `create variable "A\n" in C:\repo 'x'`},
		{name: "printable non-ASCII characters are kept", in: "設定 é 🚀", want: "設定 é 🚀"},
		{name: "control characters are escaped", in: "a\r\nError: b\t\x1b[31m\x00", want: `a\r\nError: b\t\x1b[31m\x00`},
		{name: "DEL and C1 control characters are escaped", in: "a\x7f\u009b31m", want: `a\x7f\u009b31m`},
		{name: "bidirectional, zero width, and line separator characters are escaped", in: "a\u202eb\u200bc\u2028d", want: `a\u202eb\u200bc\u2028d`},
		{name: "spaces other than the ASCII space are escaped", in: "a b\u00a0c\u3000d", want: `a b\u00a0c\u3000d`},
		{name: "private use and unassigned characters are escaped", in: "a\ue000b\u0378c", want: `a\ue000b\u0378c`},
		{name: "bytes invalid as UTF-8 are escaped one by one", in: "a\xff\xfeb", want: `a\xff\xfeb`},
		{name: "encoded replacement character is kept", in: "a\ufffdb", want: "a\ufffdb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeUnprintable(tc.in); got != tc.want {
				t.Errorf("escapeUnprintable(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
