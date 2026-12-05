package changeplanjson

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutput"
	"github.com/tmknom/reco/internal/setting"
)

// desired は、変更予定の期待値。設定は値だけを、リポジトリリソースは存在と、値を持つ種類なら値を持つ。
type desired struct {
	Existence jsonoutput.Existence `json:"existence,omitempty"`
	// Value に入れるのは jsonoutput.EncodeValue が返す値だけにする。nil のスライスを入れると null になるため。
	Value any `json:"value,omitempty"`
	// ImpliedSettings は、期待値が宣言した設定のほかに上位の設定の状態を含むときだけ持つ。
	ImpliedSettings []impliedSetting `json:"implied_settings,omitempty"`
}

type impliedSetting struct {
	jsonoutput.Identifier
	Value any `json:"value"`
}

// desiredOf は、変更予定 s の期待値を返す。
// Actions を有効にすることを含めるのは、default の表示が (enables GitHub Actions) を添える変更予定と同じ判定のときだけにする。
// 表示と JSON で、ほかにどの設定が変わるかの結論を食い違わせないため。
func desiredOf(s changeplan.SettingPlan) desired {
	existence, value := jsonoutput.EncodeValue(s.Unit.Key(), s.Desired)
	d := desired{Existence: existence, Value: value}
	if s.EnablesActionsByPolicy() {
		_, enabled := jsonoutput.EncodeValue(setting.ActionsEnabled, setting.BoolValue(true))
		d.ImpliedSettings = []impliedSetting{{Identifier: jsonoutput.IdentifierOf(setting.RepositorySettingUnit(setting.ActionsEnabled)), Value: enabled}}
	}
	return d
}
