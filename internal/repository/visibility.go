package repository

// Visibility は、リポジトリの公開範囲。
type Visibility int

// ゼロ値を定義済みの公開範囲と取り違えないよう 1 から始める。
const (
	// VisibilityPublic は、公開のリポジトリ。
	VisibilityPublic Visibility = iota + 1
	// VisibilityPrivate は、非公開のリポジトリ。
	VisibilityPrivate
)
