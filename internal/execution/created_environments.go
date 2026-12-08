package execution

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
)

// createdEnvironments は、一つの対象リポジトリの実行の中で、完了した論理的な設定変更が作成した Environment を、作成のあと最初に観測した形で持つ。
// 後続の論理的な設定変更の変更前提で、承認時の ID の代わりに比べる (ドメインモデルのリポジトリリソースの同一性)。
// 別の対象リポジトリの Environment は承認した変更の相手ではないため、対象リポジトリごとに作り、またいで持ち回らない。
type createdEnvironments struct {
	environments observation.Environments
}

// createdEnvironmentBases は、この実行が作成した Environment について、変更前提で承認時の ID の代わりに比べる基準。
type createdEnvironmentBases struct {
	// inChange は、同じ論理的な設定変更が作成した Environment の基準。基準がまだなければゼロ値。
	inChange           observation.EnvironmentObservation
	byPrecedingChanges createdEnvironments
}

// add は、change が Environment を作成する論理的な設定変更なら、作成した Environment を加える。完了した論理的な設定変更でだけ呼ぶ。
// 作成のあと最初の観測は、作成に続く更新操作があればその最初の更新操作の直前の観測、なければ更新後の観測 after である。
// 後の観測から引くと、そのあいだに作り直された Environment を基準にしてしまうため、最初のものを使う。
// 完了した作成は、更新後の観測で Environment が存在すると確かめているため、どちらの観測にもなければ止まる。
func (c *createdEnvironments) add(change changeplan.LogicalChange, before []observation.Result, after observation.Result) {
	creation := change.Operations[0]
	if !creation.CreatesEnvironment() {
		return
	}
	created, ok := environmentCreatedIn(change, before).Existing()
	if !ok {
		created, ok = after.Environments().Lookup(creation.Unit().Environment()).Existing()
	}
	if !ok {
		invariant.Violated[struct{}]("execution: %s completed without the created environment in the read after the update", creation.Unit().String())
	}
	c.environments.Existing = append(c.environments.Existing, created)
}
