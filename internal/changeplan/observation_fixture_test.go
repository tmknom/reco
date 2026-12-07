package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
)

// observedMergeMethods は、三つのマージ方式の有効状態が squash、mergeCommit、rebase の観測結果。
func observedMergeMethods(squash, mergeCommit, rebase bool) observation.Result {
	return observationtest.ResultOf(
		observationtest.Setting(setting.AllowSquashMerge, setting.BoolValue(squash)),
		observationtest.Setting(setting.AllowMergeCommit, setting.BoolValue(mergeCommit)),
		observationtest.Setting(setting.AllowRebaseMerge, setting.BoolValue(rebase)),
	)
}
