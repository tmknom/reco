package apply

import (
	"fmt"

	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/invariant"
)

// resultWriteError は、変更結果か JSON の結果を書けなかった error writeErr に、更新操作を一つでも開始したかと、開始したならその区分 started を添える。
// 変更結果を error の文に書き直さず、開始していれば残りの変更を確かめる手段を示す。
func resultWriteError(writeErr error, started execution.StartedUpdates) error {
	switch started {
	case execution.NoUpdateStarted:
		return fmt.Errorf("write the result: %w; no update was started", writeErr)
	case execution.OnlyRejectedUpdatesStarted:
		return fmt.Errorf("write the result: %w; updates were started, but GitHub rejected all of them; run reco plan to see the remaining changes", writeErr)
	case execution.UpdatesMayHaveChangedState:
		return fmt.Errorf("write the result: %w; updates were started and some changes may already have been applied; run reco plan to see the remaining changes", writeErr)
	}
	return invariant.UnhandledCase[error](started)
}
