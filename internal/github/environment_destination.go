package github

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// EnvironmentDestination は、Environment への更新要求の宛先の名前 (Environments の設計の更新方式)。
// 宣言の名前は "." と ".." を許さず、観測の綴りは宣言の名前と英字の大文字小文字だけが違うものを選ぶため、
// ゼロ値でない宣言の名前から作る宛先は、いつも1つのパス要素として送れる。
// 宣言の名前の検証を経ない宛先を作れないよう、フィールドを公開せず、EnvironmentDestinationOf でだけ作る。
type EnvironmentDestination struct {
	name string
}

// EnvironmentDestinationOf は、観測した Environment の一覧 environments から、宣言の名前 name の Environment への更新要求の宛先を返す。
// 存在する Environment は更新直前の観測の綴りで、存在しない Environment は宣言の綴りで示す。
func EnvironmentDestinationOf(environments observation.Environments, name setting.EnvironmentName) EnvironmentDestination {
	if existing, ok := environments.Lookup(name).Existing(); ok {
		return EnvironmentDestination{name: existing.Name}
	}
	return EnvironmentDestination{name: name.String()}
}
