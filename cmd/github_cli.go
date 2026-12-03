package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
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

// GitHub CLI からトークンを得られなかった理由の分類。CLI 仕様が分類を約束し、文言は約束しない。
var (
	errGitHubCLINotFound           = errors.New("gh not found in PATH")
	errGitHubCLIInCurrentDirectory = errors.New("gh found relative to the current directory was not run")
	errGitHubCLIFailed             = errors.New("gh auth token failed")
	errGitHubCLITimeout            = errors.New("gh did not respond in time")
	errGitHubCLIInvalidOutput      = errors.New("gh output is not a token")
)

// githubCLI は、テストが時間切れを待たずに確かめられるよう、上限の時間をフィールドで持つ。
type githubCLI struct {
	timeout time.Duration
}

// token は、gh の出力をエラーにも含めない。出力はトークンを含み得るため。
func (g githubCLI) token(ctx context.Context) (string, error) {
	path, err := exec.LookPath("gh")
	if errors.Is(err, exec.ErrDot) {
		return "", errGitHubCLIInCurrentDirectory
	}
	if err != nil {
		return "", errGitHubCLINotFound
	}
	// GODEBUG=execerrdot=0 では LookPath が相対パスを ErrDot なしで返すため、パスの形でも確かめる
	if !filepath.IsAbs(path) {
		return "", errGitHubCLIInCurrentDirectory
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
		return "", fmt.Errorf("%w (%v)", errGitHubCLITimeout, g.timeout)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](runErr); ok {
		return "", fmt.Errorf("%w (exit status %d)", errGitHubCLIFailed, exitErr.ExitCode())
	}
	// 起動の失敗の理由はパスを含むだけで、gh の出力を含まない
	return "", fmt.Errorf("%w: %w", errGitHubCLIFailed, runErr)
}

// parseGitHubCLIToken は、gh auth token の stdout を CLI 仕様の形と照らし、トークンを返す。
// 空白と制御文字を拒むのは、トークンを認証ヘッダーへ入れる前に、gh 以外の出力が混ざった値を使わないため。
func parseGitHubCLIToken(output []byte) (string, error) {
	if len(output) > githubCLIOutputLimit {
		return "", errGitHubCLIInvalidOutput
	}
	line, found := bytes.CutSuffix(output, []byte("\r\n"))
	if !found {
		line, _ = bytes.CutSuffix(output, []byte("\n"))
	}
	if len(line) == 0 {
		return "", errGitHubCLIInvalidOutput
	}
	for _, b := range line {
		if b < '!' || b > '~' {
			return "", errGitHubCLIInvalidOutput
		}
	}
	return string(line), nil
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
