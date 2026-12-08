package settingdef

import "github.com/tmknom/reco/internal/setting"

// ImpliedState は期待値が含む状態で、Setting の期待値が、値によらず、含まれる設定 Implied が Value であることを含むこと。
// Setting の変更は Implied を Value にすることを含むため、Implied を上位とする取得条件を解消し得る。
type ImpliedState struct {
	Setting setting.Key
	Implied setting.Key
	Value   setting.Value
}
