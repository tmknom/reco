package observation

import (
	"fmt"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// Environments は、Environment の一覧の全ページを読めた観測で確認できた、存在するすべての Environment である。
type Environments struct {
	// Existing は GitHub が返した順のまま持つ。
	Existing []Environment
}

// Environment は、存在すると確かめた一つの Environment の観測結果である。
type Environment struct {
	ID EnvironmentID
	// Name は GitHub が返した綴りのまま持つ。
	Name string
	// DeploymentBranchPolicyMode は一覧の要素から読むため、観測の範囲によらず持つ。個別パターンを含む値は DeploymentBranchPolicy で読む。
	// 一覧の要素が deployment_branch_policy を含まなければ観測不能で、個別パターンは読まない。
	DeploymentBranchPolicyMode SettingObservation[setting.DeploymentBranchPolicyMode]
	Protection                 EnvironmentProtection
	// UninterpretedProtectionRules は、reco が種類を知らない保護ルールの type を、応答の順に、同じものは最初の一つだけ持つ。
	// 保護設定の値に入れないのは、存在の宣言をした Environment の照合と更新の前後の比較を変えないためで、削除で失われる値の全体を示せるかの判定にだけ使う。
	UninterpretedProtectionRules []UninterpretedPart
	// deploymentPatterns は、方式が selected で、個別パターンを読んだ Environment でだけ読み取った値を持つ。
	// 読み取らなかったのは観測の範囲に含めなかった Environment で、個別パターンが一つもないことや、個別パターンの観測不能とは異なる。
	// 方式と食い違う個別パターンを持たせないよう、WithDeploymentPatterns でだけ持たせる。
	deploymentPatterns reading[SettingObservation[DeploymentPatterns]]
	// variables は、Environment Variables の領域を読み、観測の範囲に含めた Environment でだけ読み取った値を持つ。
	variables reading[Variables]
	// secrets は、削除で失われるものまで読む範囲に含めた Environment でだけ読み取った値を持つ。
	secrets reading[EnvironmentSecrets]
}

// EnvironmentProtection は、Environment の保護設定の観測結果。
// 管理者による迂回のほかは観測結果で持つ。それぞれが、同じ保護ルールのほかの項目と別に観測不能になり得るため。
type EnvironmentProtection struct {
	// WaitTimer はデプロイを待たせる分数。wait_timer の保護ルールがなければ 0 の観測値。
	WaitTimer SettingObservation[int]
	// ReviewerSet は、required_reviewers の保護ルールがなければ空集合の観測値。
	ReviewerSet SettingObservation[setting.ReviewerSet]
	// PreventSelfReview は、required_reviewers の保護ルールがなければ偽の観測値。
	PreventSelfReview SettingObservation[bool]
	// AdminBypass は保護ルールの一覧と別のフィールドから読むため、保護ルールの一覧が返らなくても観測値を持つ。
	AdminBypass bool
}

// DeploymentPatterns は、方式が selected の一つの Environment について、個別パターンの一覧の全ページを読めた観測で確認できた、すべての個別パターンである。
type DeploymentPatterns struct {
	// Existing は GitHub が返した順のまま持つ。
	Existing []setting.DeploymentPattern
	// IDs は個別パターンごとの GitHub の ID。
	IDs map[setting.DeploymentPattern]DeploymentPatternID
}

// EnvironmentSecrets は、Environment Secret の一覧の全ページを読めた観測で確認できた、一つの Environment のすべての Environment Secret である。
// reco は Secret の宣言を受け付けず、Environment の削除で一緒に消えるものを示し、承認のあとに変わっていないかを確かめるためだけに読む。
type EnvironmentSecrets struct {
	// Existing は GitHub が返した順のまま持つ。
	Existing []EnvironmentSecret
}

// EnvironmentSecret は、存在すると確かめた一つの Environment Secret の観測結果である。GitHub は値を返さないため、値を持たない。
type EnvironmentSecret struct {
	// Name は GitHub が返した綴りのまま持つ。
	Name string
	// UpdatedAt は GitHub が返した文字列のまま持つ。登録し直されたかを比べるだけで、時刻として解釈しない。
	UpdatedAt string
}

// DeletedValueObservation は、一つの Environment の削除で失われる値を、示せる（失われる値）か示せない（その理由）かの一方で持つ。
// 示せることと解釈しなかった保護ルールを持つことを同時に成り立たせないため、フィールドを公開しない。
type DeletedValueObservation struct {
	observation   SettingObservation[setting.EnvironmentDeletedValue]
	uninterpreted []UninterpretedPart
}

// EnvironmentID は、GitHub が Environment の実体に付ける ID。同じ名前で作り直すと変わる。
type EnvironmentID int64

// DeploymentPatternID は、GitHub が個別パターンに付ける ID。値の一部ではなく、個別パターンを取り除く要求の宛先に使う。
type DeploymentPatternID int64

// EnvironmentSetting は、Environment の中の一つの設定の観測結果。
// Environment.Settings だけが作り、Environment の中の設定の形の Key と、観測した Environment の綴りの組を保つため、フィールドを公開しない。
type EnvironmentSetting struct {
	environment string
	key         setting.Key
	observation SettingObservation[setting.Value]
}

// WithDeploymentPatterns は、e に、読み取った個別パターンの観測結果 o を持たせた Environment を返す。
// 方式を selected と観測した Environment でだけ持たせられる。ほかの方式や方式の観測不能では、方式と個別パターンが食い違うため止まる。
func (e Environment) WithDeploymentPatterns(o SettingObservation[DeploymentPatterns]) Environment {
	if !e.SelectsDeploymentPatterns() {
		return invariant.Violated[Environment]("observation: environment %q does not select deployment patterns", e.Name)
	}
	e.deploymentPatterns = readingOf(o)
	return e
}

// WithVariables は、e に、読み取った Environment Variable の一覧 v を持たせた Environment を返す。
func (e Environment) WithVariables(v Variables) Environment {
	e.variables = readingOf(v)
	return e
}

// WithSecrets は、e に、読み取った Environment Secret の一覧 s を持たせた Environment を返す。
func (e Environment) WithSecrets(s EnvironmentSecrets) Environment {
	e.secrets = readingOf(s)
	return e
}

// Variables は、読み取った Environment Variable の一覧を返す。読み取らなかった Environment では、変数が一つもないことと取り違えないよう止まる。
func (e Environment) Variables() Variables {
	return e.variables.get(fmt.Sprintf("variables of environment %q", e.Name))
}

// Secrets は、読み取った Environment Secret の一覧を返す。読み取らなかった Environment では、Secret が一つもないことと取り違えないよう止まる。
func (e Environment) Secrets() EnvironmentSecrets {
	return e.secrets.get(fmt.Sprintf("secrets of environment %q", e.Name))
}

// Settings は、その Environment の中の設定の観測結果を、setting.EnvironmentSettingUnits の並びで返す。
func (e Environment) Settings() []EnvironmentSetting {
	keys := setting.EnvironmentSettingUnits()
	settings := make([]EnvironmentSetting, len(keys))
	for i, key := range keys {
		settings[i] = EnvironmentSetting{environment: e.Name, key: key, observation: e.Setting(key)}
	}
	return settings
}

// Setting は、その Environment の中の設定 key の観測結果を返す。
// 保護ルールがなければ、自己承認の禁止と管理者による迂回は false、待機時間は 0 分の観測値になる。
func (e Environment) Setting(key setting.Key) SettingObservation[setting.Value] {
	switch key {
	case setting.EnvironmentDeploymentBranchPolicy:
		return Convert(e.DeploymentBranchPolicy(), setting.DeploymentBranchPolicyValue)
	case setting.EnvironmentReviewerSet:
		return Convert(e.Protection.ReviewerSet, setting.ReviewerSetValue)
	case setting.EnvironmentPreventSelfReview:
		return Convert(e.Protection.PreventSelfReview, setting.BoolValue)
	case setting.EnvironmentWaitTimer:
		return Convert(e.Protection.WaitTimer, setting.WaitTimerValue)
	case setting.EnvironmentAdminBypass:
		return Observed(setting.BoolValue(e.Protection.AdminBypass))
	case setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch,
		setting.SquashMergeCommit, setting.MergeCommit, setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired, setting.Description,
		setting.Homepage, setting.Topics, setting.IsTemplate, setting.HasPullRequests, setting.PullRequestCreation, setting.DefaultBranch, setting.ActionsEnabled,
		setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired, setting.DefaultWorkflowPermissions, setting.CanApprovePullRequestReviews,
		setting.ActionsAccessLevel, setting.ForkPullRequestApproval, setting.PrivateForkPullRequestWorkflows, setting.RetentionDays, setting.OIDCSubject,
		setting.RepositoryVariable, setting.DependabotAlerts, setting.DependabotSecurityUpdates, setting.SecretScanningEnabled, setting.RepositoryPushProtection,
		setting.PrivateVulnerabilityReportingEnabled, setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite,
		setting.DefaultSetupThreatModel, setting.EnvironmentResource, setting.EnvironmentVariable, setting.RulesetResource:
		return invariant.Violated[SettingObservation[setting.Value]]("observation: %s is not a setting in environment %q", key, e.Name)
	}
	return invariant.UnhandledCase[SettingObservation[setting.Value]](key)
}

// DeploymentBranchPolicy は、デプロイ元制限の観測結果を返す。方式が selected なら、読んだ個別パターンを読んだ順で含む。
// 方式が selected で個別パターンが観測不能なら、方式と個別パターンの組を同じ理由の観測不能にする。方式だけの値は、個別パターンのない宣言と同じ値に読めるため。
func (e Environment) DeploymentBranchPolicy() SettingObservation[setting.DeploymentBranchPolicy] {
	mode, ok := e.DeploymentBranchPolicyMode.Value()
	if !ok {
		return Unavailable[setting.DeploymentBranchPolicy](e.DeploymentBranchPolicyMode.UnavailableReason())
	}
	if mode != setting.DeploymentBranchPolicySelected {
		return Observed(setting.DeploymentBranchPolicyOf(mode))
	}
	observation := e.readDeploymentPatterns()
	patterns, ok := observation.Value()
	if !ok {
		return Unavailable[setting.DeploymentBranchPolicy](observation.UnavailableReason())
	}
	return Observed(setting.SelectedDeploymentBranchPolicy(patterns.Existing))
}

// DeletedValue は、削除で失われる値を示せるか示せないかを返す。担当者は観測した login を持つ。
// 知らない種類の保護ルールがあれば、削除がその保護ルールも消すことを値で示せないため、値を返さずにその保護ルールを返し、理由を解釈しない部分にする。
// そうでなく、中の設定のどれかが観測不能なら、値を返さず、失われる値の並び（デプロイ元制限、担当者の集合、自己承認の禁止、待機時間）で最初に観測不能だった設定の理由を返す。
// 観測不能を方式だけの値、空集合、false、0 で埋めると、失われる値を少なく示すため。
// 方式が selected で個別パターンを読んでいなければ、DeploymentBranchPolicy と同じく止まる。
func (e Environment) DeletedValue() DeletedValueObservation {
	if len(e.UninterpretedProtectionRules) > 0 {
		return DeletedValueObservation{
			observation:   Unavailable[setting.EnvironmentDeletedValue](UnverifiableUninterpretedParts),
			uninterpreted: e.UninterpretedProtectionRules,
		}
	}
	deploymentBranchPolicyObservation := e.DeploymentBranchPolicy()
	deploymentBranchPolicy, ok := deploymentBranchPolicyObservation.Value()
	if !ok {
		return unshownDeletedValue(deploymentBranchPolicyObservation.UnavailableReason())
	}
	reviewerSet, ok := e.Protection.ReviewerSet.Value()
	if !ok {
		return unshownDeletedValue(e.Protection.ReviewerSet.UnavailableReason())
	}
	preventSelfReview, ok := e.Protection.PreventSelfReview.Value()
	if !ok {
		return unshownDeletedValue(e.Protection.PreventSelfReview.UnavailableReason())
	}
	waitTimer, ok := e.Protection.WaitTimer.Value()
	if !ok {
		return unshownDeletedValue(e.Protection.WaitTimer.UnavailableReason())
	}
	return DeletedValueObservation{observation: Observed(setting.EnvironmentDeletedValue{
		DeploymentBranchPolicy: deploymentBranchPolicy,
		ReviewerSet:            reviewerSet,
		PreventSelfReview:      preventSelfReview,
		WaitTimer:              waitTimer,
		AdminBypass:            e.Protection.AdminBypass,
	})}
}

// DeploymentPatternID は、読んだ個別パターン pattern の ID を返す。方式が selected と観測できなかったか、個別パターンが観測不能か、pattern を読んでいなければ偽を返す。
func (e Environment) DeploymentPatternID(pattern setting.DeploymentPattern) (DeploymentPatternID, bool) {
	if !e.SelectsDeploymentPatterns() {
		return 0, false
	}
	// 観測不能なら Value はゼロ値を返し、ID を持たないため偽になる。取り除く更新操作は、変更前提が先に不成立になり到達しない
	patterns, _ := e.readDeploymentPatterns().Value()
	id, ok := patterns.IDs[pattern]
	return id, ok
}

// SelectsDeploymentPatterns は、方式を selected と観測したときだけ真を返す。方式が観測不能なら、個別パターンを持つかが分からないため偽を返す。
func (e Environment) SelectsDeploymentPatterns() bool {
	mode, ok := e.DeploymentBranchPolicyMode.Value()
	return ok && mode == setting.DeploymentBranchPolicySelected
}

// readDeploymentPatterns は、方式が selected の Environment の個別パターンの観測結果を返す。
// 観測の範囲に含めなかった Environment は、個別パターンが一つもないことや観測不能と取り違えないよう止まる（ドメインモデルの存在の観測）。
func (e Environment) readDeploymentPatterns() SettingObservation[DeploymentPatterns] {
	return e.deploymentPatterns.get(fmt.Sprintf("deployment patterns of environment %q", e.Name))
}

// Value は、削除で失われる値を示せるときにその値を返す。示せなければ偽を返す。
func (o DeletedValueObservation) Value() (setting.EnvironmentDeletedValue, bool) {
	return o.observation.Value()
}

// UnavailableReason は、削除で失われる値を示せない理由を返す。示せるとき、およびゼロ値では止まる。
func (o DeletedValueObservation) UnavailableReason() UnavailableReason {
	return o.observation.UnavailableReason()
}

// UninterpretedProtectionRules は、示せない理由が知らない種類の保護ルールのときだけ、その保護ルールを観測の並びで返す。ほかは nil を返す。
func (o DeletedValueObservation) UninterpretedProtectionRules() []UninterpretedPart {
	return o.uninterpreted
}

// EnvironmentName は、設定が属する Environment の名前を、GitHub が返した綴りのまま返す。
func (s EnvironmentSetting) EnvironmentName() string {
	return s.environment
}

// Key は、設定の Key を返す。Environment の中の設定の形である。
func (s EnvironmentSetting) Key() setting.Key {
	return s.key
}

// Observation は、設定の観測結果を返す。
func (s EnvironmentSetting) Observation() SettingObservation[setting.Value] {
	return s.observation
}

// Lookup は、同一性を判定できる名前 name の Environment を、一覧の全体と突き合わせて引く。
// 同じ名前の要素が二つ以上ないことは、一覧を読んだ GitHub Access が取得契約として確かめている。
func (e Environments) Lookup(name setting.EnvironmentName) EnvironmentObservation {
	return EnvironmentObservation{lookupResource(e.Existing, func(env Environment) string { return env.Name }, name.Compare)}
}

// unshownDeletedValue は、中の設定が reason で観測不能なため、削除で失われる値を示せない観測結果を返す。
func unshownDeletedValue(reason UnavailableReason) DeletedValueObservation {
	return DeletedValueObservation{observation: Unavailable[setting.EnvironmentDeletedValue](reason)}
}
