package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestAnticipatedValue_UnavailableReason は、観測不能のままと予定したときに、その理由を読めることを確かめる。
func TestAnticipatedValue_UnavailableReason(t *testing.T) {
	anticipated := AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)))
	if got := anticipated.UnavailableReason(); got != observation.UpperSettingState(setting.ActionsEnabled) {
		t.Errorf("UnavailableReason() = %v, want %v", got, observation.UpperSettingState(setting.ActionsEnabled))
	}
}
