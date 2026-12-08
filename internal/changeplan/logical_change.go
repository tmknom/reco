package changeplan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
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
// Units の管理の単位に、その期待値が含む状態の設定を足したもの。計画の値と設定の定義だけで決まるため、フィールドに持たず導く。
func (c LogicalChange) SettingsToChange() []setting.Unit {
	return settingsToChange(c.Units(), settingdef.All())
}

// settingsToChange は、管理の単位 units の後ろに、それぞれの期待値が含む状態の設定のうちまだないものを、設定の定義 d の事実から units の並びで足して返す。
func settingsToChange(units []setting.Unit, d settingdef.Definitions) []setting.Unit {
	changed := slices.Clone(units)
	for _, unit := range units {
		for _, implied := range d.ImpliedStatesOf(unit.Key()) {
			if impliedUnit := relatedUnit(unit, implied.Implied); !slices.ContainsFunc(changed, impliedUnit.Same) {
				changed = append(changed, impliedUnit)
			}
		}
	}
	return changed
}

// ExcludedFromOutsideSettings は、更新エンドポイントで reco が観測する設定のうち、変更対象外の設定から除くものを返す。
// 論理的な設定変更が変える設定と、副作用として提示した設定である (ドメインモデルの変更対象外の設定)。
func (c LogicalChange) ExcludedFromOutsideSettings() []setting.Unit {
	return append(c.SettingsToChange(), c.SideEffectSettings...)
}

// ReflectsAfterProcessing は、この更新操作が、GitHub が受け付けたあとも処理を続け、その処理が終わるまで取得の結果に値を反映しない更新操作かを返す
// (ドメインモデルの現在状態・観測結果・観測失敗)。当たるのは、Default setup の状態の下位の設定 (設定の定義の取得条件) のどれかを送る更新操作である (Security の設計の更新方式)。
func (o UpdateOperation) ReflectsAfterProcessing() bool {
	switch o.Kind {
	case DefaultSetupUpdate:
		lowers := settingdef.All().LowerSettingsOf(setting.DefaultSetupState)
		return slices.ContainsFunc(o.Settings, func(s configuration.ManagedSetting) bool {
			return slices.Contains(lowers, s.Unit.Key())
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
	definitions := settingdef.All()
	repositories := make([]RepositoryChanges, len(p.Repositories))
	for i, r := range p.Repositories {
		repositories[i] = RepositoryChanges{Plan: r, Changes: r.logicalChanges(definitions)}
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
// 一つの要求で送るまとめ方 (settingdef.ChangeGrouping) に属する変更予定は、最初のメンバーの位置で一つの論理的な設定変更にまとめる (groupedChange)。
// 順に要求を送るまとめ方では、先頭のメンバーの変更予定と、それに続けて送る後続のメンバーの比較不能な変更予定を、先頭の位置で一つの論理的な設定変更にまとめ、
// 先頭、後続の順に二つの更新操作で実現する (followerOf)。
// 対にならない形は、設定宣言の組み合わせの規則と観測の取得条件のどちらかが破れたときにしか生じないため止まる。
// 期待値が含む状態の、含む側と含まれる側の設定の計画が、照合結果によらず同じリポジトリの計画に並ぶ形も (checkImpliedStates)、
// 設定宣言の組み合わせの規則が破れたときにしか生じないため止まる。
func (r RepositoryPlan) logicalChanges(definitions settingdef.Definitions) []LogicalChange {
	r.checkImpliedStates(definitions)
	var changes []LogicalChange
	grouped := map[settingdef.Grouping]bool{}
	for _, s := range executionOrder(r.Settings, definitions) {
		if !s.IsPlannedChange() {
			continue
		}
		if g, ok := definitions.GroupingOf(s.Unit.Key()); ok {
			switch g.Requests {
			case settingdef.GroupedInOneRequest:
				if !grouped[g.Grouping] {
					changes = append(changes, groupedChange(g, r.Settings))
					grouped[g.Grouping] = true
				}
				continue
			case settingdef.GroupedInSequentialRequests:
				if s.Unit.Key() != g.Members[0] && s.Judgment.Result() == NotComparable {
					if !r.followsLeader(s, g, definitions) {
						return invariant.Violated[[]LogicalChange]("changeplan: %s is not comparable without a preceding change of %s", s.Unit.Key(), g.Members[0])
					}
					continue
				}
			}
		}
		switch {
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
		operation := operationOf(s, definitions)
		if s.Unit.Key() == setting.RepositoryVariable {
			operation = variableOperationOf(s, AnticipateUnchanged(s.Observed))
		}
		change := LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}, Operations: []UpdateOperation{operation}, SideEffectSettings: sideEffectSettingsOf(s),
		}
		if follower, ok := followerOf(s, r.Settings, definitions); ok {
			change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: follower.Unit, Desired: follower.Desired})
			// 2つ目の承認時に予定した値は、1つ目による予定どおりの変化を反映した先頭のメンバーである
			change.Operations = append(change.Operations, UpdateOperation{
				Kind: SettingUpdate, Unit: follower.Unit, Value: follower.Desired,
				PreconditionBases: []PreconditionBasis{{Unit: s.Unit, AnticipatedValue: AnticipateValue(s.Desired)}},
			})
		} else if requiresFollower(s, definitions) {
			return invariant.Violated[[]LogicalChange]("changeplan: %s has no not-comparable follower to update after it", s.Unit.Key())
		}
		changes = append(changes, change)
	}
	for _, change := range changes {
		checkBeforeApproval(change, definitions)
	}
	return changes
}

// checkBeforeApproval は、change を承認の前に、承認のあと先行する変更を送ってから止まらずに実行できる形かを確かめ、できなければ止まる。
// 期待状態のない論理的な設定変更は更新後に何も確かめずに完了になり、変更前提の基準のない更新操作は何も確かめずに送られるため、
// apply はどちらも書き込みのあとで止まる。
func checkBeforeApproval(change LogicalChange, definitions settingdef.Definitions) {
	if len(change.ManagedSettings) == 0 {
		invariant.Violated[struct{}]("changeplan: logical change has no desired state to confirm")
	}
	for _, operation := range change.Operations {
		if len(operation.PreconditionBases) == 0 {
			invariant.Violated[struct{}]("changeplan: %s has no precondition basis to check before the update", operation.Unit.String())
		}
		checkUpdateEndpoint(operation, definitions)
	}
}

// checkImpliedStates は、期待値が含む状態の事実 (definitions) ごとに、含む側と含まれる側の設定の計画が同じリポジトリの計画に並ばないことを確かめ、並べば止まる。
// 含まれる設定の変更予定と含む側の変更予定の組を実行すると、含まれる設定の更新操作が、含む側を変える前の値で含まれる設定を変え、宣言していない状態を残し得るため。
func (r RepositoryPlan) checkImpliedStates(definitions settingdef.Definitions) {
	for _, implied := range definitions.ImpliedStates {
		_, hasImplying := r.settingPlanOf(setting.RepositorySettingUnit(implied.Setting))
		if _, hasImplied := r.settingPlanOf(setting.RepositorySettingUnit(implied.Implied)); hasImplying && hasImplied {
			invariant.Violated[struct{}]("changeplan: plans of %s and %s are in the same repository plan", implied.Implied, implied.Setting)
		}
	}
}

// followsLeader は、順に要求を送るまとめ方 g の後続のメンバーの比較不能な変更予定 s が、同じ計画の先頭のメンバーの変更予定に続けて送る対 (followerOf) かを返す。
func (r RepositoryPlan) followsLeader(s SettingPlan, g settingdef.ChangeGrouping, definitions settingdef.Definitions) bool {
	leader, ok := r.settingPlanOf(relatedUnit(s.Unit, g.Members[0]))
	if !ok {
		return false
	}
	follower, paired := followerOf(leader, r.Settings, definitions)
	return paired && follower.Unit.Same(s.Unit)
}

// settingPlanOf は、管理の単位 unit の計画を返す。管理範囲になければ偽を返す。
func (r RepositoryPlan) settingPlanOf(unit setting.Unit) (SettingPlan, bool) {
	return settingPlanIn(r.Settings, unit)
}

// operationOf は、変更予定 s の設定の値を送る更新操作を返す。
// 基準は、s の計画時の観測結果 (自身の基準)、sideEffectBases の基準、prerequisiteBases の基準の順である。
// 自身の基準は、参照先がブランチなら、期待値が名指すブランチの存在も予定する。承認のあとに消えたブランチへの更新を送らず未実行として示すため。
// 参照先が Environment なら存在を変更前提で確かめず、承認のあとに消えていれば GitHub が拒否して更新操作の失敗になる。
func operationOf(s SettingPlan, definitions settingdef.Definitions) UpdateOperation {
	var bases []PreconditionBasis
	if anticipatesOwnValue(s, definitions) {
		basis := PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)}
		for _, r := range definitions.ReferencesOf(s.Unit.Key()) {
			if r.Target() == settingdef.ReferenceBranch {
				basis.AnticipatedExistingBranch = r.Names(s.Desired)[0]
			}
		}
		bases = append(bases, basis)
	}
	bases = append(bases, sideEffectBases(s)...)
	bases = append(bases, prerequisiteBases(s, definitions.PrerequisitesOf(s.Unit.Key()))...)
	return UpdateOperation{Kind: SettingUpdate, Unit: s.Unit, Value: s.Desired, PreconditionBases: bases}
}

// anticipatesOwnValue は、変更予定 s の更新操作が、s の計画時の観測結果を自身の基準に載せるかを返す。
// 上位の設定の状態の取得条件で比較不能な変更予定で、その取得条件を s 自身の期待値が含む状態ではなく、先行する別の論理的な設定変更が成り立たせるときは載せない
// (ドメインモデルの承認と変更前提)。先行する変更が上位の設定を変えたあとの値は、計画時に観測できなかったため予定できない。
// 自身の期待値が成り立たせるときは、変える前の観測不能を予定し、承認のあとに上位の設定が変わっていれば送らない。
func anticipatesOwnValue(s SettingPlan, definitions settingdef.Definitions) bool {
	reason, ok := upperSettingStateReason(s.Observed)
	if !ok {
		return true
	}
	c, ok := definitions.UpperStateRetrievalExplaining(s.Unit.Key(), reason.Upper())
	return !ok || impliesRetrievalCondition(s.Unit.Key(), c, definitions)
}

// prerequisiteBases は、変更予定 s の期待値への変更が要する更新の前提 prerequisites のうち、満たさないときの応答が拒否でないものについて、
// 前提の設定が更新直前に取っていると見込む値を予定した基準を、事実の並びで返す。
// 成功を応答して反映しないか前提の設定を変える更新を、成り立たない前提のまま送らないため。拒否なら GitHub が値を変えないため載せない (ドメインモデルの承認と変更前提)。
// 計画時に前提が成り立たなかった場合は、先行する前提の設定の変更が成り立たせることが予定どおりの変化である。
func prerequisiteBases(s SettingPlan, prerequisites []settingdef.UpdatePrerequisite) []PreconditionBasis {
	var bases []PreconditionBasis
	for _, p := range prerequisites {
		if v, ok := p.AnticipatedPrerequisite(); ok && p.AppliesTo(s.Desired) {
			bases = append(bases, PreconditionBasis{Unit: relatedUnit(s.Unit, p.Prerequisite()), AnticipatedValue: AnticipateValue(v)})
		}
	}
	return bases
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
		bases = append(bases, PreconditionBasis{Unit: relatedUnit(s.Unit, unaffected.Key), AnticipatedValue: AnticipateUnchanged(unaffected.Observed)})
	}
	return bases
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

// relatedUnit は、管理の単位 unit の設定が関わる設定の形 key を、設定の識別 (setting.Unit) にして返す。その変更計画で宣言されていない設定も指す。
// Environment の名前を含む形は、unit と同じ Environment の中の設定を指す。
func relatedUnit(unit setting.Unit, key setting.Key) setting.Unit {
	if key.HasEnvironmentName() {
		return setting.EnvironmentSettingUnit(key, unit.Environment())
	}
	return setting.RepositorySettingUnit(key)
}

// settingPlanIn は、管理設定の計画 settings から、管理の単位 unit の計画を返す。なければ偽を返す。
func settingPlanIn(settings []SettingPlan, unit setting.Unit) (SettingPlan, bool) {
	for _, s := range settings {
		if s.Unit.Same(unit) {
			return s, true
		}
	}
	return SettingPlan{}, false
}

// checkUpdateEndpoint は、operation の更新要求の宛先を承認の前に決められるかを確かめ、決められなければ止まる。どれも、承認のあと先行する変更を送ってから止まらないようにするため。
// 一つの要求で送るまとめ方 (definitions の変更予定のまとめ方) に属する設定は一つずつ送る更新要求を持たず、まとめた更新操作でだけ送るため、
// 一つの設定の更新操作か、まとめ方のメンバーでない設定を送るまとめた更新操作なら止まる。
// Ruleset の値の変更と削除は宛先が計画時に観測した ID で決まるため、AnticipatedRulesetID を引けることを確かめる。
// Environment の削除は、作り直された Environment と承認の前に示していない値を持つ Environment を消さないよう、checkEnvironmentDeletionBasis で基準を確かめる。
// Endpoint の戻り値を使わないのは、引けることの検査だけを目的とするため。最後に引くのは、まとめ方の破れを宛先の破れより具体的な理由で示すため。
func checkUpdateEndpoint(operation UpdateOperation, definitions settingdef.Definitions) {
	switch operation.Kind {
	case SettingUpdate:
		if g, ok := definitions.GroupingOf(operation.Unit.Key()); ok && g.Requests == settingdef.GroupedInOneRequest {
			invariant.Violated[struct{}]("changeplan: %s is grouped in one request but updated on its own", operation.Unit.String())
		}
	case MergeMethodsUpdate, DefaultSetupUpdate:
		checkGroupedSettings(operation, definitions)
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

// checkGroupedSettings は、まとめた更新操作 operation が、その種類のまとめ方のメンバーだけを一つ以上送るかを確かめ、送らなければ止まる。
func checkGroupedSettings(operation UpdateOperation, definitions settingdef.Definitions) {
	for _, g := range definitions.ChangeGroupings {
		if kind, ok := groupedUpdateKind(g.Grouping); !ok || kind != operation.Kind {
			continue
		}
		if len(operation.Settings) == 0 || slices.ContainsFunc(operation.Settings, func(s configuration.ManagedSetting) bool {
			return !slices.Contains(g.Members, s.Unit.Key())
		}) {
			invariant.Violated[struct{}]("changeplan: grouped update of %s does not send only the members of its grouping", operation.Unit.String())
		}
		return
	}
	invariant.Violated[struct{}]("changeplan: grouped update of %s has no grouping", operation.Unit.String())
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
