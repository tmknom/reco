package github

import "github.com/tmknom/reco/internal/setting"

// scopeOfAllResources は、設定の領域を areas に限り、一覧のすべてのリポジトリリソースを読む範囲。
// 本体には、領域を限ってすべてのリポジトリリソースを読む使う側がないため、テストだけがこの範囲を作る。
// 削除で失われるものまで読む Environment は持たない。
func scopeOfAllResources(areas ...setting.Area) ObservationScope {
	return ObservationScope{allResources: true}.WithAreas(areas...)
}
