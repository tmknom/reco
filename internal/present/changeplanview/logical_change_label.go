package changeplanview

import (
	"strings"

	"github.com/tmknom/reco/internal/setting"
)

// LogicalChangeLabel は、管理の単位 units をまとめた論理的な設定変更を示す名前を返す。
func LogicalChangeLabel(units []setting.Unit) string {
	names := make([]string, len(units))
	for i, unit := range units {
		names[i] = unit.String()
	}
	return strings.Join(names, " + ")
}
