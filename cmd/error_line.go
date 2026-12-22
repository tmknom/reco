package cmd

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tmknom/reco/internal/invariant"
)

// writeErrorLine は、err をエラーの1行として w に書き、err が reco の不具合を含めば、そのスタックを続ける。
func writeErrorLine(w io.Writer, err error) {
	text := "Error: " + singleLineText(err) + "\n" + strings.Join(invariant.Stacks(err), "")
	_, _ = io.WriteString(w, text) // エラーを書けなくても、終了コードを変えない
}

// singleLineText は、err の文を1行にする。errors.Join が並べたエラーの境目の改行を区切りにし、残りをエスケープする。
// 文の改行をまとめて区切りに置き換えないのは、reco が決めない文字列の改行が、別のエラーの始まりに見えるため。
func singleLineText(err error) string {
	var b strings.Builder
	rest := err.Error()
	for _, wrapped := range wrappedErrors(err) {
		before, after, found := strings.Cut(rest, wrapped.Error())
		if !found { // 包むエラーの文を、自分の文に含めない error がある
			continue
		}
		if before == "\n" {
			b.WriteString(" | ")
		} else {
			b.WriteString(escapeUnprintable(before))
		}
		b.WriteString(singleLineText(wrapped))
		rest = after
	}
	b.WriteString(escapeUnprintable(rest))
	return b.String()
}

func wrappedErrors(err error) []error {
	switch wrapper := err.(type) { //nolint:errorlint // 包むエラーを一段ずつ辿るため、errors.As は使えない
	case interface{ Unwrap() error }:
		if wrapped := wrapper.Unwrap(); wrapped != nil {
			return []error{wrapped}
		}
	case interface{ Unwrap() []error }:
		return wrapper.Unwrap()
	}
	return nil
}

// escapeUnprintable は、s のうち印字できない文字と UTF-8 として不正なバイトを、設定の値の表示と同じく strconv.Quote の表記にする。
// 全体を strconv.Quote に通さないのは、引用した名前を含む文の \ と " まで二重にエスケープするため。
func escapeUnprintable(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		_, size := utf8.DecodeRuneInString(s)
		char := s[:size]
		s = s[size:]
		if char == `\` || char == `"` {
			b.WriteString(char)
			continue
		}
		quoted := strconv.Quote(char)
		b.WriteString(quoted[1 : len(quoted)-1])
	}
	return b.String()
}
