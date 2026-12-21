package progressview

import (
	"bytes"
	"errors"
	"testing"

	"github.com/tmknom/reco/internal/repository"
)

// failingWriter は、書き込みに必ず失敗する書き先。
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestWriter_ObservationStarting(t *testing.T) {
	target, err := repository.ParseReference("owner/repo")
	if err != nil {
		t.Fatalf("ParseReference() error = %v", err)
	}

	t.Run("target, position, and total are written as one line", func(t *testing.T) {
		var out bytes.Buffer

		New(&out).ObservationStarting(target, 2, 3)

		if want := "Reading owner/repo (2 of 3)...\n"; out.String() != want {
			t.Errorf("got %q, want %q", out.String(), want)
		}
	})

	t.Run("zero value writes nothing and does not stop", func(_ *testing.T) {
		Writer{}.ObservationStarting(target, 1, 1)
	})

	t.Run("write failure does not stop", func(_ *testing.T) {
		New(failingWriter{}).ObservationStarting(target, 1, 1)
	})
}
