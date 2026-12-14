package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/tmknom/reco/internal/invariant"
)

// gh の起動の上限は CLI 仕様の約束。
const (
	githubCLITimeout = 10 * time.Second
	// githubCLIOutputLimit は、トークンとして受け付ける stdout の最大のバイト数。
	githubCLIOutputLimit = 1024
	// githubCLIWaitDelay は、gh を止めたあと、gh から引き継いだ子プロセスが stdout を閉じるのを待つ時間。
	// 待たないと、gh が止まっても stdout を開いたままの子プロセスが終わるまで Wait が返らないため。
	githubCLIWaitDelay = time.Second
)

// githubCLIFailure は、GitHub CLI からトークンを得られなかった理由の分類。CLI 仕様が分類を約束し、文言は約束しない。
// ゼロ値は分類のどれでもない。
type githubCLIFailure int

const (
	githubCLINotFound githubCLIFailure = iota + 1
	// githubCLINotRun は、PATH から見つけた gh がカレントディレクトリに由来するため、起動しなかったことを表す。
	githubCLINotRun
	githubCLIFailed
	githubCLIUnresponsive
	githubCLIInvalidOutput
)

// githubCLIError は、GitHub CLI からトークンを得られなかった error で、分類と次にすることを文言に持つ。
type githubCLIError struct {
	failure githubCLIFailure
	message string
	// err は、gh を起動できなかった原因。
	err error
}

// newGitHubCLIError は、分類 failure の error を、分類の文に補足 detail と次にすることを続けた文言で作る。detail に gh の出力を含めない。
// 文言を Error ではなくここで作るのは、定義にない分類で止まる処理を、fmt が Error の中の停止として拾って文言に埋めないため。
func newGitHubCLIError(failure githubCLIFailure, detail string, err error) *githubCLIError {
	statement, nextStep := githubCLIText(failure)
	if detail != "" {
		statement += " (" + detail + ")"
	}
	return &githubCLIError{failure: failure, message: statement + "; " + nextStep, err: err}
}

func (e *githubCLIError) Error() string {
	return e.message
}

func (e *githubCLIError) Unwrap() error {
	return e.err
}

// githubCLI は、テストが時間切れを待たずに確かめられるよう、上限の時間をフィールドで持つ。
type githubCLI struct {
	timeout time.Duration
}

// token は、gh の出力をエラーにも含めない。出力はトークンを含み得るため。
func (g githubCLI) token(ctx context.Context) (string, error) {
	path, err := exec.LookPath("gh")
	if errors.Is(err, exec.ErrDot) {
		return "", newGitHubCLIError(githubCLINotRun, "", nil)
	}
	if err != nil {
		return "", newGitHubCLIError(githubCLINotFound, "", nil)
	}
	// GODEBUG=execerrdot=0 では LookPath が相対パスを ErrDot なしで返すため、パスの形でも確かめる
	if !filepath.IsAbs(path) {
		return "", newGitHubCLIError(githubCLINotRun, "", nil)
	}

	runCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	stdout := &cappedBuffer{limit: githubCLIOutputLimit}
	c := exec.CommandContext(runCtx, path, "auth", "token", "--hostname", "github.com") //nolint:gosec // path は PATH から解決した絶対パスで、引数は固定のため、外部入力を組み込まない
	// 子プロセスは reco の環境変数を引き継ぐ。gh を探す LookPath もプロセスの PATH を読むため、Environment の Getenv ではなく
	// プロセスの環境変数に揃える。同じ名前の変数が重なると後ろの値が使われるため、利用者の GH_PROMPT_DISABLED によらず有効にできる
	c.Env = append(c.Environ(), "GH_PROMPT_DISABLED=1")
	// Stdin と Stderr は nil のままにし、os.DevNull につなぐ。標準入力をつながず、stderr を reco の出力に流さないため
	c.Stdout = stdout
	c.WaitDelay = githubCLIWaitDelay
	runErr := c.Run()
	// gh が成功して終わったなら、gh が起こしたプロセスが stdout を開いたままでも（ErrWaitDelay）、
	// 期限の直後に Wait が返っても、得た出力を使う
	if runErr == nil || errors.Is(runErr, exec.ErrWaitDelay) && c.ProcessState.Success() {
		return parseGitHubCLIToken(stdout.Bytes())
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("gh auth token interrupted: %w", err)
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return "", newGitHubCLIError(githubCLIUnresponsive, g.timeout.String(), nil)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](runErr); ok {
		return "", newGitHubCLIError(githubCLIFailed, fmt.Sprintf("exit status %d", exitErr.ExitCode()), nil)
	}
	// 起動の失敗の理由はパスを含むだけで、gh の出力を含まない
	return "", newGitHubCLIError(githubCLIFailed, runErr.Error(), runErr)
}

// parseGitHubCLIToken は、gh auth token の stdout を CLI 仕様の形と照らし、トークンを返す。
// 空白と制御文字を拒むのは、トークンを認証ヘッダーへ入れる前に、gh 以外の出力が混ざった値を使わないため。
func parseGitHubCLIToken(output []byte) (string, error) {
	if len(output) > githubCLIOutputLimit {
		return "", newGitHubCLIError(githubCLIInvalidOutput, "", nil)
	}
	line, found := bytes.CutSuffix(output, []byte("\r\n"))
	if !found {
		line, _ = bytes.CutSuffix(output, []byte("\n"))
	}
	if len(line) == 0 {
		return "", newGitHubCLIError(githubCLIInvalidOutput, "", nil)
	}
	for _, b := range line {
		if b < '!' || b > '~' {
			return "", newGitHubCLIError(githubCLIInvalidOutput, "", nil)
		}
	}
	return string(line), nil
}

// githubCLIText は、分類 failure の文と次にすることを返す。
// 次にすることは、利用者がトークンを用意するために試すことを示す。原因は断定せず、可能性として示す。
func githubCLIText(failure githubCLIFailure) (statement, nextStep string) {
	switch failure {
	case githubCLINotFound:
		return "gh not found in PATH", "install gh and log in with gh auth login, or set GH_TOKEN"
	case githubCLINotRun:
		return "gh found relative to the current directory was not run", "remove the current directory from PATH, or install gh in a directory in PATH and log in with gh auth login, or set GH_TOKEN"
	case githubCLIFailed:
		return "gh auth token failed", "run gh auth status --hostname github.com to check the login, or set GH_TOKEN"
	case githubCLIUnresponsive:
		return "gh did not respond in time", "gh may be waiting for permission to use the keychain; allow it and run again, or set GH_TOKEN"
	case githubCLIInvalidOutput:
		return "gh output is not a token", "another command named gh may come first in PATH; check which gh runs, or set GH_TOKEN"
	}
	return invariant.UnhandledCase[string](failure), ""
}

// cappedBuffer は、limit を 1 バイト超えるまでを保持し、残りを捨てる。
// 捨てても書き込みを成功として返すのは、gh を書き込みで止めずに終わらせ、上限を超えたことを長さで判定するため。
type cappedBuffer struct {
	limit int
	buf   bytes.Buffer
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.limit + 1 - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (b *cappedBuffer) Bytes() []byte {
	return b.buf.Bytes()
}
