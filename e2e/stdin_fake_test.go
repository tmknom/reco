package e2e

import (
	"io"
	"testing"
)

// unreadStdin は、読まれたらテストを失敗させる標準入力。対話承認は標準入力を読むため、承認を求めなかったことを確かめるのに使う。
type unreadStdin struct{ t *testing.T }

func (s unreadStdin) Read([]byte) (int, error) {
	s.t.Error("standard input was read, want no approval to be requested")
	return 0, io.EOF
}
