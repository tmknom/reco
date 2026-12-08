package changeplan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// LogicalChange は、承認の対象になる論理的な設定変更。
// 実行は承認した変更内容だけを使い、設定宣言を読み直さずに変更前提と期待状態を確かめる。
type LogicalChange struct {
	// ManagedSettings は、まとめた管理設定を期待値とともに、管理設定ごとに一つずつ、計画の並びで持つ。一つ以上を持つ。
	// 期待値の全体が、この論理的な設定変更の期待状態 (リポジトリの期待状態 configuration.DesiredState の一部) になる。
	ManagedSettings []configuration.ManagedSetting
	// Operations は構成する更新操作を実行順に並べたもの。一つ以上を持つ。
	Operations []UpdateOperation
	// SideEffectSettings は、変更に伴う副作用として提示した設定のうち reco が観測するもの。Environment の中の設定は、その Environment の名前を持つ単位で持つ。
	// 承認した変化のため、同じ更新エンドポイントの設定でも変更対象外の設定に数えない。
	SideEffectSettings []setting.Unit
}

// UpdateOperation は、論理的な設定変更を構成する更新操作について、承認の対象になる内容。
// 送る内容のフィールドは Kind ごとに決まり、その種類が送らないフィールドはゼロ値にする。
type UpdateOperation struct {
	Kind UpdateOperationKind
	// Unit は、この更新操作が更新要求を送る先の管理の単位。MergeMethodsUpdate と DefaultSetupUpdate では、送る管理設定の先頭である。
	Unit setting.Unit
	// Value は、SettingUpdate が送る設定の値と、Repository Variable と Environment Variable の作成と値の変更が送る変数の値と、Ruleset の作成と値の変更が送る Ruleset の値と、
	// ReviewerSetUpdate が送る担当者の集合と、PreventSelfReviewUpdate、WaitTimerUpdate、AdminBypassUpdate が送る値。
	// 変数、Ruleset、Environment の削除は値を送らず、ゼロ値である。
	Value setting.Value
	// Mode は、EnvironmentCreationWithMode と DeploymentBranchPolicyModeUpdate が送るデプロイ元制限の方式。
	Mode setting.DeploymentBranchPolicyMode
	// Pattern は、DeploymentPatternAddition と DeploymentPatternRemoval が加えるか取り除く個別パターン。
	Pattern setting.DeploymentPattern
	// Settings は、MergeMethodsUpdate と DefaultSetupUpdate が一つの更新要求で送る管理設定とその値を、計画の並びで持つ。
	Settings []configuration.ManagedSetting
	// PreconditionBases は、この更新操作の変更前提の基準。変わっていたことを報告するときに優先する順に並べる。
	PreconditionBases []PreconditionBasis
}

// UpdateOperationKind は、更新操作の種類。送る更新要求の形と、リポジトリリソースを作るかどうかで分ける。
// EnvironmentCreationWithMode と DeploymentBranchPolicyModeUpdate は同じ形の要求を送るが、作成かどうかで変更前提の基準、表示、失敗の示し方が変わるため分ける。
type UpdateOperationKind int

// ゼロ値をいずれかの種類と取り違えないよう 1 から始める。
const (
	// SettingUpdate は、リポジトリ設定の値をその更新エンドポイントへ送る。
	SettingUpdate UpdateOperationKind = iota + 1
	// MergeMethodsUpdate は、マージ方式の値を一つの更新要求でまとめて送る。
	MergeMethodsUpdate
	// EnvironmentCreation は、デプロイ元制限を送らずに Environment を作る。
	EnvironmentCreation
	// EnvironmentCreationWithMode は、デプロイ元制限の方式を送って Environment を作る。
	EnvironmentCreationWithMode
	// DeploymentBranchPolicyModeUpdate は、存在する Environment のデプロイ元制限の方式を送る。
	DeploymentBranchPolicyModeUpdate
	// DeploymentPatternAddition は、個別パターンを一つ加える。
	DeploymentPatternAddition
	// DeploymentPatternRemoval は、個別パターンを一つ取り除く。
	DeploymentPatternRemoval
	// ReviewerSetUpdate は、Environment の担当者の集合を送る。
	ReviewerSetUpdate
	// PreventSelfReviewUpdate は、Environment の自己承認の禁止を送る。
	PreventSelfReviewUpdate
	// WaitTimerUpdate は、Environment のデプロイの待機時間を送る。
	WaitTimerUpdate
	// AdminBypassUpdate は、Environment の管理者による迂回を送る。
	AdminBypassUpdate
	// RepositoryVariableCreation は、Repository Variable を名前と値で作る。
	RepositoryVariableCreation
	// RepositoryVariableValueUpdate は、存在する Repository Variable の値だけを変える。
	RepositoryVariableValueUpdate
	// RepositoryVariableDeletion は、存在する Repository Variable を消す。値を送らない。
	RepositoryVariableDeletion
	// EnvironmentVariableCreation は、Environment Variable を名前と値で作る。宛先が Environment の名前を含むため Repository Variable と分ける。
	EnvironmentVariableCreation
	// EnvironmentVariableValueUpdate は、存在する Environment Variable の値だけを変える。
	EnvironmentVariableValueUpdate
	// EnvironmentVariableDeletion は、存在する Environment Variable を消す。値を送らない。
	EnvironmentVariableDeletion
	// RulesetCreation は、Ruleset を名前と値で作る。
	RulesetCreation
	// RulesetValueUpdate は、存在する Ruleset の値を置き換える。
	RulesetValueUpdate
	// RulesetDeletion は、存在する Ruleset を消す。値を送らない。
	RulesetDeletion
	// EnvironmentDeletion は、存在する Environment を、中の設定と属する変数と Secret ごと消す。値を送らない。
	EnvironmentDeletion
	// DefaultSetupUpdate は、CodeQL Default setup の設定の値を一つの更新要求でまとめて送る。
	DefaultSetupUpdate
)

// PreconditionBasis は、変更前提の基準で、関係する現在値に当たる設定と、その承認時に予定した値の組。
type PreconditionBasis struct {
	Unit setting.Unit
	// AnticipatedValue は、承認時に予定した値。リポジトリリソースそのものでは、存在すること (値を伴う) か存在しないことである。
	AnticipatedValue AnticipatedValue
	// EnvironmentIdentityBasis は、Environment が存在すると予定したときに、存在に加えて確かめる同一性の基準。ほかではゼロ値。
	EnvironmentIdentityBasis EnvironmentIdentityBasis
	// RulesetIdentityBasis は、Ruleset が存在すると予定したときに、存在と値に加えて確かめる同一性の基準。ほかではゼロ値。
	RulesetIdentityBasis RulesetIdentityBasis
	// AnticipatedEnvironmentDeletionLoss は、Environment の削除の基準でだけ持つ、承認の前に示した削除で失われるもの。ほかでは nil。
	AnticipatedEnvironmentDeletionLoss *EnvironmentDeletionLoss
	// AnticipatedExistingBranch は、デフォルトブランチの基準でだけ持つ、承認時に存在すると予定したブランチ (宣言したブランチ) の名前。ほかでは空文字列。
	// 計画時に存在を確かめて適用可能と判断したため、承認のあとに消えていれば更新しない (General の設計の論理的な設定変更と更新操作)。
	AnticipatedExistingBranch string
}

// Units は、c が変える管理設定の管理の単位を、期待状態の並びで返す。
func (c LogicalChange) Units() []setting.Unit {
	units := make([]setting.Unit, len(c.ManagedSettings))
	for i, desired := range c.ManagedSettings {
		units[i] = desired.Unit
	}
	return units
}

// SettingsToChange は、ドメインモデルの「論理的な設定変更が変える設定」を返す。変更対象外の設定から除く範囲の一つである (ExcludedFromOutsideSettings)。
// Units の管理の単位に、その期待値が含む状態の設定を足したもの。
func (c LogicalChange) SettingsToChange() []setting.Unit {
	units := c.Units()
	if slices.Contains(units, setting.RepositorySettingUnit(setting.AllowedActions)) {
		units = append(units, setting.RepositorySettingUnit(setting.ActionsEnabled))
	}
	return units
}

// ExcludedFromOutsideSettings は、更新エンドポイントで reco が観測する設定のうち、変更対象外の設定から除くものを返す。
// 論理的な設定変更が変える設定と、副作用として提示した設定である (ドメインモデルの変更対象外の設定)。
func (c LogicalChange) ExcludedFromOutsideSettings() []setting.Unit {
	return append(c.SettingsToChange(), c.SideEffectSettings...)
}

// ReflectsAfterProcessing は、この更新操作が、GitHub が受け付けたあとも処理を続け、その処理が終わるまで取得の結果に値を反映しない更新操作かを返す
// (ドメインモデルの現在状態・観測結果・観測失敗)。当たるのは、Default setup の状態の下位の設定のどれかを送る更新操作である (Security の設計の更新方式)。
func (o UpdateOperation) ReflectsAfterProcessing() bool {
	switch o.Kind {
	case DefaultSetupUpdate:
		return slices.ContainsFunc(o.Settings, func(s configuration.ManagedSetting) bool {
			return s.Unit.Key().IsUnderDefaultSetupState()
		})
	case SettingUpdate, MergeMethodsUpdate,
		EnvironmentCreation, EnvironmentCreationWithMode, DeploymentBranchPolicyModeUpdate,
		DeploymentPatternAddition, DeploymentPatternRemoval, ReviewerSetUpdate, PreventSelfReviewUpdate, WaitTimerUpdate, AdminBypassUpdate,
		RepositoryVariableCreation, RepositoryVariableValueUpdate, RepositoryVariableDeletion,
		EnvironmentVariableCreation, EnvironmentVariableValueUpdate, EnvironmentVariableDeletion,
		RulesetCreation, RulesetValueUpdate, RulesetDeletion, EnvironmentDeletion:
		return false
	}
	return invariant.UnhandledCase[bool](o.Kind)
}

// CreatesEnvironment は、この更新操作が Environment の作成かを返す。
func (o UpdateOperation) CreatesEnvironment() bool {
	switch o.Kind {
	case EnvironmentCreation, EnvironmentCreationWithMode:
		return true
	case SettingUpdate, MergeMethodsUpdate, DefaultSetupUpdate, DeploymentBranchPolicyModeUpdate,
		DeploymentPatternAddition, DeploymentPatternRemoval, ReviewerSetUpdate, PreventSelfReviewUpdate, WaitTimerUpdate, AdminBypassUpdate,
		RepositoryVariableCreation, RepositoryVariableValueUpdate, RepositoryVariableDeletion,
		EnvironmentVariableCreation, EnvironmentVariableValueUpdate, EnvironmentVariableDeletion,
		RulesetCreation, RulesetValueUpdate, RulesetDeletion, EnvironmentDeletion:
		return false
	}
	return invariant.UnhandledCase[bool](o.Kind)
}

// Endpoint は、この更新操作が更新要求を送る更新エンドポイントを、setting.UpdateEndpoint の値として表しているときだけ、それと真を返す。
// 値として表すのは、リポジトリ設定の更新エンドポイントと、Environment の PUT と個別パターンを加える・取り除く更新エンドポイントである。
// 変数、Ruleset、Environment の削除の更新エンドポイントは値として表さず偽を返す。そこで reco が観測するのは宛先のリポジトリリソースとそれに属するものだけで、
// 論理的な設定変更が変えるか、削除で失われると示したものであり、変更対象外の設定を決めるために引く必要がないため。
// 更新要求を持たない設定は UpdateEndpointOf で止まる。
func (o UpdateOperation) Endpoint() (setting.UpdateEndpoint, bool) {
	switch o.Kind {
	case SettingUpdate, MergeMethodsUpdate, DefaultSetupUpdate:
		return setting.UpdateEndpointOf(o.Unit.Key()), true
	case EnvironmentCreation, EnvironmentCreationWithMode, DeploymentBranchPolicyModeUpdate,
		ReviewerSetUpdate, PreventSelfReviewUpdate, WaitTimerUpdate, AdminBypassUpdate:
		return setting.EnvironmentEndpoint(o.Unit.Environment()), true
	case DeploymentPatternAddition:
		return setting.DeploymentPatternAdditionEndpoint(o.Unit.Environment()), true
	case DeploymentPatternRemoval:
		return setting.DeploymentPatternRemovalEndpoint(o.Unit.Environment()), true
	case RepositoryVariableCreation, RepositoryVariableValueUpdate, RepositoryVariableDeletion,
		EnvironmentVariableCreation, EnvironmentVariableValueUpdate, EnvironmentVariableDeletion,
		RulesetCreation, RulesetValueUpdate, RulesetDeletion, EnvironmentDeletion:
		return setting.UpdateEndpoint{}, false
	}
	return invariant.UnhandledCase[setting.UpdateEndpoint](o.Kind), false
}

// RepositoryChanges は、一つの対象リポジトリのリポジトリの計画と、その論理的な設定変更の実行順の並び。承認の対象を対象リポジトリごとに分けたもの。
// 変更不要の対象リポジトリは Changes が空になる。
type RepositoryChanges struct {
	Plan    RepositoryPlan
	Changes []LogicalChange
}

// ChangesToApprove は、変更計画から承認の対象を導く。
// 適用不能な変更予定があれば、利用者がすべてを直せるよう、変更計画の全体から挙げた ErrNotApplicable を包む error を返す。ほかの error は返さない。
// 戻り値は Repositories と同じ長さ、同じ並びで、変更不要の対象リポジトリも Changes が空の要素として含む。
// INV-002 のため、先の対象リポジトリを更新したあとではなく、承認を求める前にすべての対象リポジトリを導き切る。
func (p Plan) ChangesToApprove() ([]RepositoryChanges, error) {
	if err := p.notApplicableError(); err != nil {
		return nil, err
	}
	repositories := make([]RepositoryChanges, len(p.Repositories))
	for i, r := range p.Repositories {
		repositories[i] = RepositoryChanges{Plan: r, Changes: r.logicalChanges()}
	}
	return repositories, nil
}

// HasNotApplicableChanges は、変更計画が適用不能な変更予定を持つかを返す。
// 表示が適用不能を示す条件と、ChangesToApprove が ErrNotApplicable を返す条件を食い違わせないため、同じ notApplicableError から導く。
// ChangesToApprove と違い論理的な設定変更を導かないため、不変条件が破れた変更計画でも止まらない。
func (p Plan) HasNotApplicableChanges() bool {
	return p.notApplicableError() != nil
}

// notApplicableError は、変更計画の適用不能な変更予定を、変更計画の並びで対象と設定を挙げた error を返す。なければ nil を返す。
// 理由の文言は変更計画の表示が持ち、利用者は表示の Applicability: の行で読むため、error には含めない。
func (p Plan) notApplicableError() error {
	var found []string
	for _, r := range p.Repositories {
		for _, s := range r.NotApplicableChanges() {
			found = append(found, fmt.Sprintf("%s: %s is not applicable", r.Target, s.Unit.String()))
		}
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrNotApplicable, strings.Join(found, "; "))
}

// logicalChanges は、変更予定から論理的な設定変更を、executionOrder の実行順で導く。
// すべての変更予定が適用可能であることは、呼び出し側が確かめる。
// 副作用を伴う変更予定の更新操作は、副作用として提示した設定のうち reco が観測するものを必ず基準に載せる (sideEffectBases)。載せずに受け付けると承認の前に示していない値を失わせ得るため。
// 遷移先が selected のポリシーの変更予定と、選択方式の Actions 許可条件の比較不能な変更予定は、ポリシーの位置で一つの論理的な設定変更にまとめ、
// ポリシー、許可条件の順に二つの更新操作で実現する。
// マージ方式の変更予定は、最初のマージ方式の位置で一つの論理的な設定変更にまとめる (mergeMethodsChange)。CodeQL Default setup の変更予定も同じく、最初の位置でまとめる (defaultSetupChange)。
// 対にならない形は、設定宣言の組み合わせの規則と観測の取得条件のどちらかが破れたときにしか生じないため止まる。
// Actions の有効状態と Actions 許可ポリシーの計画が、照合結果によらず同じリポジトリの計画に並ぶ形も、
// 設定宣言の組み合わせの規則が破れたときにしか生じないため止まる。
// 有効状態の変更予定とポリシーの組を実行すると、有効状態の更新操作が無効にする前のポリシーで Actions を有効にし、宣言していない状態を残し得るため。
func (r RepositoryPlan) logicalChanges() []LogicalChange {
	_, hasEnabled := r.settingPlanOf(setting.RepositorySettingUnit(setting.ActionsEnabled))
	if _, hasPolicy := r.settingPlanOf(setting.RepositorySettingUnit(setting.AllowedActions)); hasEnabled && hasPolicy {
		return invariant.Violated[[]LogicalChange]("changeplan: plans of %s and %s are in the same repository plan", setting.ActionsEnabled, setting.AllowedActions)
	}
	criteria, paired := r.criteriaFollowingPolicy()
	var changes []LogicalChange
	mergeMethodsBundled, defaultSetupBundled := false, false
	for _, s := range r.executionOrder() {
		switch {
		case !s.IsPlannedChange():
			continue
		case slices.Contains(setting.MergeMethods(), s.Unit.Key()):
			if !mergeMethodsBundled {
				changes = append(changes, mergeMethodsChange(r.Settings))
				mergeMethodsBundled = true
			}
			continue
		case s.Unit.Key().Area() == setting.AreaCodeScanningDefaultSetup:
			if !defaultSetupBundled {
				changes = append(changes, defaultSetupChange(r.Settings))
				defaultSetupBundled = true
			}
			continue
		case s.Unit.Key() == setting.SelectedActions && s.Judgment.Result() == NotComparable:
			if !paired {
				return invariant.Violated[[]LogicalChange]("changeplan: %s is not comparable without a policy change to selected", s.Unit.Key())
			}
			continue
		case s.Unit.Key().Area() == setting.AreaEnvironments:
			if change, ok := r.environmentChangeOf(s); ok {
				changes = append(changes, change)
			}
			continue
		case s.Unit.Key() == setting.EnvironmentVariable:
			// Environment の作成とまとめず、変数ごとに一つの論理的な設定変更にする (Environments の設計の論理的な設定変更と更新操作)
			if operation, ok := r.environmentVariableOperationOf(s); ok {
				changes = append(changes, LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}, Operations: []UpdateOperation{operation}})
			}
			continue
		case s.Unit.Key() == setting.RulesetResource:
			changes = append(changes, rulesetChangeOf(s))
			continue
		}
		operation := operationOf(s)
		switch {
		case s.Unit.Key() == setting.SHAPinningRequired:
			operation = shaPinningRequiredOperationOf(s)
		case s.Unit.Key() == setting.RepositoryVariable:
			operation = variableOperationOf(s, AnticipateUnchanged(s.Observed))
		case s.Unit.Key() == setting.RepositoryPushProtection && s.Desired.Bool():
			// GitHub は Secret scanning が無効のあいだ、有効にする更新に成功を応答して値を変えないため、更新直前に有効と確かめる。
			// 計画時に無効だった場合は、先行する Secret scanning の変更が有効にすることが予定どおりの変化である
			operation.PreconditionBases = append(operation.PreconditionBases, PreconditionBasis{
				Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled), AnticipatedValue: AnticipateValue(setting.BoolValue(true)),
			})
		}
		change := LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}, Operations: []UpdateOperation{operation}, SideEffectSettings: sideEffectSettingsOf(s),
		}
		if targetsSelectedPolicy(s) {
			if !paired {
				return invariant.Violated[[]LogicalChange]("changeplan: %s to selected has no not-comparable %s to follow", s.Unit.Key(), setting.SelectedActions)
			}
			change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: criteria.Unit, Desired: criteria.Desired})
			// 2つ目の承認時に予定した値は、1つ目による予定どおりの変化を反映したポリシーである
			change.Operations = append(change.Operations, UpdateOperation{
				Kind: SettingUpdate, Unit: criteria.Unit, Value: criteria.Desired,
				PreconditionBases: []PreconditionBasis{{Unit: s.Unit, AnticipatedValue: AnticipateValue(s.Desired)}},
			})
		}
		changes = append(changes, change)
	}
	for _, change := range changes {
		checkBeforeApproval(change)
	}
	return changes
}

// checkBeforeApproval は、change を承認の前に、承認のあと先行する変更を送ってから止まらずに実行できる形かを確かめ、できなければ止まる。
// 期待状態のない論理的な設定変更は更新後に何も確かめずに完了になり、変更前提の基準のない更新操作は何も確かめずに送られるため、
// apply はどちらも書き込みのあとで止まる。
func checkBeforeApproval(change LogicalChange) {
	if len(change.ManagedSettings) == 0 {
		invariant.Violated[struct{}]("changeplan: logical change has no desired state to confirm")
	}
	for _, operation := range change.Operations {
		if len(operation.PreconditionBases) == 0 {
			invariant.Violated[struct{}]("changeplan: %s has no precondition basis to check before the update", operation.Unit.String())
		}
		checkUpdateEndpoint(operation)
	}
}

// executionOrder は、管理設定の計画を論理的な設定変更の実行順に並べて返す。基本は計画の並び (変更予定の表示順) である。
// 設定の依存関係ごとに、前提の設定の期待値が無効のときだけ、前提の設定より後ろにある依存する設定の計画をその直前に移す。
// 先に前提の設定を無効にすると、GitHub が依存する設定も無効にし、その変更前提が成り立たなくなるため。
// 前提の設定がすでに無効で一致しているなら、依存する設定の変更予定は、有効にする向きが適用不能でこの並びまで届かず、
// 無効にする向きはすでに無効のため変更予定にならない。
func (r RepositoryPlan) executionOrder() []SettingPlan {
	ordered := r.Settings
	for _, d := range setting.Dependencies() {
		prerequisite := slices.IndexFunc(ordered, func(s SettingPlan) bool { return s.Unit.Key() == d.Prerequisite })
		dependent := slices.IndexFunc(ordered, func(s SettingPlan) bool { return s.Unit.Key() == d.Dependent })
		if prerequisite < 0 || dependent < prerequisite || ordered[prerequisite].Desired.Bool() {
			continue
		}
		moved := ordered[dependent]
		ordered = slices.Insert(slices.Delete(slices.Clone(ordered), dependent, dependent+1), prerequisite, moved)
	}
	return moveDefaultSetupBeforeDisablingActions(moveMergeMessagesBeforeDisabling(ordered))
}

// moveDefaultSetupBeforeDisablingActions は、Actions を無効と宣言した計画 ordered で、Default setup の計画を Actions の有効状態の計画の直前に、表の並びのまま移す。
// Actions を先に無効にすると、Default setup の取得が未構成を返し、未構成にする変更の変更前提が成り立たなくなるため (Security の設計の論理的な設定変更と更新操作)。
// Actions を無効と宣言して一致したときも移すが、Actions の変更予定がないため実行順は変わらない。
func moveDefaultSetupBeforeDisablingActions(ordered []SettingPlan) []SettingPlan {
	actions := slices.IndexFunc(ordered, func(s SettingPlan) bool { return s.Unit.Key() == setting.ActionsEnabled })
	if actions < 0 || ordered[actions].Desired.Bool() {
		return ordered
	}
	// 計画の並びは設定の領域の並びで、Default setup の計画は Actions の有効状態の計画より後ろにある
	var defaultSetup, rest []SettingPlan
	for _, s := range ordered[actions:] {
		if s.Unit.Key().Area() == setting.AreaCodeScanningDefaultSetup {
			defaultSetup = append(defaultSetup, s)
		} else {
			rest = append(rest, s)
		}
	}
	return slices.Concat(ordered[:actions], defaultSetup, rest)
}

// moveMergeMessagesBeforeDisabling は、対応するマージ方式を無効と宣言したマージメッセージの計画を、最初のマージ方式の計画の直前に、表の並びのまま移す。
// 移す理由と移す先は General の設計の「論理的な設定変更と更新操作」が定める。
// 無効と宣言して一致したマージ方式のマージメッセージも移すが、不一致なら適用不能で論理的な設定変更にならず、一致なら変更予定がないため、実行順は変わらない。
func moveMergeMessagesBeforeDisabling(ordered []SettingPlan) []SettingPlan {
	var moved, rest []SettingPlan
	for _, s := range ordered {
		if method, ok := s.Unit.Key().CorrespondingMergeMethod(); ok && declaresDisabled(ordered, method) {
			moved = append(moved, s)
			continue
		}
		rest = append(rest, s)
	}
	firstMergeMethod := slices.IndexFunc(rest, func(s SettingPlan) bool { return slices.Contains(setting.MergeMethods(), s.Unit.Key()) })
	if firstMergeMethod < 0 {
		return ordered
	}
	return slices.Insert(rest, firstMergeMethod, moved...)
}

// declaresDisabled は、計画 ordered が、マージ方式 method を無効と宣言しているかを返す。
func declaresDisabled(ordered []SettingPlan, method setting.Key) bool {
	return slices.ContainsFunc(ordered, func(s SettingPlan) bool {
		return s.Unit.Key() == method && !s.Desired.Bool()
	})
}

// criteriaFollowingPolicy は、遷移先が selected のポリシーの変更予定に続けて更新する、選択方式の Actions 許可条件の比較不能な変更予定を返す。
// 二つが対で計画にあるときだけ真を返す。
func (r RepositoryPlan) criteriaFollowingPolicy() (SettingPlan, bool) {
	policy, hasPolicy := r.settingPlanOf(setting.RepositorySettingUnit(setting.AllowedActions))
	criteria, hasCriteria := r.settingPlanOf(setting.RepositorySettingUnit(setting.SelectedActions))
	if !hasPolicy || !hasCriteria || !policy.IsPlannedChange() || !targetsSelectedPolicy(policy) || criteria.Judgment.Result() != NotComparable {
		return SettingPlan{}, false
	}
	return criteria, true
}

// settingPlanOf は、管理の単位 unit の計画を返す。管理範囲になければ偽を返す。
func (r RepositoryPlan) settingPlanOf(unit setting.Unit) (SettingPlan, bool) {
	for _, s := range r.Settings {
		if s.Unit.Same(unit) {
			return s, true
		}
	}
	return SettingPlan{}, false
}

// operationOf は、変更予定 s の設定の値を送る更新操作を返す。
// 基準は、s の計画時の観測結果と、sideEffectBases の基準である。デフォルトブランチの基準は、宣言したブランチの存在も予定する。
func operationOf(s SettingPlan) UpdateOperation {
	basis := PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)}
	if s.Unit.Key() == setting.DefaultBranch {
		basis.AnticipatedExistingBranch = s.Desired.DefaultBranch()
	}
	bases := append([]PreconditionBasis{basis}, sideEffectBases(s)...)
	return UpdateOperation{Kind: SettingUpdate, Unit: s.Unit, Value: s.Desired, PreconditionBases: bases}
}

// sideEffectBases は、変更予定 s の副作用として提示した設定のうち reco が観測するものと、副作用を示さなかった設定を、計画時の観測結果を予定した値にした基準で返す。
func sideEffectBases(s SettingPlan) []PreconditionBasis {
	var bases []PreconditionBasis
	for _, effect := range s.SideEffects {
		if unit, ok := s.SideEffectSetting(effect); ok {
			bases = append(bases, PreconditionBasis{Unit: unit, AnticipatedValue: AnticipateUnchanged(effect.Observed)})
		}
	}
	for _, unaffected := range s.SettingsExpectedUnaffected {
		bases = append(bases, PreconditionBasis{Unit: relatedUnit(s, unaffected.Key), AnticipatedValue: AnticipateUnchanged(unaffected.Observed)})
	}
	return bases
}

// shaPinningRequiredOperationOf は、sha_pinning_required の変更予定 s の更新操作を返す。
// 更新要求は必須の enabled に true を送るため、Actions が有効であることを基準に載せ、無効のリポジトリへ送って Actions を有効にしないようにする。
// 計画時に Actions が無効で観測不能だった値は基準に載せない（ドメインモデルの承認と変更前提）。
func shaPinningRequiredOperationOf(s SettingPlan) UpdateOperation {
	var bases []PreconditionBasis
	if s.Judgment.Result() == Mismatch {
		bases = append(bases, PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)})
	}
	bases = append(bases, PreconditionBasis{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), AnticipatedValue: AnticipateValue(setting.BoolValue(true))})
	return UpdateOperation{Kind: SettingUpdate, Unit: s.Unit, Value: s.Desired, PreconditionBases: bases}
}

// sideEffectSettingsOf は、変更予定 s の副作用として提示した設定のうち reco が観測するものを返す。
func sideEffectSettingsOf(s SettingPlan) []setting.Unit {
	var units []setting.Unit
	for _, effect := range s.SideEffects {
		if unit, ok := s.SideEffectSetting(effect); ok {
			units = append(units, unit)
		}
	}
	return units
}

// relatedUnit は、変更予定 s が影響する設定の形 key を、設定の識別 (setting.Unit) にして返す。その変更計画で宣言されていない設定も指す。Environment の名前を含む形は、s と同じ Environment の中の設定を指す。
func relatedUnit(s SettingPlan, key setting.Key) setting.Unit {
	if key.HasEnvironmentName() {
		return setting.EnvironmentSettingUnit(key, s.Unit.Environment())
	}
	return setting.RepositorySettingUnit(key)
}

func targetsSelectedPolicy(s SettingPlan) bool {
	return s.Unit.Key() == setting.AllowedActions && s.Desired.AllowedActionsPolicy() == setting.AllowedActionsSelected
}

// checkUpdateEndpoint は、operation の更新要求の宛先を承認の前に決められるかを確かめ、決められなければ止まる。どれも、承認のあと先行する変更を送ってから止まらないようにするため。
// マージ方式と Default setup の設定は一つずつ送る更新要求を持たず、まとめた更新操作でだけ送るため、一つの設定の更新操作なら止まる。
// Ruleset の値の変更と削除は宛先が計画時に観測した ID で決まるため、AnticipatedRulesetID を引けることを確かめる。
// Environment の削除は、作り直された Environment と承認の前に示していない値を持つ Environment を消さないよう、checkEnvironmentDeletionBasis で基準を確かめる。
// Endpoint の戻り値を使わないのは、引けることの検査だけを目的とするため。最後に引くのは、マージ方式の破れを宛先の破れより具体的な理由で示すため。
func checkUpdateEndpoint(operation UpdateOperation) {
	switch operation.Kind {
	case SettingUpdate:
		if slices.Contains(setting.MergeMethods(), operation.Unit.Key()) {
			invariant.Violated[struct{}]("changeplan: %s is a merge method updated on its own", operation.Unit.String())
		}
		if operation.Unit.Key().Area() == setting.AreaCodeScanningDefaultSetup {
			invariant.Violated[struct{}]("changeplan: %s is a default setup setting updated on its own", operation.Unit.String())
		}
	case MergeMethodsUpdate:
		if len(operation.Settings) == 0 || slices.ContainsFunc(operation.Settings, func(s configuration.ManagedSetting) bool {
			return !slices.Contains(setting.MergeMethods(), s.Unit.Key())
		}) {
			invariant.Violated[struct{}]("changeplan: merge methods update of %s does not send only merge methods", operation.Unit.String())
		}
	case DefaultSetupUpdate:
		if len(operation.Settings) == 0 || slices.ContainsFunc(operation.Settings, func(s configuration.ManagedSetting) bool {
			return s.Unit.Key().Area() != setting.AreaCodeScanningDefaultSetup
		}) {
			invariant.Violated[struct{}]("changeplan: default setup update of %s does not send only default setup settings", operation.Unit.String())
		}
	case RulesetValueUpdate, RulesetDeletion:
		operation.AnticipatedRulesetID()
	case EnvironmentDeletion:
		checkEnvironmentDeletionBasis(operation)
	case EnvironmentCreation, EnvironmentCreationWithMode, DeploymentBranchPolicyModeUpdate,
		DeploymentPatternAddition, DeploymentPatternRemoval, ReviewerSetUpdate, PreventSelfReviewUpdate, WaitTimerUpdate, AdminBypassUpdate,
		RepositoryVariableCreation, RepositoryVariableValueUpdate, RepositoryVariableDeletion,
		EnvironmentVariableCreation, EnvironmentVariableValueUpdate, EnvironmentVariableDeletion,
		RulesetCreation:
		// 種類のほかに、承認の前に確かめる条件がない
	}
	operation.Endpoint()
}

// checkEnvironmentDeletionBasis は、Environment の削除の更新操作 operation が、自分の管理の単位の基準に、計画時に観測した ID と削除で失われるものを持つかを確かめる。
func checkEnvironmentDeletionBasis(operation UpdateOperation) {
	for _, basis := range operation.PreconditionBases {
		if _, ok := basis.EnvironmentIdentityBasis.ID(); ok && basis.Unit.Same(operation.Unit) && basis.AnticipatedEnvironmentDeletionLoss != nil {
			return
		}
	}
	invariant.Violated[struct{}]("changeplan: deletion of %s has no observed ID and loss to check before it is sent", operation.Unit.String())
}
