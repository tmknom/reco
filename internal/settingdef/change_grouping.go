package settingdef

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
)

// ChangeGrouping は変更予定のまとめ方で、メンバーの変更予定を一つの論理的な設定変更にまとめることと、その要求の送り方。
// どれをまとめるかは事実から一意には決まらない reco の判断で、理由は設定ごとの設計が定める。まとめない設定はこの事実を持たない。
type ChangeGrouping struct {
	Grouping Grouping
	// Members は、まとめる設定を要求に入れる並び (順に送るなら送る順) で持つ。
	Members  []setting.Key
	Requests GroupingRequests
}

// Grouping は、変更予定のまとめ方の識別。更新操作の種類を選ぶために引く。
type Grouping int

// ゼロ値を定義済みのまとめ方と取り違えないよう 1 から始める。
const (
	// MergeMethodsGrouping は、マージ方式をまとめること。
	MergeMethodsGrouping Grouping = iota + 1
	// DefaultSetupGrouping は、CodeQL Default setup の設定をまとめること。
	DefaultSetupGrouping
	// SelectedActionsGrouping は、Actions 許可ポリシーと選択方式の Actions 許可条件をまとめること。
	SelectedActionsGrouping
)

// GroupingRequests は、まとめた変更予定の要求の送り方。
type GroupingRequests int

// ゼロ値を定義済みの送り方と取り違えないよう 1 から始める。
const (
	// GroupedInOneRequest は、まとめた変更予定を一つの要求で送ること。メンバーは一つずつ送る要求を持たない。
	GroupedInOneRequest GroupingRequests = iota + 1
	// GroupedInSequentialRequests は、まとめた変更予定をメンバーの並びの順に別々の要求で送ること。
	GroupedInSequentialRequests
)

// has は、key がまとめ方のメンバーかを返す。
func (g ChangeGrouping) has(key setting.Key) bool {
	return slices.Contains(g.Members, key)
}
