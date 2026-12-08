package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/present/observationview"
)

// desired は、変更予定の期待値。設定は値だけを、リポジトリリソースは存在と、値を持つ種類なら値を持つ。
type desired struct {
	Existence observationview.Existence `json:"existence,omitempty"`
	// Value に入れるのは observationview.EncodeValue が返す値だけにする。nil のスライスを入れると null になるため。
	Value any `json:"value,omitempty"`
	// ImpliedSettings は、期待値が宣言した設定のほかに上位の設定の状態を含むときだけ持つ。
	ImpliedSettings []impliedSetting `json:"implied_settings,omitempty"`
}

type impliedSetting struct {
	observationview.Identifier
	Value any `json:"value"`
}

// desiredOf は、変更予定 s の期待値を返す。
// 期待値が含む状態は、default の表示が期待値に添える文と同じく、変更予定が変えるもの (SettingPlan.ImpliedChanges) だけを含める。
// 表示と JSON で、ほかにどの設定が変わるかの結論を食い違わせないため。
func desiredOf(s changeplan.SettingPlan) desired {
	existence, value := observationview.EncodeValue(s.Unit.Key(), s.Desired)
	d := desired{Existence: existence, Value: value}
	for _, c := range s.ImpliedChanges() {
		_, implied := observationview.EncodeValue(c.Unit.Key(), c.Value)
		d.ImpliedSettings = append(d.ImpliedSettings, impliedSetting{Identifier: observationview.IdentifierOf(c.Unit), Value: implied})
	}
	return d
}
