package changeplanview

import (
	"github.com/tmknom/reco/internal/setting"
)

// refName は、include と exclude を持つ対象の条件を作る。宣言の値は必ず ref_name を持つ。
func refName(include, exclude []string) setting.RulesetConditions {
	return setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: include, Exclude: exclude}}
}
