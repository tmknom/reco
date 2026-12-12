package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"github.com/tmknom/reco/cmd"
)

// version は、ビルド時に -ldflags "-X main.version=..." で埋め込む。
var version = ""

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// Go の既定では、読み手が終了したパイプへの stdout と stderr の書き込みで SIGPIPE によりプロセスが止まる。
	// 止まると、終了コードが CLI 仕様の定める値から外れ、更新を開始したあとでもエラーの1行なく終わる。Notify で受け取ると書き込みが EPIPE の error を返し、
	// 各コマンドの書き込みの失敗の扱いに任せられる。
	// signal.Ignore を使わないのは、無視の設定が起動する gh に引き継がれるため。Notify で受け取るシグナルは、子プロセスでは既定の扱いに戻る。
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)

	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "reco: get working directory: %v\n", err)
		return cmd.ExitFailure
	}

	env := cmd.Environment{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		// ModeCharDevice は /dev/null などの端末でない文字デバイスでも真になるため、端末の判定に使わない
		StdinIsTerminal: term.IsTerminal(int(os.Stdin.Fd())),
		Version:         version,
		WorkDir:         wd,
		Getenv:          os.Getenv,
	}
	return cmd.Execute(ctx, os.Args[1:], env)
}
