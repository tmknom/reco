package settingdef

import "github.com/tmknom/reco/internal/setting"

// ValueSideEffect は値を変える形の変更に伴う副作用で、起こす設定が保たれる状態を離れると、GitHub が受ける設定を副作用のあとの値にすること。
// 設定の依存関係もこの形の副作用で、事実は依存関係から導く (Definitions.ValueSideEffectsCausedBy)。
// フィールドを公開しないのは、起こす設定を戻すと戻るかの既定 (戻らない) を、ValueChangedOutside と RestoredOnReturn を通して明示させるため。
type ValueSideEffect struct {
	kind     SideEffectKind
	cause    setting.Key
	kept     RequiredState
	affected setting.Key
	after    setting.Value
	// restoredOnReturn は、GitHub が受ける設定の元の値を保ち、起こす設定を保たれる状態に戻すと、残っていれば効力が戻ること。
	restoredOnReturn bool
}

// UnobservedSideEffect は観測しない設定の副作用で、起こす設定 Cause を期待値 Desired にすると、reco が観測しない設定に種類 Kind の変化が起きること。
type UnobservedSideEffect struct {
	Kind    SideEffectKind
	Cause   setting.Key
	Desired setting.Value
}

// SideEffectKind は、副作用が及ぶ設定と、その設定に起きる変化の組。表示の文言と、変更前提に含めるかはこれで決まる。
// Environment の削除で一緒に消えるものの種類は、設定の定義の事実を持たず Environment の規則が使うが、副作用の種類を一つの列挙にして
// 表示と JSON の網羅を lint で検査するため、同じ型に置く。
type SideEffectKind int

// ゼロ値を定義済みの種類と取り違えないよう 1 から始める。
const (
	// SideEffectSelectedActionsDiscarded は、選択方式の Actions 許可条件が失われること。
	SideEffectSelectedActionsDiscarded SideEffectKind = iota + 1
	// SideEffectDependencyGraphEnabled は、Dependency graph が有効になること。
	SideEffectDependencyGraphEnabled
	// SideEffectDependencyGraphDisabled は、Dependency graph が無効になること。
	SideEffectDependencyGraphDisabled
	// SideEffectDependabotSecurityUpdatesDisabled は、Dependabot security updates が無効になること。
	SideEffectDependabotSecurityUpdatesDisabled
	// SideEffectPushProtectionDisabled は、リポジトリの push protection が無効になること。
	SideEffectPushProtectionDisabled
	// SideEffectPreventSelfReviewDiscarded は、担当者をすべて外す変更で、Environment の自己承認の禁止が失われること。
	SideEffectPreventSelfReviewDiscarded
	// SideEffectEnvironmentVariablesDeleted は、Environment の削除で、その Environment Variable が名前と値ごと消えること。
	SideEffectEnvironmentVariablesDeleted
	// SideEffectEnvironmentSecretsDeleted は、Environment の削除で、その Environment Secret が消えること。
	SideEffectEnvironmentSecretsDeleted
	// SideEffectDefaultSetupLanguagesDiscarded は、Default setup を未構成にする変更で、構成済みの解析する言語が失われること。
	SideEffectDefaultSetupLanguagesDiscarded
	// SideEffectDefaultSetupQuerySuiteDiscarded は、Default setup を未構成にする変更で、構成済みの Query suite が失われること。
	SideEffectDefaultSetupQuerySuiteDiscarded
	// SideEffectDefaultSetupThreatModelDiscarded は、Default setup を未構成にする変更で、構成済みの Threat model が失われること。
	SideEffectDefaultSetupThreatModelDiscarded
	// SideEffectDefaultSetupTreatedAsNotConfigured は、Actions を無効にする変更で、構成済みの Default setup が未構成として扱われること。構成は GitHub が保つ。
	SideEffectDefaultSetupTreatedAsNotConfigured
)

// SideEffectKinds は、すべての副作用の種類を宣言の並びで返す。種類を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
func SideEffectKinds() []SideEffectKind {
	return []SideEffectKind{
		SideEffectSelectedActionsDiscarded, SideEffectDependencyGraphEnabled, SideEffectDependencyGraphDisabled,
		SideEffectDependabotSecurityUpdatesDisabled, SideEffectPushProtectionDisabled, SideEffectPreventSelfReviewDiscarded,
		SideEffectEnvironmentVariablesDeleted, SideEffectEnvironmentSecretsDeleted,
		SideEffectDefaultSetupLanguagesDiscarded, SideEffectDefaultSetupQuerySuiteDiscarded, SideEffectDefaultSetupThreatModelDiscarded,
		SideEffectDefaultSetupTreatedAsNotConfigured,
	}
}

// ValueChangedOutside は、起こす設定 cause が状態 kept を離れると、GitHub が受ける設定 affected を値 after にする副作用 (種類 kind) を返す。
// 起こす設定を戻しても受ける設定は戻らない。戻るなら RestoredOnReturn で示す。
func ValueChangedOutside(kind SideEffectKind, cause setting.Key, kept RequiredState, affected setting.Key, after setting.Value) ValueSideEffect {
	return ValueSideEffect{kind: kind, cause: cause, kept: kept, affected: affected, after: after}
}

// RestoredOnReturn は、GitHub が受ける設定の元の値を保ち、起こす設定を保たれる状態に戻すと、残っていれば効力が戻る副作用を返す。
// 起こす設定を保たれる状態に戻す変更で、受ける設定の効力の再開が起きる。
func (e ValueSideEffect) RestoredOnReturn() ValueSideEffect {
	e.restoredOnReturn = true
	return e
}

// Kind は、副作用の種類を返す。
func (e ValueSideEffect) Kind() SideEffectKind {
	return e.kind
}

// Cause は、副作用を起こす設定を返す。
func (e ValueSideEffect) Cause() setting.Key {
	return e.cause
}

// Kept は、起こす設定がこの状態のあいだは副作用が起きない、保たれる状態を返す。
func (e ValueSideEffect) Kept() RequiredState {
	return e.kept
}

// Affected は、副作用を受ける設定を返す。Environment の中の設定の形なら、起こす設定と同じ Environment の中の設定を指す。
func (e ValueSideEffect) Affected() setting.Key {
	return e.affected
}

// After は、受ける設定の副作用のあとの値を返す。
func (e ValueSideEffect) After() setting.Value {
	return e.after
}

// IsRestoredOnReturn は、起こす設定を保たれる状態に戻すと、受ける設定が残っていれば効力が戻るかを返す。
func (e ValueSideEffect) IsRestoredOnReturn() bool {
	return e.restoredOnReturn
}

// ObservedSetting は、この種類の副作用が及ぶ設定のうち、reco が観測する設定の形と真を、設定の定義 d の事実から返す。
// 捨てる形の取得条件の種類は下位の設定、値を変える副作用 (設定の依存関係から導いたものを含む) の種類は受ける設定である。
// 観測しない設定の種類と、Environment の削除で一緒に消えるものの種類は、設定の識別を持たないため偽を返す。
func (k SideEffectKind) ObservedSetting(d Definitions) (setting.Key, bool) {
	for _, c := range d.UpperStateRetrievals {
		if kind, ok := c.DiscardedSideEffect(); ok && kind == k {
			return c.lower, true
		}
	}
	for _, e := range d.valueSideEffects() {
		if e.kind == k {
			return e.affected, true
		}
	}
	return "", false
}
