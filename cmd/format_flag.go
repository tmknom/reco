package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/tmknom/reco/internal/invariant"
)

// outputFormat は、利用者の操作の結果を示す出力形式。
type outputFormat string

const (
	formatDefault outputFormat = "default"
	formatJSON    outputFormat = "json"
)

// formatFlag は --format の値で、pflag.Value を満たす。
// flag の解析中に出力形式へ変換するのは、不正な値で GitHub へ要求を送る前に止め、エラーに pflag が flag 名を添えるため。
type formatFlag struct {
	selected outputFormat
}

// String は help に出す既定値を返す。
func (f *formatFlag) String() string { return string(f.format()) }

// Type は help に --format FORMAT と表示させる。
func (f *formatFlag) Type() string { return "FORMAT" }

// Set は許容値だけを大文字小文字を区別して受け付け、2 回目の指定を拒否する。
// pflag の既定は後の値で上書きするが、CLI 仕様は --format を一回の実行に一つだけ認めるため。
func (f *formatFlag) Set(s string) error {
	if f.selected != "" {
		return errors.New("may be specified only once")
	}
	switch format := outputFormat(s); format {
	case formatDefault, formatJSON:
		f.selected = format
		return nil
	}
	return fmt.Errorf("must be %s or %s", formatDefault, formatJSON)
}

// format は、指定された出力形式を返す。指定がなければ default にする。
func (f *formatFlag) format() outputFormat {
	if f.selected == "" {
		return formatDefault
	}
	return f.selected
}

// runInFormat は、出力形式 format の利用者の操作を、ctx と結果を書く先 stdout を渡して実行する。
// JSON の操作 runJSON は、結果を書けずに失敗したときに失敗結果を書くため writeFailureResultOnError で包む。
func runInFormat(ctx context.Context, format outputFormat, stdout io.Writer, runDefault, runJSON func(context.Context, io.Writer) error) error {
	switch format {
	case formatDefault:
		return runDefault(ctx, stdout)
	case formatJSON:
		return writeFailureResultOnError(ctx, stdout, runJSON)
	}
	return invariant.UnhandledCase[error](format)
}
