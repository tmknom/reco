package observation

import "testing"

// assertPanics は、f が invariant の関数で止まることを確かめる。
// invariant の関数は文字列で止まるため、nil 参照のような runtime.Error で止まる誤った実装を通さないよう、止まった値が文字列であることまで確かめる。
func assertPanics(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if _, ok := recover().(string); !ok {
			t.Error("did not stop with an invariant violation")
		}
	}()
	f()
}

// assertNoPanic は、f が止まらないことを確かめる。止まっても、ほかのケースを続けて確かめられるよう、テストの失敗にする。
func assertNoPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("stopped: %v", r)
		}
	}()
	f()
}
