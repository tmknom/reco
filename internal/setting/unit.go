package setting

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
)

// Unit は管理の単位の識別。リポジトリ設定は Key だけで定まり、リポジトリリソースに関わる管理の単位は、
// 形を表す Key とリポジトリリソースの名前の組で定まる (アーキテクチャ設計の package の分け方)。
// 変更に伴う副作用が及ぶ、その変更計画で宣言されていない設定 (CodeQL Default setup の解析する言語など) も、変更前提で比べるためにこの識別で指す。
// Environment か Ruleset の名前を持つ単位どうしでは、== は綴りの違う同じリポジトリリソースを別の単位とするため、同じ管理の単位かは Same で判定する。
// 形ごとのコンストラクタだけで作り、Key の形と名前の有無が食い違う識別を作れなくする。
type Unit struct {
	key         Key
	environment EnvironmentName
	variable    VariableName
	ruleset     RulesetName
}

// RepositorySettingUnit は、リポジトリ設定 key の管理の単位を返す。
// 定義にない Key は通す。定義にない Key を止めるのは、Key を列挙する switch の網羅の責務のため。
func RepositorySettingUnit(key Key) Unit {
	if slices.Contains(Keys(), key) && (key.HasEnvironmentName() || key.HasVariableName() || key.HasRulesetName()) {
		return invariant.Violated[Unit]("setting: %q is not a repository setting", key)
	}
	return Unit{key: key}
}

// EnvironmentUnit は、Environment name そのものの管理の単位を返す。
func EnvironmentUnit(name EnvironmentName) Unit {
	return Unit{key: EnvironmentResource, environment: requireName(name, EnvironmentResource)}
}

// EnvironmentSettingUnit は、Environment name の中の設定 key の管理の単位を返す。
func EnvironmentSettingUnit(key Key, name EnvironmentName) Unit {
	if !slices.Contains(EnvironmentSettingUnits(), key) {
		return invariant.Violated[Unit]("setting: %q is not a setting in an environment", key)
	}
	return Unit{key: key, environment: requireName(name, key)}
}

// RepositoryVariableUnit は、Repository Variable name そのものの管理の単位を返す。
func RepositoryVariableUnit(name VariableName) Unit {
	return Unit{key: RepositoryVariable, variable: requireName(name, RepositoryVariable)}
}

// EnvironmentVariableUnit は、Environment environment に属する Environment Variable name そのものの管理の単位を返す。
func EnvironmentVariableUnit(environment EnvironmentName, name VariableName) Unit {
	return Unit{key: EnvironmentVariable, environment: requireName(environment, EnvironmentVariable), variable: requireName(name, EnvironmentVariable)}
}

// RulesetUnit は、Ruleset name そのものの管理の単位を返す。
func RulesetUnit(name RulesetName) Unit {
	return Unit{key: RulesetResource, ruleset: requireName(name, RulesetResource)}
}

// Key は、管理の単位の Key を返す。リポジトリリソースに関わる管理の単位では形を表す。
func (u Unit) Key() Key {
	return u.key
}

// Environment は、Environment の名前を返す。Key が Environment か、Environment に属する Environment Variable の形でなければゼロ値を返す。
func (u Unit) Environment() EnvironmentName {
	return u.environment
}

// Variable は、Variable の名前を返す。Key が Repository Variable か Environment Variable の形でなければゼロ値を返す。
func (u Unit) Variable() VariableName {
	return u.variable
}

// Ruleset は、Ruleset の名前を返す。Key が Ruleset の形でなければゼロ値を返す。
func (u Unit) Ruleset() RulesetName {
	return u.ruleset
}

// Same は、u と other が同じ管理の単位かを返す。
// Environment と Ruleset の名前は、GitHub が同じリポジトリリソースとみなす名前どうしを同じ単位にするため、EqualFold で比べる。
// 変数の名前は英小文字を含まないため、== で比べれば足りる。
func (u Unit) Same(other Unit) bool {
	return u.key == other.key && u.environment.EqualFold(other.environment) && u.variable == other.variable &&
		u.ruleset.EqualFold(other.ruleset)
}

// String は、表示に示す設定の名前の形で識別を返す。
func (u Unit) String() string {
	switch u.key {
	case EnvironmentResource:
		return "environments." + u.environment.String()
	case EnvironmentDeploymentBranchPolicy:
		return "environments." + u.environment.String() + ".deployment_branch_policy"
	case EnvironmentReviewerSet:
		return "environments." + u.environment.String() + ".reviewers"
	case EnvironmentPreventSelfReview:
		return "environments." + u.environment.String() + ".prevent_self_review"
	case EnvironmentWaitTimer:
		return "environments." + u.environment.String() + ".wait_timer"
	case EnvironmentAdminBypass:
		return "environments." + u.environment.String() + ".can_admins_bypass"
	case EnvironmentVariable:
		return "environments." + u.environment.String() + ".variables." + u.variable.String()
	case RepositoryVariable:
		return "actions.variables." + u.variable.String()
	case RulesetResource:
		return "rulesets." + u.ruleset.String()
	default:
		return string(u.key)
	}
}

// requireName は、名前を持つ形 key の管理の単位に渡された name を返す。
// ゼロ値の名前は公開の API で作れ、名前のない形になるため止まる。
func requireName[N comparable](name N, key Key) N {
	var zero N
	if name == zero {
		return invariant.Violated[N]("setting: unit of %q has no name", key)
	}
	return name
}
