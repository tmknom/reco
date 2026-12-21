package progressview

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// failingWriter は、書き込みに必ず失敗する書き先。
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestWriter_PlanObservationStarting(t *testing.T) {
	target := mustReference(t)

	t.Run("target, position, and total are written as one line", func(t *testing.T) {
		var out bytes.Buffer

		New(&out).PlanObservationStarting(target, 2, 3)

		if want := "Reading owner/repo (2 of 3)...\n"; out.String() != want {
			t.Errorf("got %q, want %q", out.String(), want)
		}
	})

	t.Run("zero value writes nothing and does not stop", func(_ *testing.T) {
		Writer{}.PlanObservationStarting(target, 1, 1)
	})

	t.Run("write failure does not stop", func(_ *testing.T) {
		New(failingWriter{}).PlanObservationStarting(target, 1, 1)
	})
}

// TestWriter_ChangeStarting は、開始の行が、対象リポジトリと、変更結果と同じ表記の論理的な設定変更の名前を示すことを確かめる。
func TestWriter_ChangeStarting(t *testing.T) {
	var out bytes.Buffer

	New(&out).ChangeStarting(mustReference(t), mergeMethodUnits())

	if want := "owner/repo: applying general.allow_squash_merge + general.allow_merge_commit...\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

// TestWriter_Waiting は、待機の行が、どちらの観測し直しかと、待つ秒数、次の観測が何回目か、観測の回数の上限を示すことを確かめる。
// 秒数は、1分を超える待機でも秒で示す。
func TestWriter_Waiting(t *testing.T) {
	t.Run("wait after the update shows that the desired state is not confirmed yet", func(t *testing.T) {
		var out bytes.Buffer

		New(&out).WaitingToConfirmDesiredState(mustReference(t), mergeMethodUnits(), 128*time.Second, 9, 9)

		want := "owner/repo: general.allow_squash_merge + general.allow_merge_commit: desired state not confirmed yet; reading again in 128s (attempt 9 of 9)\n"
		if out.String() != want {
			t.Errorf("got %q, want %q", out.String(), want)
		}
	})

	t.Run("wait before a following update shows that the preceding update is not visible yet", func(t *testing.T) {
		var out bytes.Buffer

		New(&out).WaitingForPrecedingUpdate(mustReference(t), mergeMethodUnits(), 2*time.Second, 3, 6)

		want := "owner/repo: general.allow_squash_merge + general.allow_merge_commit: preceding update not visible yet; reading again in 2s (attempt 3 of 6)\n"
		if out.String() != want {
			t.Errorf("got %q, want %q", out.String(), want)
		}
	})
}

// TestWriter_WordingDoesNotAssertCause は、開始の行が更新済みと読める語を、待機の行が原因を断定する語を含まないことを確かめる (CLI 仕様の進行ログ)。
//
//trace:checks QR-002
func TestWriter_WordingDoesNotAssertCause(t *testing.T) {
	target, units := mustReference(t), mergeMethodUnits()
	cases := []struct {
		name      string
		write     func(Writer)
		forbidden []string
	}{
		{name: "start", write: func(w Writer) { w.ChangeStarting(target, units) }, forbidden: []string{"updated", "applied", "changed"}},
		{name: "wait after the update", write: func(w Writer) { w.WaitingToConfirmDesiredState(target, units, time.Second, 2, 6) }, forbidden: []string{"github", "delay", "propagat", "reflect"}},
		{name: "wait before a following update", write: func(w Writer) { w.WaitingForPrecedingUpdate(target, units, time.Second, 2, 6) }, forbidden: []string{"github", "delay", "propagat", "reflect"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer

			tc.write(New(&out))

			if out.Len() == 0 {
				t.Fatal("got no line, want one")
			}
			for _, word := range tc.forbidden {
				if strings.Contains(strings.ToLower(out.String()), word) {
					t.Errorf("got %q, want it without %q", out.String(), word)
				}
			}
		})
	}
}

func mustReference(t *testing.T) repository.Reference {
	t.Helper()
	target, err := repository.ParseReference("owner/repo")
	if err != nil {
		t.Fatalf("ParseReference() error = %v", err)
	}
	return target
}

// mergeMethodUnits は、二つの管理設定をまとめた論理的な設定変更の管理の単位。
func mergeMethodUnits() []setting.Unit {
	return []setting.Unit{setting.RepositorySettingUnit(setting.AllowSquashMerge), setting.RepositorySettingUnit(setting.AllowMergeCommit)}
}
