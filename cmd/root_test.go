package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
)

func TestExecute_Success(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		stdout string
	}{
		{name: "no arguments shows help on stdout", args: nil, stdout: "Usage:"},
		{name: "--help shows help on stdout", args: []string{"--help"}, stdout: "Usage:"},
		{name: "-h shows help on stdout", args: []string{"-h"}, stdout: "Usage:"},
		// 既定のログレベルは、エラーの1行のほかに出すログがない実行の出力を変えないため、help の既定値で確かめる
		{name: "--help shows the default log level error", args: []string{"--help"}, stdout: "(default ERROR)"},
		{name: "show --help shows show usage without --repo", args: []string{"show", "--help"}, stdout: "reco show"},
		{name: "plan --help shows plan usage with the default --config", args: []string{"plan", "--help"}, stdout: "(default ./reco.yaml)"},
		{name: "apply --help shows apply usage", args: []string{"apply", "--help"}, stdout: "reco apply"},
		{name: "plan --help shows --no-progress", args: []string{"plan", "--help"}, stdout: "--no-progress"},
		{name: "apply --help shows --no-progress", args: []string{"apply", "--help"}, stdout: "--no-progress"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runExecute(t, Environment{}, nil, tc.args...)
			if code != 0 {
				t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
			}
			if !strings.Contains(stdout, tc.stdout) {
				t.Errorf("got stdout %q, want it to contain %q", stdout, tc.stdout)
			}
			if stderr != "" {
				t.Errorf("got stderr %q, want empty", stderr)
			}
		})
	}
}

// CLI 仕様が --version の出力全体を定めるため、部分一致ではなく出力全体を比べる。
func TestExecute_Version(t *testing.T) {
	cases := []struct {
		name    string
		version string
		args    []string
		stdout  string
	}{
		{name: "--version prints only the embedded version", version: "1.2.3", args: []string{"--version"}, stdout: "1.2.3\n"},
		{name: "-v prints only the embedded version", version: "1.2.3", args: []string{"-v"}, stdout: "1.2.3\n"},
		{name: "--version without embedded version prints only dev", version: "", args: []string{"--version"}, stdout: "dev\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runExecute(t, Environment{Version: tc.version}, nil, tc.args...)
			if code != 0 {
				t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
			}
			if stdout != tc.stdout {
				t.Errorf("got stdout %q, want %q", stdout, tc.stdout)
			}
			if stderr != "" {
				t.Errorf("got stderr %q, want empty", stderr)
			}
		})
	}
}

// 他のテストは接続先と待機を差し替えるため execute を呼ぶ。
func TestExecute_PassesArgsAndEnvironment(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Execute(context.Background(), []string{"--version"}, Environment{Stdout: &out, Stderr: &errOut, Version: "v1.2.3"})
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, errOut.String())
	}
	if !strings.Contains(out.String(), "v1.2.3") {
		t.Errorf("got stdout %q, want it to contain %q", out.String(), "v1.2.3")
	}
	if errOut.String() != "" {
		t.Errorf("got stderr %q, want empty", errOut.String())
	}
}

func TestExecute_InvalidInput(t *testing.T) {
	cases := []struct {
		name string
		args []string
		// token は、エラー文言が対象として含む語。
		token string
	}{
		{name: "unknown flag", args: []string{"--invalid"}, token: "--invalid"},
		{name: "flag without value", args: []string{"--log-level"}, token: "--log-level"},
		{name: "unknown log level", args: []string{"--log-level", "verbose"}, token: "verbose"},
		{name: "unknown command", args: []string{"foo"}, token: "foo"},
		// 未定義のコマンドは flag の解析より前にエラーになるため、解析が済んでから失敗する必須 flag の欠落で確かめる
		{name: "log level above error does not hide the failure", args: []string{"--log-level", "error+4", "show"}, token: "repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(nil)}, nil, tc.args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("got stdout %q, want empty", stdout)
			}
			// errorRecords は JSON でない行で失敗するため、cobra が自分でエラーや使い方を書けばここで検出する
			records := errorRecords(t, stderr)
			if len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Fatalf("got ERROR records %v, want one command failed record", records)
			}
			if msg, _ := records[0]["error"].(string); !strings.Contains(msg, tc.token) {
				t.Errorf("got error %q, want it to contain %q", msg, tc.token)
			}
		})
	}
}

// reco の不具合で止まった処理は、Go のランタイムの終了コード 2 で終わらせず、内部エラーを示すエラーの1行と終了コード 1 で終える。
// JSON モードでも失敗結果を書かない。止まる箇所は、どのコマンドもトークンを選ぶときに読む環境変数で作る。
//
//trace:checks FR-014 QR-002
func TestExecute_InternalError(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "show", args: []string{"show", "--repo", "owner/repo", "--format", "json"}},
		{name: "plan", args: []string{"plan", "--detailed-exitcode", "--format", "json"}},
		{name: "apply", args: []string{"apply", "--auto-approve", "--format", "json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" reports the internal error with exit code 1 and no JSON", func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			brokenGetenv := func(string) string { return invariant.Violated[string]("broken environment") }

			code, stdout, stderr := runExecute(t, Environment{WorkDir: workDir, Getenv: brokenGetenv}, nil, tc.args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("got stdout %q, want empty", stdout)
			}
			records := errorRecords(t, stderr)
			if len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Fatalf("got ERROR records %v, want one command failed record", records)
			}
			if msg, _ := records[0]["error"].(string); !strings.HasPrefix(msg, "internal error: broken environment") {
				t.Errorf("got error %q, want the internal error", msg)
			}
		})
	}
}

// TestProductionDependencies は、本番の依存の after が、渡した時間が経つまで受信できないチャネルを返すことを確かめる。
// 時刻を待たずに呼んだ直後だけを見るため、結果は実行環境の速さによらない。
func TestProductionDependencies(t *testing.T) {
	select {
	case <-productionDependencies().after(time.Hour):
		t.Error("after(time.Hour) was received at once, want it to wait for the duration")
	default:
	}
}

func TestNewRootCmd_LogLevel(t *testing.T) {
	level := new(slog.LevelVar)
	root := newRootCmd(Environment{Getenv: fakeGetenv(nil)}, level, slog.New(slog.DiscardHandler), dependencies{})
	root.SetArgs([]string{"--log-level", "debug"})
	root.SetOut(io.Discard)
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := level.Level(); got != slog.LevelDebug {
		t.Errorf("got level %v, want %v", got, slog.LevelDebug)
	}
}

func runExecute(t *testing.T, env Environment, opts []github.Option, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runExecuteWith(t, env, testDependencies(opts), args...)
}

// runExecuteWith は、依存の一部を差し替えるテストのために、runExecute が組む依存を受け取る。
func runExecuteWith(t *testing.T, env Environment, deps dependencies, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env.Stdout = &out
	env.Stderr = &errOut
	code = execute(context.Background(), args, env, deps)
	return code, out.String(), errOut.String()
}

// testDependencies の githubCLIToken は gh が PATH にない環境に見立てる。
// テストを実行する環境の gh とその資格情報を使わないため、gh の起動を確かめないテストも gh を起動しない。
func testDependencies(opts []github.Option) dependencies {
	return dependencies{
		after:         elapsedAtOnce,
		githubOptions: opts,
		githubCLIToken: func(context.Context) (string, error) {
			return "", newGitHubCLIError(githubCLINotFound, "", nil)
		},
	}
}

// elapsedAtOnce は、待つ時間を確かめないテストで、実時間を待たずに経過を知らせる。
func elapsedAtOnce(time.Duration) <-chan time.Time {
	elapsed := make(chan time.Time, 1)
	elapsed <- time.Time{}
	return elapsed
}

// fakeGetenv は、vars にない環境変数を空として返す、os.Getenv の代わりの関数を返す。
func fakeGetenv(vars map[string]string) func(string) string {
	return func(key string) string {
		return vars[key]
	}
}

// errorRecords は、stderr の JSON 行のうち ERROR レベルのレコードを返す。
func errorRecords(t *testing.T, stderr string) []map[string]any {
	t.Helper()
	var got []map[string]any
	for line := range strings.SplitSeq(stderr, "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("got invalid JSON line %q: %v", line, err)
		}
		if m["level"] == "ERROR" {
			got = append(got, m)
		}
	}
	return got
}
