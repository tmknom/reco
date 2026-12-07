// Package planobservation は、変更計画の入力になる計画時の観測を、選んだ全対象について行う。
package planobservation

import (
	"context"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
)

// ObserveTargets は、targets の対象リポジトリを設定宣言の並びで一つずつ、計画が決めた計画時の観測の範囲で観測し、宣言と観測結果の組を同じ並びで返す。
// 観測操作に失敗したら、残りの対象を観測せず、観測できた対象も返さない (アーキテクチャ設計の全対象の事前検証)。
// 失敗は、文言が対象名を含むため文言を変えずに返す。
func ObserveTargets(ctx context.Context, client *github.Client, targets changeplan.Targets) ([]changeplan.ObservedTarget, error) {
	var observed []changeplan.ObservedTarget
	for _, target := range targets.All() {
		o, err := client.Observe(ctx, target.Reference(), target.PlanScope())
		if err != nil {
			return nil, err
		}
		observed = append(observed, target.WithObservation(o))
	}
	return observed, nil
}
