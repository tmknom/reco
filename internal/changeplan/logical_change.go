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
	// まとめ方はメンバーの先頭の設定で識別する。一つの設定は一つのまとめ方にしか属さないため
	grouped := map[setting.Key]bool{}
	for _, s := range executionOrder(r.Settings, definitions) {
		if !s.IsPlannedChange() {
			continue
		}
		if g, ok := definitions.GroupingOf(s.Unit.Key()); ok {
			switch g.Requests {
			case settingdef.GroupedInOneRequest:
				if !grouped[g.Members[0]] {
					changes = append(changes, groupedChange(g, r.Settings, definitions))
					grouped[g.Members[0]] = true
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
		var operation UpdateOperation
		if s.Unit.Key() == setting.RepositoryVariable {
			operation = variableOperationOf(s, AnticipateUnchanged(s.Observed))
		} else {
			operation = operationOf(s, definitions)
		}
		change := LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}}, Operations: []UpdateOperation{operation}, SideEffectSettings: sideEffectSettingsOf(s),
		}
		if follower, ok := followerOf(s, r.Settings, definitions); ok {
			follows := configuration.ManagedSetting{Unit: follower.Unit, Desired: follower.Desired}
			change.ManagedSettings = append(change.ManagedSettings, follows)
			// 2つ目の承認時に予定した値は、1つ目による予定どおりの変化を反映した先頭のメンバーである
			bases := []PreconditionBasis{{Unit: s.Unit, AnticipatedValue: AnticipateValue(s.Desired)}}
			change.Operations = append(change.Operations, settingOperation([]configuration.ManagedSetting{follows}, bases, definitions))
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
