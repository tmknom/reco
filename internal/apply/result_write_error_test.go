package apply

import (
	"errors"
	"testing"

	"github.com/tmknom/reco/internal/execution"
)

// TestResultWriteError は、結果を書けなかったときの error が、更新操作を開始したかを示し、書き込みの失敗をたどれることを確かめる。
func TestResultWriteError(t *testing.T) {
	cases := []struct {
		name    string
		started execution.StartedUpdates
		want    string
	}{
		{name: "no started update says so", started: execution.NoUpdateStarted, want: "write the result: write failed; no update was started"},
		{
			name: "only rejected updates say that they were started and rejected without saying that changes may have been applied", started: execution.OnlyRejectedUpdatesStarted,
			want: "write the result: write failed; updates were started, but GitHub rejected all of them; run reco plan to see the remaining changes",
		},
		{
			name: "updates that may have changed the state say so and point to plan", started: execution.UpdatesMayHaveChangedState,
			want: "write the result: write failed; updates were started and some changes may already have been applied; run reco plan to see the remaining changes",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := resultWriteError(errWrite, tc.started)
			if err.Error() != tc.want || !errors.Is(err, errWrite) {
				t.Errorf("resultWriteError() = %v, want %q wrapping %v", err, tc.want, errWrite)
			}
		})
	}
}

func TestResultWriteError_UndefinedStartedUpdatesPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("resultWriteError() did not panic")
		}
	}()
	_ = resultWriteError(errWrite, 0)
}
