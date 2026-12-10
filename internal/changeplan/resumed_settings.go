package changeplan

import (
	"cmp"
	"slices"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// ResumedSetting は、変更予定に添える再開する設定で、状態に入った設定によって効力を取り戻す未管理設定と、その確からしさ。
type ResumedSetting struct {
	Setting setting.Key
	// By は、変更予定が状態に入れ、Setting の効力を戻す設定。
	By        setting.Key
	Certainty ResumeCertainty
}

// ResumeCertainty は、再開する設定の効力が戻ることの確からしさ。
type ResumeCertainty int

// ゼロ値を定義済みの確からしさと取り違えないよう 1 から始める。
const (
	// ResumesWithKeptValue は、GitHub が状態の外でも値を必ず残しており、残していた値で効力が戻ること。
	ResumesWithKeptValue ResumeCertainty = iota + 1
	// ResumesIfKept は、GitHub が値を残している場合だけ効力が戻ること。残っているかを観測できないため、可能性として示す。
	ResumesIfKept
)

// ResumeCertainties は、すべての確からしさを宣言の順に返す。
func ResumeCertainties() []ResumeCertainty {
	return []ResumeCertainty{ResumesWithKeptValue, ResumesIfKept}
}

// resumedSettings は、変更予定 s が入れる状態 (stateEntries) ごとに、効力を取り戻す再開する設定を、必ず残るもの、残っていれば戻るものの順に返す。当たらなければ nil を返す。
//   - 状態の外でも GitHub が下位の値を保つ取得条件で、上位が入った設定で、入る値が求める状態を満たし、入る前は満たさなかったものの、下位とその下位。
//     宣言した設定 (s 自身を含む) と、s の副作用 effects として示した設定を除き、管理の単位の並びにする。必ず残るもの
//   - 起こす設定を戻すと戻る副作用で、起こす設定が入った設定で、入る値が保たれる状態を満たすものの、受ける設定。宣言していれば管理設定の変更として扱い、
//     公開範囲の取得条件で観測しないリポジトリでは reco が扱わないため除く。残っていれば戻るもの
//
// settings は s と同じリポジトリの照合した管理設定、observed は計画時の観測結果、definitions は設定の定義である。
func resumedSettings(s reconciledSetting, settings []reconciledSetting, effects []SideEffect, observed observation.Result, definitions settingdef.Definitions) []ResumedSetting {
	var kept, ifKept []ResumedSetting
	excluded := sideEffectKeysOf(effects, definitions)
	for _, entry := range stateEntries(s.Unit, s.Result, s.Observed, s.Desired, definitions) {
		for _, key := range keptLowerSettingsOf(entry, definitions) {
			if slices.Contains(excluded, key) || declaresUnit(settings, relatedUnit(s.Unit, key)) ||
				slices.ContainsFunc(kept, func(r ResumedSetting) bool { return r.Setting == key }) {
				continue
			}
			kept = append(kept, ResumedSetting{Setting: key, By: entry.key, Certainty: ResumesWithKeptValue})
		}
		for _, e := range restoredSideEffectsOf(entry, definitions) {
			unit := relatedUnit(s.Unit, e.Affected())
			if declaresUnit(settings, unit) || isUnavailableForVisibility(observed.Setting(unit)) {
				continue
			}
			ifKept = append(ifKept, ResumedSetting{Setting: e.Affected(), By: entry.key, Certainty: ResumesIfKept})
		}
	}
	order := setting.Keys()
	slices.SortStableFunc(kept, func(a, b ResumedSetting) int {
		return cmp.Compare(slices.Index(order, a.Setting), slices.Index(order, b.Setting))
	})
	if len(kept) == 0 && len(ifKept) == 0 {
		return nil
	}
	return slices.Concat(kept, ifKept)
}

// sideEffectKeysOf は、副作用 effects が及ぶ設定のうち reco が観測するものの形を返す。
func sideEffectKeysOf(effects []SideEffect, definitions settingdef.Definitions) []setting.Key {
	var keys []setting.Key
	for _, effect := range effects {
		if key, ok := effect.Kind.ObservedSetting(definitions); ok && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// keptLowerSettingsOf は、状態の入り entry が、状態の外でも GitHub が下位の値を保つ取得条件を成り立たせる下位の設定と、その下位 (推移的) を返す。
// 入る値が求める状態を満たし、入る前は満たさなかった取得条件に限る。
func keptLowerSettingsOf(entry stateEntry, definitions settingdef.Definitions) []setting.Key {
	var keys []setting.Key
	for _, c := range definitions.UpperStateRetrievalsUnder(entry.key) {
		if _, discarded := c.DiscardedSideEffect(); discarded || !c.Required().SatisfiedBy(entry.value) || !entry.wasOutside(c.Required()) {
			continue
		}
		keys = append(keys, c.Lower())
		keys = append(keys, definitions.DescendantsOf(c.Lower())...)
	}
	return keys
}
