package changeplan

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// SideEffect は、変更予定に添える変更に伴う副作用で、GitHub が変える未管理設定か、Environment の削除で一緒に消える観測した変数と Secret と、
// それに起きる変化を表す。
type SideEffect struct {
	Kind settingdef.SideEffectKind
	// Observed は、Kind が reco の観測する設定に及ぶときだけ持つ、その設定の計画時の設定の観測結果。
	// 観測値なら変わる前の値を、知らない値か返らなかった値か上位の設定の状態による観測不能なら、変わるか失われる可能性だけを表す。観測しない設定に及ぶ副作用ではゼロ値。
	// 一緒に消える変数と Secret の副作用もゼロ値で、消える一覧は計画の削除で失われるもの (SettingPlan.EnvironmentDeletionLoss) が持つ。
	Observed observation.SettingObservation[setting.Value]
}

// SettingExpectedUnaffected は、副作用を示さなかった設定と、その計画時の設定の観測結果。
// Key が Environment の名前を含む形なら、変更予定と同じ Environment の中の設定を指す。
type SettingExpectedUnaffected struct {
	Key      setting.Key
	Observed observation.SettingObservation[setting.Value]
}

// SideEffectSetting は、副作用 effect が及ぶ設定のうち reco が観測するものを、設定の識別にして返す。観測しない設定と、一緒に消える変数と Secret は偽を返す。
// その変更計画で宣言されていない設定も指す。Environment の名前を含む形は、s と同じ Environment の中の設定を指す。
// 観測しない設定の副作用は、変更前提にも更新後の比較にも含めない。一緒に消える変数と Secret は、変更前提で計画時の一覧を AnticipatedEnvironmentDeletionLoss で確かめる。
func (s SettingPlan) SideEffectSetting(effect SideEffect) (setting.Unit, bool) {
	key, ok := effect.Kind.ObservedSetting(settingdef.All())
	if !ok {
		return setting.Unit{}, false
	}
	return relatedUnit(s.Unit, key), true
}

// sideEffects は、s の変更予定に伴う副作用と、副作用を示さなかった設定を、設定の定義 definitions の変更に伴う副作用の事実から返す。
// 観測しない設定の副作用、値を変える副作用、取得条件の外で捨てる副作用の順に当てて連結する。
// settings は s と同じリポジトリの照合した管理設定で、宣言した設定の変化は管理設定の変更として扱い、どちらにも数えない。
// Environment の削除は、計画時に読んだ削除で失われるもの (reconciledSetting.EnvironmentDeletionLoss) から、Environment の規則だけで副作用を決める。
func sideEffects(s reconciledSetting, observed observation.Result, settings []reconciledSetting, definitions settingdef.Definitions) ([]SideEffect, []SettingExpectedUnaffected) {
	if s.Result == Mismatch && s.EnvironmentDeletionLoss != nil {
		return environmentDeletionLossSideEffects(*s.EnvironmentDeletionLoss), nil
	}
	effects := unobservedSideEffects(s, definitions)
	valueEffects, unaffected := valueSideEffects(s, observed, settings, definitions)
	effects = append(effects, valueEffects...)
	effects = append(effects, discardedSideEffects(s, observed, settings, definitions)...)
	return effects, unaffected
}

// unobservedSideEffects は、不一致の変更予定 s が、期待値で reco の観測しない設定に起こす副作用を、事実の並びで返す。
// 観測しない設定は計画時の値を読めないため、起きる変化だけを示す。比較不能な変更予定は、起こす設定では適用不能で更新しないため添えない。
func unobservedSideEffects(s reconciledSetting, definitions settingdef.Definitions) []SideEffect {
	if s.Result != Mismatch {
		return nil
	}
	var effects []SideEffect
	for _, e := range definitions.UnobservedSideEffectsOf(s.Unit.Key()) {
		if s.Desired.Equal(e.Desired) {
			effects = append(effects, SideEffect{Kind: e.Kind})
		}
	}
	return effects
}

// valueSideEffects は、不一致の変更予定 s が起こす設定を保たれる状態の外にするとき、GitHub が受ける設定を副作用のあとの値にする変化を、
// 副作用か副作用を示さなかった設定として、事実の並びで返す。受ける設定は、Environment の中の設定の形なら s と同じ Environment の中の設定である。
// 受ける設定の計画時の観測結果で分ける。
//   - 副作用のあとの値と同じ観測値なら、副作用を示さず、変更前提で変わっていないことを確かめる。承認のあとに外部主体が変えた値を、示さないまま変えないため
//   - ほかの観測値なら、観測値つきの副作用にする
//   - 知らない値か返らなかった値なら、変わる可能性を観測不能の観測結果つきの副作用にする。値を観測できないことは、変わらないことを意味しないため
//   - 公開範囲の取得条件で観測しないリポジトリでは、どちらも示さない。reco はその設定を扱わないため
//
// 受ける設定をほかの理由で観測できない形は、同じ取得から生じないため止まる。
func valueSideEffects(s reconciledSetting, observed observation.Result, settings []reconciledSetting, definitions settingdef.Definitions) ([]SideEffect, []SettingExpectedUnaffected) {
	if s.Result != Mismatch {
		return nil, nil
	}
	var effects []SideEffect
	var unaffected []SettingExpectedUnaffected
	for _, e := range definitions.ValueSideEffectsCausedBy(s.Unit.Key()) {
		unit := relatedUnit(s.Unit, e.Affected())
		if e.Kept().SatisfiedBy(s.Desired) || declaresUnit(settings, unit) {
			continue
		}
		current := observed.Setting(unit)
		if v, ok := current.Value(); ok {
			if v.Equal(e.After()) {
				unaffected = append(unaffected, SettingExpectedUnaffected{Key: e.Affected(), Observed: current})
				continue
			}
			effects = append(effects, SideEffect{Kind: e.Kind(), Observed: current})
			continue
		}
		switch reason := current.UnavailableReason().(type) {
		case observation.UnverifiableReason:
			if reason == observation.UnverifiableUnknownValue || reason == observation.UnverifiableNotReturned {
				effects = append(effects, SideEffect{Kind: e.Kind(), Observed: current})
				continue
			}
		case observation.VisibilityCondition:
			continue
		case observation.UpperSettingStateCondition, observation.ParentExistenceCondition:
		}
		return invariant.Violated[[]SideEffect]("changeplan: %s is unavailable for an unexpected reason %v", unit.String(), current.UnavailableReason()), nil
	}
	return effects, unaffected
}

// discardedSideEffects は、変更予定 s が上位の設定を求める状態の外にするとき、GitHub が捨てる下位の設定の値を、下位の計画時の観測結果つきの副作用として、
// 事実の並びで返す。下位の設定を宣言していれば、その変化は管理設定の変更として扱う。
// s が求める状態だった可能性があるかは mayLeaveState で決める。下位が知らない値か返らなかった値でも、値を観測できないことは失われないことを意味しないため副作用にする。
// s をほかの理由で観測できない形は、同じ取得から生じないため止まる。
func discardedSideEffects(s reconciledSetting, observed observation.Result, settings []reconciledSetting, definitions settingdef.Definitions) []SideEffect {
	if s.Result == Match {
		return nil
	}
	var effects []SideEffect
	for _, c := range definitions.UpperStateRetrievalsUnder(s.Unit.Key()) {
		kind, discarded := c.DiscardedSideEffect()
		unit := relatedUnit(s.Unit, c.Lower())
		if !discarded || c.Required().SatisfiedBy(s.Desired) || declaresUnit(settings, unit) || !mayLeaveState(s, c.Required()) {
			continue
		}
		effects = append(effects, SideEffect{Kind: kind, Observed: observed.Setting(unit)})
	}
	return effects
}

// mayLeaveState は、変更予定 s の設定が、計画時に状態 required だった可能性があるかを、s の計画時の観測結果から返す。
// 観測値なら満たすかで決め、上位の設定の状態の取得条件による観測不能は可能性があるとし、適用不能になる観測不能は可能性がないとする。
func mayLeaveState(s reconciledSetting, required settingdef.RequiredState) bool {
	if v, ok := s.Observed.Value(); ok {
		return required.SatisfiedBy(v)
	}
	switch reason := s.Observed.UnavailableReason().(type) {
	case observation.UpperSettingStateCondition:
		return true
	case observation.UnverifiableReason:
		if reason == observation.UnverifiableUnknownValue || reason == observation.UnverifiableNotReturned {
			return false
		}
	case observation.VisibilityCondition:
		return false
	case observation.ParentExistenceCondition:
	}
	return invariant.Violated[bool]("changeplan: %s is unavailable for an unexpected reason %v", s.Unit.String(), s.Observed.UnavailableReason())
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
