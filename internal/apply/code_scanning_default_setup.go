package apply

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/setting"
)

// defaultSetupStateChangeError は、Default setup の状態を変える更新操作を持つ対象リポジトリと設定を、宣言の順にすべて挙げた error を返す。持たなければ nil を返す。
// 状態の更新要求は送る経路を持たないため、承認を求める前に止める (Security の設計の更新方式)。
func defaultSetupStateChangeError(repositories []repositoryChanges) error {
	var found []string
	for _, r := range repositories {
		for _, c := range r.changes {
			for _, op := range c.Operations {
				if op.Unit.Key == setting.DefaultSetupState {
					found = append(found, fmt.Sprintf("%s: %s", r.plan.Target, op.Unit.String()))
				}
			}
		}
	}
	if len(found) == 0 {
		return nil
	}
	return errors.New("apply cannot change the CodeQL default setup state yet: " + strings.Join(found, "; "))
}
