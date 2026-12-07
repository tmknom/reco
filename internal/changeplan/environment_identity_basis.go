package changeplan

import "github.com/tmknom/reco/internal/observation"

// EnvironmentIdentityBasis は、Environment そのものの変更前提で、存在に加えて確かめる同一性の基準 (ドメインモデルのリポジトリリソースの同一性)。
// ゼロ値は基準がないことを表し、存在しない Environment と、Environment そのもの以外の管理の単位が当たる。
// 基準の形を取り違えた値を作れないよう、フィールドを公開せずコンストラクタでだけ作る。
type EnvironmentIdentityBasis struct {
	basis identityBasisForm
	id    observation.EnvironmentID
}

type identityBasisForm int

const (
	identityNone identityBasisForm = iota
	identityObserved
	identityCreatedByPrecedingOperation
	identityCreatedByPrecedingChange
)

// ObservedEnvironmentIdentityBasis は、計画時に存在を観測した Environment の ID を基準にする。
func ObservedEnvironmentIdentityBasis(id observation.EnvironmentID) EnvironmentIdentityBasis {
	return EnvironmentIdentityBasis{basis: identityObserved, id: id}
}

// CreatedByPrecedingOperation は、同じ論理的な設定変更の先行する更新操作が作成する Environment を基準にする。
// 承認の時点で ID が定まらないため、ID を持たない。
func CreatedByPrecedingOperation() EnvironmentIdentityBasis {
	return EnvironmentIdentityBasis{basis: identityCreatedByPrecedingOperation}
}

// CreatedByPrecedingChange は、同じ変更計画の先行する論理的な設定変更が作成する Environment を基準にする。
// 承認の時点で ID が定まらないため、ID を持たない。比べる ID は apply が作成のあとの観測から得る。
func CreatedByPrecedingChange() EnvironmentIdentityBasis {
	return EnvironmentIdentityBasis{basis: identityCreatedByPrecedingChange}
}

// ID は、計画時に観測した ID を基準に持つときだけ、その ID と真を返す。
func (i EnvironmentIdentityBasis) ID() (observation.EnvironmentID, bool) {
	return i.id, i.basis == identityObserved
}

// IsCreatedByPrecedingOperation は、同じ論理的な設定変更の先行する更新操作が作成する Environment を基準にするかを返す。
func (i EnvironmentIdentityBasis) IsCreatedByPrecedingOperation() bool {
	return i.basis == identityCreatedByPrecedingOperation
}

// IsCreatedByPrecedingChange は、同じ変更計画の先行する論理的な設定変更が作成する Environment を基準にするかを返す。
func (i EnvironmentIdentityBasis) IsCreatedByPrecedingChange() bool {
	return i.basis == identityCreatedByPrecedingChange
}
