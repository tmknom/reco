package main

import (
	"bytes"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// 実行ファイルのビルドに数秒かかるため、一回のビルドを、実行ファイルを起動する検証のすべてで使う。
func TestRun(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode: builds and starts the executable")
	}
	bin := buildReco(t)
	t.Run("ReadsTokenFromProcessEnvironment", func(t *testing.T) { testReadsTokenFromProcessEnvironment(t, bin) })
	t.Run("WriteToClosedPipeEndsWithError", func(t *testing.T) { testWriteToClosedPipeEndsWithError(t, bin) })
}

// cmd のテストは Environment.Getenv を差し替えるため、main が実際の環境変数を渡す配線は実行ファイルでしか確かめられない。
// plan は設定ファイルを検証してからトークンを選ぶため、正しい設定ファイルを渡し、トークンの選択で止まるか、その後の観測に進むかで、
// 環境変数が読まれたかを見分ける。観測の要求は、テストが立てたプロキシ（Go の HTTP クライアントが読む HTTPS_PROXY）に向け、
// そこに届いたことを確かめる。届かなければ、要求が外部 API へ出た可能性があるため失敗にする。
func testReadsTokenFromProcessEnvironment(t *testing.T, bin string) {
	// 環境変数が空のときは gh を PATH から探すため、PATH のない環境では gh が見つからずにトークンの選択が失敗する
	const selectionFailure = "gh not found in PATH"
	configPath := filepath.Join(t.TempDir(), "reco.yaml")
	if err := os.WriteFile(configPath, []byte("repositories:\n  - name: owner/repo\n    general:\n      allow_auto_merge: true\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", configPath, err)
	}
	cases := []struct {
		name string
		// env は、プロキシの指定を除いて、実行ファイルに渡す環境変数のすべて。
		env []string
		// wantObserved は、トークンの選択を通って観測の要求がプロキシに届くか。
		wantObserved bool
	}{
		{name: "GH_TOKEN in the process environment passes token selection and sends the observation to the proxy", env: []string{"GH_TOKEN=token"}, wantObserved: true},
		{name: "no token in the process environment fails token selection", env: []string{}, wantObserved: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proxy, connections := startClosingProxy(t)
			run := exec.CommandContext(t.Context(), bin, "plan", "--config", configPath) //nolint:gosec // bin はこのテストがビルドした実行ファイルで、外部入力を含まない
			run.Env = slices.Concat(tc.env, []string{"HTTPS_PROXY=http://" + proxy})
			out, err := run.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("got error %v, want exit code 1 (output %q)", err, out)
			}
			if got := connections() > 0; got != tc.wantObserved {
				t.Errorf("got proxy connections %d, want observed %t (output %q)", connections(), tc.wantObserved, out)
			}
			if !tc.wantObserved && !strings.Contains(string(out), selectionFailure) {
				t.Errorf("got output %q, want it to contain %q", out, selectionFailure)
			}
		})
	}
}

// startClosingProxy は、接続を受けるとすぐに閉じるだけのプロキシに見立てたリスナーを立て、そのアドレスと、受けた接続の数を返す関数を返す。
// 受けた数を数えてから閉じるため、実行ファイルが終わったあとに読んだ数は確定している。
func startClosingProxy(t *testing.T) (string, func() int32) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var accepted atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			// 要求を通さないことが目的で、閉じる失敗は結果に影響しない
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		// 閉じる失敗は、Accept を止められないだけで、テストの結果に影響しない
		_ = listener.Close()
		<-done
	})
	return listener.Addr().String(), accepted.Load
}

// 書き込みの失敗の扱いは cmd が決めるため、ここではシグナルで止まらずに cmd のエラー終了まで届くことだけを、終了コードで見る。
// シグナルで止まると、終了コードは 1 にならない。存在しない設定ファイルを指定すれば、外部 API に接続せずに stdout へ JSON の失敗結果を書く。
func testWriteToClosedPipeEndsWithError(t *testing.T, bin string) {
	configPath := filepath.Join(t.TempDir(), "reco.yaml")
	var stderr bytes.Buffer
	run := exec.CommandContext(t.Context(), bin, "plan", "--config", configPath, "--format", "json") //nolint:gosec // bin はこのテストがビルドした実行ファイルで、外部入力を含まない
	// 親の環境の認証情報を引き継がないよう、空の環境で起動する。nil は親の環境を引き継ぐ
	run.Env = []string{}
	run.Stdout, run.Stderr = closedPipe(t), &stderr

	err := run.Run()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Errorf("got error %v, want exit code 1 (stderr %q)", err, stderr.String())
	}
}

// buildReco は、このパッケージを一時ディレクトリにビルドし、実行ファイルのパスを返す。
func buildReco(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "reco")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".") //nolint:gosec // bin はテストが作る一時ディレクトリの中のパスで、外部入力を含まない
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// closedPipe は、読み手を閉じたパイプの書き込み側を返す。
func closedPipe(t *testing.T) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create a pipe: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("close the read end: %v", err)
	}
	t.Cleanup(func() {
		// 子プロセスが終わったあとの書き込み側は使わず、閉じる失敗は結果に影響しない
		_ = w.Close()
	})
	return w
}
