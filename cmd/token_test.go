package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-003
func TestSelectToken(t *testing.T) {
	cases := []struct {
		name       string
		env        map[string]string
		want       string
		wantSource string
		// wantGitHubCLICalls は、GitHub CLI からトークンを得た回数。
		wantGitHubCLICalls int
	}{
		{name: "GH_TOKEN takes precedence over GITHUB_TOKEN without running gh", env: map[string]string{"GH_TOKEN": "gh", "GITHUB_TOKEN": "github"}, want: "gh", wantSource: "GH_TOKEN"},
		{name: "empty GH_TOKEN falls back to GITHUB_TOKEN without running gh", env: map[string]string{"GH_TOKEN": "", "GITHUB_TOKEN": "github"}, want: "github", wantSource: "GITHUB_TOKEN"},
		{name: "whitespace-only GH_TOKEN is used without falling back", env: map[string]string{"GH_TOKEN": " ", "GITHUB_TOKEN": "github"}, want: " ", wantSource: "GH_TOKEN"},
		{name: "both empty uses the token from gh once", env: map[string]string{"GH_TOKEN": "", "GITHUB_TOKEN": ""}, want: "from-gh", wantSource: "gh", wantGitHubCLICalls: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			githubCLIToken := func(context.Context) (string, error) {
				calls++
				return "from-gh", nil
			}
			got, source, err := selectToken(t.Context(), fakeGetenv(tc.env), githubCLIToken)
			if err != nil {
				t.Fatalf("selectToken() error = %v", err)
			}
			if got != tc.want || source != tc.wantSource {
				t.Errorf("selectToken() = %q, %q, want %q, %q", got, source, tc.want, tc.wantSource)
			}
			if calls != tc.wantGitHubCLICalls {
				t.Errorf("got %d gh runs, want %d", calls, tc.wantGitHubCLICalls)
			}
		})
	}
}

//trace:checks FR-003
func TestSelectToken_GitHubCLIFailure(t *testing.T) {
	ghError := newGitHubCLIError(githubCLIFailed, "exit status 1", nil)
	githubCLIToken := func(context.Context) (string, error) {
		return "", ghError
	}
	got, _, err := selectToken(t.Context(), fakeGetenv(nil), githubCLIToken)
	if !errors.Is(err, ghError) {
		t.Fatalf("selectToken() = %q, %v, want the error of gh", got, err)
	}
	// 失敗結果の分類が、文言ではなく値で認証情報の取得不能と判別できること
	if !errors.Is(err, errNoToken) {
		t.Errorf("selectToken() error = %v, want errNoToken", err)
	}
	if want := "no token: GH_TOKEN and GITHUB_TOKEN are empty, and gh auth token failed (exit status 1)"; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("selectToken() error = %q, want prefix %q", err, want)
	}
	// 次にすることがエラーの末尾にある
	_, nextStep := githubCLIText(githubCLIFailed)
	if !strings.HasSuffix(err.Error(), "; "+nextStep) {
		t.Errorf("selectToken() error = %q, want it to end with the next step %q", err, nextStep)
	}
}

// 中断は認証情報の問題ではないため、ログインや環境変数を案内しない。
func TestSelectToken_Interrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	githubCLIToken := func(ctx context.Context) (string, error) {
		return "", fmt.Errorf("gh auth token interrupted: %w", ctx.Err())
	}
	_, _, err := selectToken(ctx, fakeGetenv(nil), githubCLIToken)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("selectToken() error = %v, want context.Canceled", err)
	}
	if strings.Contains(err.Error(), "GH_TOKEN") {
		t.Errorf("got error %q, want it not to suggest setting a token", err)
	}
}

// 3つのコマンドが、それぞれ GitHub CLI から得たトークンを GitHub への要求に使うことを確かめる。
// コマンドごとに selectToken へ依存を渡すため、配線の誤りはコマンドごとに起こり得る。
//
//trace:checks FR-003
func TestExecute_UsesTokenFromGitHubCLI(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "show", args: []string{"show", "--repo", "owner/repo"}},
		{name: "plan", args: []string{"plan"}},
		{name: "apply", args: []string{"apply"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" authenticates with the token from gh", func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			server, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))
			calls := 0
			deps := testDependencies(opts)
			deps.githubCLIToken = func(context.Context) (string, error) {
				calls++
				return ghCLIValue, nil
			}

			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(nil), Stdin: strings.NewReader("n\n"), StdinIsTerminal: true}
			runExecuteWith(t, env, deps, tc.args...)
			if calls != 1 {
				t.Errorf("got %d gh runs, want 1", calls)
			}
			requests := server.Requests()
			if len(requests) == 0 {
				t.Fatal("got no requests, want requests authenticated with the token from gh")
			}
			for _, r := range requests {
				if !strings.Contains(r.Authorization, ghCLIValue) {
					t.Errorf("got Authorization %q, want the token from gh", r.Authorization)
				}
			}
		})
	}
}

// 3つのコマンドが、それぞれトークンを選んだ取得元を、--log-level debug の診断ログに一度だけ出すことを確かめる。
// 取得元の規則は TestSelectToken が確かめるため、ここではコマンドごとの配線を一つの取得元で確かめる。
// 診断ログの msg とフィールドの名前は CLI 仕様の契約でないため、取得元の値を持つ DEBUG のレコードを数える。
func TestExecute_DebugLogsTokenSource(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "show", args: []string{"show", "--repo", "owner/repo"}},
		{name: "plan", args: []string{"plan"}},
		{name: "apply", args: []string{"apply", "--auto-approve"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" logs the token source once", func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", declaredRepository)
			_, opts := newGitHubServer(t, githubtest.OK(mismatchedRepositoryBody))

			env := Environment{WorkDir: workDir, Getenv: fakeGetenv(map[string]string{"GITHUB_TOKEN": ghEnvValue})}
			_, _, stderr := runExecute(t, env, opts, append([]string{"--log-level", "debug"}, tc.args...)...)
			debug, _ := splitDebugRecords(stderr)
			count := 0
			for _, record := range debug {
				for _, value := range record {
					if value == "GITHUB_TOKEN" {
						count++
					}
				}
			}
			if count != 1 {
				t.Errorf("got %d DEBUG records with the token source GITHUB_TOKEN, want 1", count)
			}
		})
	}
}

// 認証に失敗しても、環境変数や gh から別の認証情報を取り直さない。
//
//trace:checks FR-003 QR-001
func TestExecute_GitHubCLITokenUnauthorized(t *testing.T) {
	server, opts := newGitHubServer(t, githubtest.Response{Status: http.StatusUnauthorized, Body: `{"message": "Bad credentials"}`})
	calls := 0
	deps := testDependencies(opts)
	deps.githubCLIToken = func(context.Context) (string, error) {
		calls++
		return ghCLIValue, nil
	}

	code, stdout, stderr := runExecuteWith(t, Environment{Getenv: fakeGetenv(nil)}, deps, "show", "--repo", "owner/repo")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if calls != 1 {
		t.Errorf("got %d gh runs, want 1", calls)
	}
	if got := server.Requests(); len(got) != 1 {
		t.Errorf("got %d requests, want 1 without retrying", len(got))
	}
	if strings.Contains(stdout+stderr, ghCLIValue) {
		t.Errorf("got output containing the token from gh")
	}
}

// 環境変数を選んだ実行と、トークンを使わずに終わる実行は、gh を起動しない。
//
//trace:checks FR-003
func TestExecute_DoesNotRunGitHubCLI(t *testing.T) {
	cases := []struct {
		name string
		args []string
		env  map[string]string
	}{
		{name: "--help", args: []string{"--help"}},
		{name: "--version", args: []string{"--version"}},
		{name: "show --help", args: []string{"show", "--help"}},
		{name: "unknown flag", args: []string{"show", "--invalid"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" does not run gh", func(t *testing.T) {
			_, opts := newGitHubServer(t, githubtest.OK(repositoryBody))
			deps := testDependencies(opts)
			deps.githubCLIToken = func(context.Context) (string, error) {
				t.Error("gh was run, want it not to run")
				return "", newGitHubCLIError(githubCLIFailed, "", nil)
			}
			runExecuteWith(t, Environment{Getenv: fakeGetenv(tc.env)}, deps, tc.args...)
		})
	}
}

// plan と apply は、両方の環境変数が空でも、入力不正の実行では gh を起動せず、入力不正の失敗結果を書く。
// 入力不正の種類の区別は changeplan が確かめるため、ここでは gh の起動を遅らせる配線をコマンドごとに一つの入力で確かめる。
//
//trace:checks FR-001 FR-003
func TestExecute_InvalidInputDoesNotRunGitHubCLI(t *testing.T) {
	for _, command := range []string{"plan", "apply"} {
		t.Run(command+" with an invalid configuration fails as invalid input without running gh", func(t *testing.T) {
			workDir := t.TempDir()
			writeConfig(t, workDir, "reco.yaml", "repositories: []\n")
			deps := testDependencies(nil)
			deps.githubCLIToken = func(context.Context) (string, error) {
				t.Error("gh was run, want it not to run")
				return "", newGitHubCLIError(githubCLIFailed, "", nil)
			}

			code, stdout, _ := runExecuteWith(t, Environment{WorkDir: workDir, Getenv: fakeGetenv(nil)}, deps, command, "--format", "json")
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			result := decodeSingleJSONObject(t, stdout)
			if errorDetail, _ := result["error"].(map[string]any); errorDetail["code"] != "invalid_input" {
				t.Errorf("got %v, want the invalid_input failure result", result)
			}
		})
	}
}
