package observation

import "github.com/tmknom/reco/internal/setting"

// resourceObservation は、名前で引いた一つのリポジトリリソースの観測結果。existing は存在するときだけ、reason は観測不能のときだけ持つ。
// 種類ごとの観測結果がこれを埋め込み、状態の読み方を種類ごとに公開する。
type resourceObservation[T any] struct {
	state    resourceState
	existing T
	reason   UnavailableReason
}

// resourceState は、名前で引いた一つのリポジトリリソースの観測結果の状態。種類によらず、存在する、存在しない、理由を伴う観測不能のいずれか一つになる。
type resourceState int

// ゼロ値をいずれかの状態と取り違えないよう 1 から始める。
const (
	resourceExisting resourceState = iota + 1
	resourceAbsent
	resourceUnavailable
)

// lookupResource は、一覧 items の全体と名前を compare で突き合わせ、一つのリポジトリリソースの観測結果を導く（ドメインモデルの存在の観測）。
// 呼び出し側が一覧を綴りで探すと、存在するリポジトリリソースを存在しないと判断し得るため、種類によらずここでだけ導く。
func lookupResource[T any](items []T, nameOf func(T) string, compare func(observed string) setting.NameComparison) resourceObservation[T] {
	undetermined := false
	for _, item := range items {
		switch compare(nameOf(item)) {
		case setting.NameSame:
			return resourceObservation[T]{state: resourceExisting, existing: item}
		case setting.NameUndetermined:
			undetermined = true
		case setting.NameDifferent:
		}
	}
	if undetermined {
		return resourceObservation[T]{state: resourceUnavailable, reason: UnverifiableExistenceUnknown}
	}
	return resourceObservation[T]{state: resourceAbsent}
}
