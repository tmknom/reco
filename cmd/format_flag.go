package cmd

import (
	"errors"
	"fmt"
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
