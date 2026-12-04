package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// cmd のテストは Environment.Getenv を差し替えるため、main が実際の環境変数を渡す配線は実行ファイルでしか確かめられない。
// plan はトークンを選んでから設定ファイルを読むため、存在しない設定ファイルを指定すれば、どちらのエラーになるかで
// 環境変数が読まれたかを外部 API に接続せずに見分けられる。
func TestRun_ReadsTokenFromProcessEnvironment(t *testing.T) {
	bin := buildReco(t)

	// 環境変数が空のときは gh を PATH から探すため、PATH のない環境では gh が見つからずにトークンの選択が失敗する
	const selectionFailure = "gh not found in PATH"
	configPath := filepath.Join(t.TempDir(), "reco.yaml")
	cases := []struct {
		name string
		// env は、実行ファイルに渡す環境変数のすべて。nil は親プロセスの環境変数を引き継ぐため、空でも nil にしない。
		env []string
		// want は、どちらのエラーで止まったかを示す出力の一部。設定ファイルの読み込みの失敗は、文言を決める package に
		// 結び付けないよう、テストが渡したパスで見分ける。
		want string
	}{
		{name: "GH_TOKEN in the process environment passes token selection and fails loading the configuration", env: []string{"GH_TOKEN=token"}, want: configPath},
		{name: "no token in the process environment fails token selection", env: []string{}, want: selectionFailure},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := exec.CommandContext(t.Context(), bin, "plan", "--config", configPath) //nolint:gosec // bin はこのテストがビルドした実行ファイルで、外部入力を含まない
			run.Env = tc.env
			out, err := run.CombinedOutput()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("got error %v, want exit code 1 (output %q)", err, out)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("got output %q, want it to contain %q", out, tc.want)
			}
		})
	}
}

// 書き込みの失敗の扱いは cmd が決めるため、ここではシグナルで止まらずに cmd のエラー終了まで届くことだけを、終了コードで見る。
// シグナルで止まると、終了コードは 1 にならない。存在しない設定ファイルを指定すれば、外部 API に接続せずに stdout へ JSON の失敗結果を書く。
func TestRun_WriteToClosedPipeEndsWithError(t *testing.T) {
	bin := buildReco(t)
	configPath := filepath.Join(t.TempDir(), "reco.yaml")
	var stderr bytes.Buffer
	run := exec.CommandContext(t.Context(), bin, "plan", "--config", configPath, "--format", "json") //nolint:gosec // bin はこのテストがビルドした実行ファイルで、外部入力を含まない
	run.Env = []string{"GH_TOKEN=token"}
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
