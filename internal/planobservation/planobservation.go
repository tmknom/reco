// Package planobservation は、変更計画の入力になる計画時の観測を、選んだ全対象について行う。
package planobservation

import (
	"context"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/repository"
)

// ObserveTargets は、targets の対象リポジトリを設定宣言の並びで一つずつ、計画が決めた計画時の観測の範囲で観測し、宣言と観測結果の組を同じ並びで返す。
// 観測操作に失敗したら、残りの対象を観測せず、観測できた対象も返さない (アーキテクチャ設計の全対象の事前検証)。
// 失敗は、文言が対象名を含むため文言を変えずに返す。
// starting は、対象ごとに、その観測の最初の要求より前に、選んだ total 件のうち position 番目であることを添えて呼ぶ。
// 値を返さない関数で受けるのは、知らせた先が観測の順序と打ち切りを変えられないようにするため。
func ObserveTargets(ctx context.Context, client *github.Client, targets changeplan.Targets, starting func(target repository.Reference, position, total int)) ([]changeplan.ObservedTarget, error) {
	all := targets.All()
	var observed []changeplan.ObservedTarget
	for i, target := range all {
		starting(target.Reference(), i+1, len(all))
		o, err := client.Observe(ctx, target.Reference(), target.PlanScope())
		if err != nil {
			return nil, err
		}
		observed = append(observed, target.WithObservation(o))
	}
	return observed, nil
}
