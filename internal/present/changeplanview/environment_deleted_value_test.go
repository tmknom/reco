package changeplanview

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestEnvironmentDeletedValues_HaveEveryEnvironmentSetting は、失われる値が Environment の中の設定のどれにも値を持つことを確かめる。
// Environment の中の設定を足して失われる値に足し忘れたら、表示と JSON が値を示さずに止まる前に、ここで失敗させる。
func TestEnvironmentDeletedValues_HaveEveryEnvironmentSetting(t *testing.T) {
	values := environmentDeletedValues(setting.EnvironmentDeletedValue{})
	for _, key := range setting.EnvironmentSettingUnits() {
		if _, ok := values[key]; !ok {
			t.Errorf("the deleted value has no %s", key)
		}
	}
	if len(values) != len(setting.EnvironmentSettingUnits()) {
		t.Errorf("the deleted value has %d settings, want %d", len(values), len(setting.EnvironmentSettingUnits()))
	}
}

// TestDeletedValues_OfMissingSettingPanics は、失われる値にない設定を、ゼロ値で埋めて示さずに止まることを確かめる。
func TestDeletedValues_OfMissingSettingPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("of() did not panic for a setting without a deleted value")
		}
	}()
	_ = deletedValues{}.of(setting.EnvironmentWaitTimer)
}
