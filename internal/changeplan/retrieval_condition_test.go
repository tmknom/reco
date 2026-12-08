package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestImpliesRetrievalCondition は、期待値が含む状態が取得条件を成り立たせるのは、含む状態が取得条件の上位の設定のもので、
// その値が求める状態を満たすときに限ることを、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki の期待値が Actions の有効を含む。
func TestImpliesRetrievalCondition(t *testing.T) {
	enabled := setting.BoolValue(true)
	definitions := settingdef.Definitions{ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasWiki, Implied: setting.ActionsEnabled, Value: enabled}}}
	cases := []struct {
		name string
		c    settingdef.RetrievalUnderUpperState
		want bool
	}{
		{name: "implied upper setting value satisfying the required state implies the condition", c: settingdef.KeptOutside(setting.HasIssues, setting.ActionsEnabled, settingdef.RequiresValue(enabled)), want: true},
		{name: "implied upper setting value outside the required state does not imply the condition", c: settingdef.KeptOutside(setting.HasIssues, setting.ActionsEnabled, settingdef.RequiresValue(setting.BoolValue(false)))},
		{name: "implied state of another upper setting does not imply the condition", c: settingdef.KeptOutside(setting.HasIssues, setting.HasProjects, settingdef.RequiresValue(enabled))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := impliesRetrievalCondition(setting.HasWiki, tc.c, definitions); got != tc.want {
				t.Errorf("impliesRetrievalCondition() = %t, want %t", got, tc.want)
			}
		})
	}
}
