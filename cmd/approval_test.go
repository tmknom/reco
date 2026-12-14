package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/apply"
	"github.com/tmknom/reco/internal/approval"
)

//trace:checks INV-003
func TestIsApproval(t *testing.T) {
	cases := []struct {
		name string
		line string
		want bool
	}{
		{name: "y is approval", line: "y", want: true},
		{name: "yes is approval", line: "yes", want: true},
		{name: "empty line is not approval", line: "", want: false},
		{name: "upper case Y is not approval", line: "Y", want: false},
		{name: "leading space is not approval", line: " y", want: false},
		{name: "yes followed by other words is not approval", line: "yes please", want: false},
		{name: "trailing CR is not approval", line: "y\r", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isApproval(tc.line); got != tc.want {
				t.Errorf("isApproval(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}

//trace:checks FR-009 INV-003
func TestRequestApproval_NotTerminal(t *testing.T) {
	var prompt bytes.Buffer
	err := requestApproval(context.Background(), unreadableReader{t}, false, &prompt)
	if err == nil {
		t.Error("got nil, want an error")
	}
	if prompt.Len() != 0 {
		t.Errorf("got prompt %q, want nothing written", prompt.String())
	}
}

//trace:checks INV-003
func TestRequestApproval_PromptWriteFailure(t *testing.T) {
	writeFailure := errors.New("write failure")
	err := requestApproval(context.Background(), unreadableReader{t}, true, failingWriter{err: writeFailure})
	if !errors.Is(err, writeFailure) {
		t.Errorf("got error %v, want %v", err, writeFailure)
	}
}

// failingReader は、data を返したあとに err を返す標準入力。
type failingReader struct {
	data string
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.data == "" {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

//trace:checks FR-009 INV-003
func TestRequestApproval_Terminal(t *testing.T) {
	readFailure := errors.New("read failure")
	cases := []struct {
		name         string
		in           io.Reader
		wantApproved bool
		// wantErrIs は、拒否のときに error がたどれるべき原因。nil なら原因を問わない。
		wantErrIs  error
		wantPrompt string
	}{
		{name: "y line approves and writes only the prompt", in: strings.NewReader("y\n"), wantApproved: true, wantPrompt: approvalPrompt},
		{name: "n line is declined", in: strings.NewReader("n\n"), wantPrompt: approvalPrompt},
		{name: "y without a newline is declined as EOF and ends the prompt line", in: strings.NewReader("y"), wantErrIs: io.EOF, wantPrompt: approvalPrompt + "\n"},
		{name: "read failure is declined and ends the prompt line", in: &failingReader{data: "y", err: readFailure}, wantErrIs: readFailure, wantPrompt: approvalPrompt + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var prompt bytes.Buffer
			err := requestApproval(context.Background(), tc.in, true, &prompt)
			if tc.wantApproved && err != nil {
				t.Errorf("got error %v, want nil", err)
			}
			if !tc.wantApproved && err == nil {
				t.Error("got nil, want an error")
			}
			if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
				t.Errorf("got error %v, want %v", err, tc.wantErrIs)
			}
			if prompt.String() != tc.wantPrompt {
				t.Errorf("got prompt %q, want %q", prompt.String(), tc.wantPrompt)
			}
		})
	}
}

// endlessReader は、改行を含まない入力を際限なく返し、読ませた量を数える標準入力。
type endlessReader struct{ read int }

func (r *endlessReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'y'
	}
	r.read += len(p)
	return len(p), nil
}

//trace:checks INV-003
func TestRequestApproval_LineWithoutNewlineIsBounded(t *testing.T) {
	in := &endlessReader{}
	err := requestApproval(context.Background(), in, true, io.Discard)
	if err == nil {
		t.Error("got nil, want an error")
	}
	if in.read > 1<<20 {
		t.Errorf("read %d bytes, want at most 1 MiB", in.read)
	}
}

//trace:checks INV-003
func TestRequestApproval_CanceledWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })

	var prompt bytes.Buffer
	err := requestApproval(ctx, blockingReader{cancel: cancel, done: done}, true, &prompt)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
	if prompt.String() != approvalPrompt+"\n" {
		t.Errorf("got prompt %q, want the prompt line ended", prompt.String())
	}
}

// TestApprovalError_NotApprovedReason は、承認が得られなかった error だけが承認が得られない形を伴い、提示の失敗は伴わないことを確かめる。
//
//trace:checks INV-003
func TestApprovalError_NotApprovedReason(t *testing.T) {
	writeFailure := errors.New("write failure")
	cases := []struct {
		name    string
		approve func(t *testing.T) error
		// wantNotApproved は、承認が得られなかった error として形を伴うか。
		wantNotApproved bool
		wantReason      approval.NotApprovedReason
		// wantErr は文言、wantErrIs はたどれるべき原因。空か nil なら問わない。
		wantErr   string
		wantErrIs error
		// wantPresentation は、承認を求める前の提示の失敗として *apply.PresentationError を伴うか。
		wantPresentation bool
	}{
		{
			name: "not a terminal is terminal unavailable",
			approve: func(t *testing.T) error {
				return requestApproval(context.Background(), unreadableReader{t}, false, io.Discard)
			},
			wantNotApproved: true, wantReason: approval.TerminalUnavailable, wantErr: "approval not available: standard input is not a terminal; run reco apply in a terminal, or pass --auto-approve to approve the plan without a prompt",
		},
		{
			name: "n line is declined",
			approve: func(*testing.T) error {
				return requestApproval(context.Background(), strings.NewReader("n\n"), true, io.Discard)
			},
			wantNotApproved: true, wantReason: approval.Declined, wantErr: "approval declined",
		},
		{
			name: "y without a newline is declined as EOF",
			approve: func(*testing.T) error {
				return requestApproval(context.Background(), strings.NewReader("y"), true, io.Discard)
			},
			wantNotApproved: true, wantReason: approval.Declined, wantErrIs: io.EOF,
		},
		{
			name: "interruption while waiting for approval is interrupted",
			approve: func(t *testing.T) error {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan struct{})
				t.Cleanup(func() { close(done) })
				return requestApproval(ctx, blockingReader{cancel: cancel, done: done}, true, io.Discard)
			},
			wantNotApproved: true, wantReason: approval.Interrupted, wantErrIs: context.Canceled,
		},
		{
			name: "approval prompt write failure is a presentation failure",
			approve: func(t *testing.T) error {
				return requestApproval(context.Background(), unreadableReader{t}, true, failingWriter{err: writeFailure})
			},
			wantErrIs: writeFailure, wantPresentation: true,
		},
		{
			name: "interruption before the auto-approval notice is interrupted",
			approve: func(*testing.T) error {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return approveAutomatically(ctx, io.Discard)
			},
			wantNotApproved: true, wantReason: approval.Interrupted, wantErr: "auto-approval: context canceled",
		},
		{
			name: "auto-approval notice write failure is a presentation failure",
			approve: func(*testing.T) error {
				return approveAutomatically(context.Background(), failingWriter{err: writeFailure})
			},
			wantErrIs: writeFailure, wantPresentation: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.approve(t)

			var notApproved *apply.NotApprovedError
			if got := errors.As(err, &notApproved); got != tc.wantNotApproved {
				t.Fatalf("errors.As(%v, *apply.NotApprovedError) = %v, want %v", err, got, tc.wantNotApproved)
			}
			if tc.wantNotApproved && notApproved.Reason != tc.wantReason {
				t.Errorf("got reason %v, want %v", notApproved.Reason, tc.wantReason)
			}
			if tc.wantErr != "" && err.Error() != tc.wantErr {
				t.Errorf("got error %q, want %q", err.Error(), tc.wantErr)
			}
			if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
				t.Errorf("got error %v, want %v", err, tc.wantErrIs)
			}
			if _, got := errors.AsType[*apply.PresentationError](err); got != tc.wantPresentation {
				t.Errorf("errors.AsType(%v, *apply.PresentationError) = %v, want %v", err, got, tc.wantPresentation)
			}
		})
	}
}

//trace:checks FR-009
func TestApproveAutomatically_WritesNotice(t *testing.T) {
	var notice bytes.Buffer
	if err := approveAutomatically(context.Background(), &notice); err != nil {
		t.Errorf("got error %v, want nil", err)
	}
	if notice.String() != autoApprovalNotice {
		t.Errorf("got notice %q, want %q", notice.String(), autoApprovalNotice)
	}
}

//trace:checks INV-003
func TestApproveAutomatically_NoticeWriteFailureIsNotApproval(t *testing.T) {
	writeFailure := errors.New("write failure")
	if err := approveAutomatically(context.Background(), failingWriter{err: writeFailure}); !errors.Is(err, writeFailure) {
		t.Errorf("got error %v, want %v", err, writeFailure)
	}
}

//trace:checks FR-009 INV-003
func TestApproveAutomatically_CanceledBeforeNoticeWritesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var notice bytes.Buffer
	if err := approveAutomatically(ctx, &notice); !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
	if notice.Len() != 0 {
		t.Errorf("got notice %q, want nothing written", notice.String())
	}
}
