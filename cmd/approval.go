package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tmknom/reco/internal/apply"
	"github.com/tmknom/reco/internal/approval"
)

// approvalPrompt は、変更計画を提示したあとに書く承認プロンプト。
const approvalPrompt = "Apply these changes? [y/N]: "

// autoApprovalNotice は、自動承認で、承認プロンプトの代わりに書く通知。
const autoApprovalNotice = "Changes automatically approved (--auto-approve).\n"

// requestApproval は、利用者に対話承認を求め、承認されたときだけ nil を返す。
func requestApproval(ctx context.Context, in io.Reader, interactive bool, prompt io.Writer) error {
	if !interactive {
		return &apply.NotApprovedError{Reason: approval.TerminalUnavailable, Err: errors.New("approval not available: standard input is not a terminal; run reco apply in a terminal, or pass --auto-approve to approve the plan without a prompt")}
	}
	if _, err := io.WriteString(prompt, approvalPrompt); err != nil {
		return &apply.PresentationError{Err: fmt.Errorf("write approval prompt: %w", err)}
	}
	line, err := readApprovalLine(ctx, in)
	if err != nil {
		// 改行を入力せずに終わったプロンプトの行を閉じ、続く出力をプロンプトと同じ行に並べない。
		// 行を閉じられなくても承認しない結果は変わらないため、書き込みの失敗は捨てる
		_, _ = io.WriteString(prompt, "\n")
		return err
	}
	if !isApproval(line) {
		return &apply.NotApprovedError{Reason: approval.Declined, Err: errors.New("approval declined")}
	}
	return nil
}

type readResult struct {
	line string
	err  error
}

// readApprovalLine は、in の先頭 1 行を行末の LF を除いて返す。改行で終わらない入力は EOF として扱う。
// 読み取る量は bufio.Reader の既定のバッファの大きさまでで、それを超える行は bufio.ErrBufferFull で拒否する。
// io.Reader の Read は ctx で止められないため、読み取りを goroutine で行い、ctx の中断を待たずに返す。
// 中断で返したあとも goroutine は Read が返るまで残るが、その後すぐにプロセスが終わるため終了を待たない。
// 承認が得られない形は、select が選んだ枝で決める。読み取りと中断が同時に起きたときに、ctx から読み分けると枝と食い違うため。
func readApprovalLine(ctx context.Context, in io.Reader) (string, error) {
	result := make(chan readResult, 1)
	go func() {
		line, err := bufio.NewReader(in).ReadSlice('\n')
		result <- readResult{line: string(line), err: err}
	}()
	select {
	case <-ctx.Done():
		return "", &apply.NotApprovedError{Reason: approval.Interrupted, Err: fmt.Errorf("wait for approval: %w", ctx.Err())}
	case r := <-result:
		if r.err != nil {
			return "", &apply.NotApprovedError{Reason: approval.Declined, Err: fmt.Errorf("read approval: %w", r.err)}
		}
		return strings.TrimSuffix(r.line, "\n"), nil
	}
}

// isApproval は、行末の改行を除いた入力の行が承認を表すかを判定する。
// 誤って承認するよりも承認を取りこぼすほうを選び、表記の揺れを同一視しない。
func isApproval(line string) bool {
	return line == "y" || line == "yes"
}

// approveAutomatically は、自動承認の通知を書き、書き終えたときだけ nil を返す。
// 中断を受けたあとに書くと、成立しない承認を利用者に伝えることになるため、先に中断を確かめる。
func approveAutomatically(ctx context.Context, notice io.Writer) error {
	if err := ctx.Err(); err != nil {
		return &apply.NotApprovedError{Reason: approval.Interrupted, Err: fmt.Errorf("auto-approval: %w", err)}
	}
	if _, err := io.WriteString(notice, autoApprovalNotice); err != nil {
		return &apply.PresentationError{Err: fmt.Errorf("write auto-approval notice: %w", err)}
	}
	return nil
}
