package jsonresult

import (
	"errors"
	"testing"
)

// countingWriter は、書き込みの呼び出しの回数と、書かれたバイト列を記録する。err があれば、書き込みをすべて失敗させる。
type countingWriter struct {
	calls   int
	written []byte
	err     error
}

func TestWrite(t *testing.T) {
	result := struct {
		ResultHeader
		Value string `json:"value"`
	}{NewResultHeader(StatusSucceeded), "<a & b>"}
	w := &countingWriter{}
	if err := Write(w, result); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	// HTML 向けのエスケープをせず、全体を一度だけ書き、末尾に改行を一つ書く
	const want = "{\n  \"format_version\": \"v1alpha1\",\n  \"status\": \"succeeded\",\n  \"value\": \"<a & b>\"\n}\n"
	if got := string(w.written); got != want {
		t.Errorf("Write() wrote %q, want %q", got, want)
	}
	if w.calls != 1 {
		t.Errorf("Write() called the writer %d times, want 1", w.calls)
	}
}

func TestWrite_Failures(t *testing.T) {
	t.Run("a write failure is returned", func(t *testing.T) {
		failure := errors.New("disk full")
		if err := Write(&countingWriter{err: failure}, NewResultHeader(StatusSucceeded)); !errors.Is(err, failure) {
			t.Errorf("Write() error = %v, want %v", err, failure)
		}
	})

	t.Run("a value that cannot be JSON is returned as an error without writing", func(t *testing.T) {
		w := &countingWriter{}
		if err := Write(w, struct{ F func() }{F: func() {}}); err == nil {
			t.Error("Write() error = nil, want an error")
		}
		if w.calls != 0 {
			t.Errorf("Write() called the writer %d times, want 0", w.calls)
		}
	})
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.err != nil {
		return 0, w.err
	}
	w.written = append(w.written, p...)
	return len(p), nil
}
