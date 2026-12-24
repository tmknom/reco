//go:build unix

// 偽の gh を sh のスクリプトで作るため、Unix でだけ実行する。

package cmd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/githubtest"
)

// TestGitHubCLIToken_Invocation は、gh を固定の引数で、プロンプトを止め、標準入力をつながずに起動することを確かめる。
//
//trace:checks FR-003
func TestGitHubCLIToken_Invocation(t *testing.T) {
	// gh は HOME や GH_CONFIG_DIR から資格情報を読むため、reco の環境変数を引き継ぐことを目印の変数で確かめる
	t.Setenv("RECO_TEST_INHERITED", "inherited")
	dir := installFakeGitHubCLI(t, `printf '%s' "$*" > "$0.args"
printf '%s' "$GH_PROMPT_DISABLED" > "$0.prompt"
printf '%s' "$RECO_TEST_INHERITED" > "$0.env"
if read -r line; then printf 'connected' > "$0.stdin"; else printf 'eof' > "$0.stdin"; fi
printf 'token\n'
`)
	// reco の標準入力に入力がある状態にし、gh へ標準入力をつなぐ誤りを検出する
	stdin, err := os.Create(filepath.Join(t.TempDir(), "stdin"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.WriteString("y\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	// gh は Environment を経ずにプロセスの標準入力を引き継ぎ得るため、プロセスの標準入力を差し替えて確かめる
	original := os.Stdin //nolint:forbidigo // 上のとおり
	os.Stdin = stdin     //nolint:forbidigo,reassign // 上のとおり
	t.Cleanup(func() {
		os.Stdin = original //nolint:forbidigo,reassign // 上のとおり
		_ = stdin.Close()   // テストの一時ファイルで、閉じる失敗は検証の結果に影響しない
	})

	got, err := githubCLI{timeout: time.Minute}.token(t.Context())
	if err != nil {
		t.Fatalf("token() error = %v", err)
	}
	if got != "token" {
		t.Errorf("token() = %q, want %q", got, "token")
	}
	for file, want := range map[string]string{
		"gh.args":   "auth token --hostname github.com",
		"gh.prompt": "1",
		"gh.env":    "inherited",
		"gh.stdin":  "eof",
	} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if string(b) != want {
			t.Errorf("got %s %q, want %q", file, b, want)
		}
	}
}

//trace:checks FR-003
func TestGitHubCLIToken_Failure(t *testing.T) {
	cases := []struct {
		name string
		// setup は、PATH と作業ディレクトリを整え、gh の置かれた状態を作る。
		setup   func(t *testing.T)
		timeout time.Duration
		want    githubCLIFailure
	}{
		{
			name:  "gh not in PATH is githubCLINotFound",
			setup: func(t *testing.T) { t.Setenv("PATH", t.TempDir()) },
			want:  githubCLINotFound,
		},
		{
			name:  "gh found through a relative PATH entry is githubCLINotRun",
			setup: installFakeGitHubCLIInCurrentDirectory,
			want:  githubCLINotRun,
		},
		{
			// GODEBUG=execerrdot=0 は exec.LookPath に exec.ErrDot を返させないため、パスの形でも確かめる必要がある
			name: "gh found through a relative PATH entry with execerrdot=0 is githubCLINotRun",
			setup: func(t *testing.T) {
				installFakeGitHubCLIInCurrentDirectory(t)
				t.Setenv("GODEBUG", "execerrdot=0")
			},
			want: githubCLINotRun,
		},
		{
			name:  "nonzero exit is githubCLIFailed",
			setup: func(t *testing.T) { installFakeGitHubCLI(t, "printf 'token\\n'\nexit 1\n") },
			want:  githubCLIFailed,
		},
		{
			name: "gh that cannot be started is githubCLIFailed",
			setup: func(t *testing.T) {
				dir := t.TempDir()
				// 実行の許可はあるが、実行ファイルの形式でも #! のスクリプトでもないため、起動に失敗する
				if err := os.WriteFile(filepath.Join(dir, "gh"), []byte{0x00, 0x01, 0x02, 0x03}, 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", dir)
			},
			want: githubCLIFailed,
		},
		{
			name:    "gh running beyond the timeout is githubCLIUnresponsive",
			setup:   func(t *testing.T) { installFakeGitHubCLI(t, "exec /bin/sleep 30\n") },
			timeout: 100 * time.Millisecond,
			want:    githubCLIUnresponsive,
		},
		{
			// パイプの容量を超える出力でも、gh が書き込みで止まらずに終わることも確かめる
			name: "output beyond the limit is githubCLIInvalidOutput",
			setup: func(t *testing.T) {
				installFakeGitHubCLI(t, "i=0\nwhile [ $i -lt 2000 ]; do printf '0123456789012345678901234567890123456789'; i=$((i+1)); done\n")
			},
			want: githubCLIInvalidOutput,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			timeout := tc.timeout
			if timeout == 0 {
				timeout = time.Minute
			}
			got, err := githubCLI{timeout: timeout}.token(t.Context())
			cliErr, ok := errors.AsType[*githubCLIError](err)
			if !ok || cliErr.failure != tc.want {
				t.Errorf("token() = %q, %v, want a *githubCLIError of failure %v", got, err, tc.want)
			}
		})
	}
}

// 起動できない gh の error は、起動の失敗を包み、原因を errors.Is で調べられる。
//
//trace:checks FR-003
func TestGitHubCLIToken_StartFailureWrapsCause(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte{0x00, 0x01, 0x02, 0x03}, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	_, err := githubCLI{timeout: time.Minute}.token(t.Context())
	if _, ok := errors.AsType[*fs.PathError](err); !ok {
		t.Errorf("token() error = %v, want it to wrap the cause of the failed start", err)
	}
}

// 分類の文は何が起きたかを、次にすることは利用者が試すことを示し、分類ごとに内容が異なる。
//
//trace:checks FR-003
func TestGitHubCLIText(t *testing.T) {
	cases := []struct {
		failure       githubCLIFailure
		wantStatement string
		wantNextStep  []string
	}{
		{failure: githubCLINotFound, wantStatement: "gh not found in PATH", wantNextStep: []string{"gh auth login", "GH_TOKEN"}},
		{failure: githubCLINotRun, wantStatement: "gh found relative to the current directory was not run", wantNextStep: []string{"PATH", "GH_TOKEN"}},
		{failure: githubCLIFailed, wantStatement: "gh auth token failed", wantNextStep: []string{"gh auth status --hostname github.com", "GH_TOKEN"}},
		{failure: githubCLIUnresponsive, wantStatement: "gh did not respond in time", wantNextStep: []string{"keychain", "GH_TOKEN"}},
		{failure: githubCLIInvalidOutput, wantStatement: "gh output is not a token", wantNextStep: []string{"PATH", "GH_TOKEN"}},
	}
	for _, tc := range cases {
		t.Run(tc.wantStatement, func(t *testing.T) {
			statement, nextStep := githubCLIText(tc.failure)
			if statement != tc.wantStatement {
				t.Errorf("got statement %q, want %q", statement, tc.wantStatement)
			}
			for _, want := range tc.wantNextStep {
				if !strings.Contains(nextStep, want) {
					t.Errorf("got next step %q, want it to contain %q", nextStep, want)
				}
			}
		})
	}
}

//trace:checks FR-003
func TestNewGitHubCLIError(t *testing.T) {
	statement, nextStep := githubCLIText(githubCLIFailed)
	cases := []struct {
		name   string
		detail string
		want   string
	}{
		{name: "detail follows the statement in parentheses", detail: "exit status 1", want: statement + " (exit status 1); " + nextStep},
		{name: "no detail leaves the statement as is", want: statement + "; " + nextStep},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cause := errors.New("start failure")
			err := newGitHubCLIError(githubCLIFailed, tc.detail, cause)
			if err.Error() != tc.want {
				t.Errorf("Error() = %q, want %q", err.Error(), tc.want)
			}
			if err.failure != githubCLIFailed || !errors.Is(err, cause) {
				t.Errorf("got %+v, want the failure githubCLIFailed wrapping %v", err, cause)
			}
		})
	}
}

// 定義にない分類は、Error の呼び出しではなく error を作る時点で止まる。Error の中で止まると fmt が拾い、文言に埋めるため。
func TestNewGitHubCLIError_UndefinedFailurePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("newGitHubCLIError() did not panic")
		}
	}()
	_ = newGitHubCLIError(0, "", nil)
}

//trace:checks FR-003
func TestParseGitHubCLIToken(t *testing.T) {
	cases := []struct {
		name    string
		output  string
		want    string
		wantErr bool
	}{
		{name: "token with LF", output: "gho_abc123\n", want: "gho_abc123"},
		{name: "token with CRLF", output: "gho_abc123\r\n", want: "gho_abc123"},
		{name: "token without a line ending", output: "gho_abc123", want: "gho_abc123"},
		{name: "output at the limit", output: strings.Repeat("a", githubCLIOutputLimit-1) + "\n", want: strings.Repeat("a", githubCLIOutputLimit-1)},
		{name: "empty output is rejected", output: "", wantErr: true},
		{name: "line ending only is rejected", output: "\n", wantErr: true},
		{name: "two line endings are rejected", output: "gho_abc123\n\n", wantErr: true},
		{name: "multiple lines are rejected", output: "gho_abc123\nother\n", wantErr: true},
		{name: "space is rejected", output: "gho abc123\n", wantErr: true},
		{name: "CR inside is rejected", output: "gho\rabc123\n", wantErr: true},
		{name: "DEL is rejected", output: "gho\x7fabc123\n", wantErr: true},
		{name: "non-ASCII is rejected", output: "gho_abcé\n", wantErr: true},
		{name: "output beyond the limit is rejected", output: strings.Repeat("a", githubCLIOutputLimit) + "\n", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseGitHubCLIToken([]byte(tc.output))
			if tc.wantErr {
				if cliErr, ok := errors.AsType[*githubCLIError](err); !ok || cliErr.failure != githubCLIInvalidOutput {
					t.Errorf("parseGitHubCLIToken() = %q, %v, want githubCLIInvalidOutput", got, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseGitHubCLIToken() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("parseGitHubCLIToken() = %q, want %q", got, tc.want)
			}
		})
	}
}

// gh が成功して終わったあと、gh が起こしたプロセスが stdout を開いたままでも、得たトークンを使う。
//
//trace:checks FR-003
func TestGitHubCLIToken_ChildHoldsStdout(t *testing.T) {
	// 残るプロセスを短くするため、githubCLIWaitDelay をわずかに超える時間だけ stdout を開いたままにする
	installFakeGitHubCLI(t, "printf 'token\\n'\n/bin/sleep 3 &\n")
	got, err := githubCLI{timeout: time.Minute}.token(t.Context())
	if err != nil {
		t.Fatalf("token() error = %v", err)
	}
	if got != "token" {
		t.Errorf("token() = %q, want %q", got, "token")
	}
}

// 時間切れで gh を止めたあと、gh が起こしたプロセスが stdout を開いたままでも、その終了を待ち続けない。
//
//trace:checks FR-003
func TestGitHubCLIToken_TimeoutWithChildHoldingStdout(t *testing.T) {
	installFakeGitHubCLI(t, "/bin/sleep 10 &\n/bin/sleep 10\n")

	start := time.Now()
	// 短すぎる上限では、スクリプトが残るプロセスを起こす前に止まり、確かめたい状態にならない
	_, err := githubCLI{timeout: time.Second}.token(t.Context())
	if cliErr, ok := errors.AsType[*githubCLIError](err); !ok || cliErr.failure != githubCLIUnresponsive {
		t.Errorf("token() error = %v, want githubCLIUnresponsive", err)
	}
	// 待った時間を示し、利用者が上限を読めるようにする
	if !strings.Contains(err.Error(), "(1s)") {
		t.Errorf("token() error = %v, want it to show the time limit", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("token() returned after %v, want it not to wait for the process holding stdout", elapsed)
	}
}

// reco の実行の中断で gh を止め、終了を待ち続けない。中断は時間切れと区別する。
func TestGitHubCLIToken_Interrupted(t *testing.T) {
	installFakeGitHubCLI(t, "exec /bin/sleep 30\n")
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	_, err := githubCLI{timeout: time.Minute}.token(ctx)
	if _, isCLIError := errors.AsType[*githubCLIError](err); !errors.Is(err, context.Canceled) || isCLIError {
		t.Errorf("token() error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("token() returned after %v, want it to stop gh at the interruption", elapsed)
	}
}

// gh の出力は、成功しても失敗しても、reco の stdout、stderr、プロセスの標準出力と標準エラー出力のどこにも出さない。
// 本番の依存を使い、gh の起動からトークンの選択と GitHub への要求までを通して確かめる。
//
//trace:checks QR-001
func TestExecute_DoesNotShowGitHubCLIOutput(t *testing.T) {
	const marker = "marker-token-from-gh"
	cases := []struct {
		name     string
		script   string
		wantCode int
	}{
		{name: "success", script: "printf '" + marker + "\\n'\nprintf '" + marker + "' >&2\n", wantCode: 0},
		{name: "nonzero exit", script: "printf '" + marker + "\\n'\nprintf '" + marker + "' >&2\nexit 1\n", wantCode: 1},
		{name: "invalid output", script: "printf '" + marker + "\\n" + marker + "\\n'\nprintf '" + marker + "' >&2\n", wantCode: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name+" keeps the output of gh hidden", func(t *testing.T) {
			installFakeGitHubCLI(t, tc.script)
			processStdout, processStderr := redirectProcessOutput(t)
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
			deps := testDependencies(opts)
			deps.githubCLIToken = productionDependencies().githubCLIToken

			code, stdout, stderr := runExecuteWith(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(nil)}, deps, "plan")
			if code != tc.wantCode {
				t.Errorf("got exit code %d, want %d (stderr %q)", code, tc.wantCode, stderr)
			}
			for name, output := range map[string]string{"stdout": stdout, "stderr": stderr, "process stdout": processStdout(), "process stderr": processStderr()} {
				if strings.Contains(output, marker) {
					t.Errorf("got %s containing the output of gh: %q", name, output)
				}
			}
			if tc.wantCode == 0 {
				if got := server.Requests(); len(got) == 0 || !strings.Contains(got[0].Authorization, marker) {
					t.Errorf("got requests %+v, want them authenticated with the token from gh", got)
				}
			}
		})
	}
}

// installFakeGitHubCLI は、script を本体とする gh を一時ディレクトリに置き、そのディレクトリだけを PATH にする。
// スクリプトは PATH のコマンドを使えないため、sh の組み込みのコマンドか絶対パスで書く。
// 置いた gh は呼び出したテストが起動するため、-short では呼び出したテストを飛ばす。
func installFakeGitHubCLI(t *testing.T, script string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping in short mode: starts the fake gh")
	}
	dir := t.TempDir()
	writeFakeGitHubCLI(t, dir, script)
	t.Setenv("PATH", dir)
	return dir
}

// installFakeGitHubCLIInCurrentDirectory は、gh を作業ディレクトリに置き、PATH を相対パスの "." だけにする。
func installFakeGitHubCLIInCurrentDirectory(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeFakeGitHubCLI(t, dir, "printf 'token\\n'\n")
	t.Chdir(dir)
	t.Setenv("PATH", ".")
}

func writeFakeGitHubCLI(t *testing.T, dir, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// redirectProcessOutput は、テストのあいだ os.Stdout と os.Stderr をファイルに差し替え、書かれた内容を返す関数を返す。
// gh の出力をプロセスの標準出力へ直接つなぐ誤りは、Environment の Stdout と Stderr を見ても検出できないため。
func redirectProcessOutput(t *testing.T) (stdout, stderr func() string) {
	t.Helper()
	return redirectFile(t, &os.Stdout), redirectFile(t, &os.Stderr) //nolint:forbidigo // 上のとおり
}

func redirectFile(t *testing.T, target **os.File) func() string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}
	original := *target
	*target = f
	t.Cleanup(func() {
		*target = original
		_ = f.Close() // テストの一時ファイルで、閉じる失敗は検証の結果に影響しない
	})
	return func() string {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}
