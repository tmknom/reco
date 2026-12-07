package observation

import "github.com/tmknom/reco/internal/invariant"

// reading は、一回の観測で読み取った値か、読み取らなかったことのどちらか一方を持つ。
// 読み取らなかったことを nil やゼロ値で表すと、空の一覧や観測不能と取り違えて読めるため、読み取った値は get でだけ取り出す（ドメインモデルの存在の観測）。
type reading[T any] struct {
	value T
	read  bool
}

// readingOf は、読み取った値 value を持つ reading を作る。
func readingOf[T any](value T) reading[T] {
	return reading[T]{value: value, read: true}
}

// get は、読み取った値を返す。読み取らなかったなら、既定値で補わずに subject を示して止まる。
func (r reading[T]) get(subject string) T {
	if !r.read {
		return invariant.Violated[T]("observation: not read in this observation: %s", subject)
	}
	return r.value
}
