package execution

import (
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// PreconditionCheck は、更新直前に変更前提を確かめた結果と、それに伴うもの。
// 関係する現在値の変化だけが、変わっていた設定 changedSetting を伴う。
// 副作用として提示した設定や、先行する更新操作が変えた設定が変わっていた場合は、この更新操作が変える設定と異なる。
// 存在すると予定したブランチの不在だけが、そのブランチの名前 absentBranch を伴う。
// 確認不能だけが、更新直前の待機か観測の失敗 operationFailure を伴う。
// 区別と伴うものを別々に持つと、変わっていた設定のない現在値の変化や、失敗のない確認不能のような矛盾した値を作れるため、区別ごとのコンストラクタでだけ作る。ゼロ値は確かめていないことを表す。
type PreconditionCheck struct {
	outcome          PreconditionOutcome
	changedSetting   setting.Unit
	absentBranch     string
	operationFailure OperationFailure
}

// PreconditionOutcome は、変更前提の確認結果の区別。
// 未実行の理由はこの値から導く。PreconditionNotChecked は先行する異常による停止、PreconditionHeld 以外の残りの値は変更前提の不成立に当たる。
// 理由を別のフィールドで持つと、前提は成立したのに理由は停止、のような矛盾した値を作れるため。
type PreconditionOutcome int

const (
	PreconditionNotChecked PreconditionOutcome = iota
	PreconditionUnconfirmed
	PreconditionHeld
	PreconditionIdentityMismatch
	PreconditionCurrentValueChanged
	// PreconditionDeclaredBranchAbsent は、関係する現在値の変化のうち、承認時に存在すると予定したブランチ (デフォルトブランチとして宣言したブランチ) が更新直前に存在しないこと。
	// 報告で、変わった設定ではなくブランチを示すため、PreconditionCurrentValueChanged と分ける。
	PreconditionDeclaredBranchAbsent
)

// HeldPrecondition は、変更前提が成立したことを返す。
func HeldPrecondition() PreconditionCheck {
	return PreconditionCheck{outcome: PreconditionHeld}
}

// IdentityMismatchedPrecondition は、更新直前の観測が承認したリポジトリと同じ実体を指さなかったことを返す。
func IdentityMismatchedPrecondition() PreconditionCheck {
	return PreconditionCheck{outcome: PreconditionIdentityMismatch}
}

// DeclaredBranchAbsentPrecondition は、承認時に存在すると予定したブランチ branch が更新直前に存在しなかったことを返す。
func DeclaredBranchAbsentPrecondition(branch string) PreconditionCheck {
	return PreconditionCheck{outcome: PreconditionDeclaredBranchAbsent, absentBranch: branch}
}

// ChangedPrecondition は、関係する現在値が設定 unit で変わっていたことを返す。
func ChangedPrecondition(unit setting.Unit) PreconditionCheck {
	return PreconditionCheck{outcome: PreconditionCurrentValueChanged, changedSetting: unit}
}

// UnconfirmedPrecondition は、更新直前の待機か観測の失敗 failure で変更前提を確かめられなかったことを返す。
// 失敗は、失敗した操作の error から作る。Go の型は error が nil でないことを表せないため、error のない失敗は止まる。
// 受け付けると、要求の失敗の種類を示せない確認不能を黙って記録するため。
func UnconfirmedPrecondition(failure OperationFailure) PreconditionCheck {
	if failure.err == nil {
		return invariant.Violated[PreconditionCheck]("execution: unconfirmed precondition without the error of the failed operation")
	}
	return PreconditionCheck{outcome: PreconditionUnconfirmed, operationFailure: failure}
}

// Outcome は、確認結果の区別を返す。
func (c PreconditionCheck) Outcome() PreconditionOutcome {
	return c.outcome
}

// ChangedSetting は、関係する現在値の変化で変わっていた設定を返す。ほかの区別ではゼロ値を返す。
func (c PreconditionCheck) ChangedSetting() setting.Unit {
	return c.changedSetting
}

// AbsentBranch は、存在すると予定したブランチの不在で、存在しなかったブランチの名前を返す。ほかの区別では空文字列を返す。
func (c PreconditionCheck) AbsentBranch() string {
	return c.absentBranch
}

// OperationFailure は、確認不能の原因になった待機か観測の失敗を返す。ほかの区別ではゼロ値を返す。
func (c PreconditionCheck) OperationFailure() OperationFailure {
	return c.operationFailure
}

// held は、変更前提が成立したかを返す。
func (c PreconditionCheck) held() bool {
	return c.outcome == PreconditionHeld
}

// checkPrecondition は、承認した更新操作を更新直前の観測と照らし、更新してよいかを判定する。
// 関係する現在値の変化には、変わっていた設定のうち基準の並びで最初のものを伴わせる。
// 並びは changeplan が報告に優先する順に並べている。
// 別のリポジトリの値を承認時に予定した値と比べても意味がないため、同一性を現在値より先に確かめる。
// 存在すると予定したブランチは、その基準の現在値を確かめたあとに確かめる。デフォルトブランチが宣言したブランチに変わっていれば、観測はその存在を読まないため。
// 基準のない更新操作を成立にすると何も確かめずに更新するため止まる。
func checkPrecondition(approvedID repository.ID, operation changeplan.UpdateOperation, observed observation.Result, created createdEnvironmentBases) PreconditionCheck {
	if len(operation.PreconditionBases) == 0 {
		return invariant.Violated[PreconditionCheck]("execution: %s has no precondition basis to check before the update", operation.Unit().String())
	}
	if observed.RepositoryID() != approvedID {
		return IdentityMismatchedPrecondition()
	}
	for _, basis := range operation.PreconditionBases {
		if !matchesPreconditionBasis(basis, observed, created) {
			return ChangedPrecondition(basis.Unit)
		}
		if branch, ok := anticipatedExistingBranchOf(basis); ok && !observed.NamedBranchExists(branch) {
			return DeclaredBranchAbsentPrecondition(branch)
		}
	}
	return HeldPrecondition()
}

// anticipatedExistingBranchOf は、基準 basis が存在を予定するブランチの名前と真を返す。予定しなければ偽を返す。
// 空のブランチ名は入力の検証が拒否するため、空文字列を予定のないことに使う。
func anticipatedExistingBranchOf(basis changeplan.PreconditionBasis) (string, bool) {
	return basis.AnticipatedExistingBranch, basis.AnticipatedExistingBranch != ""
}

// matchesPreconditionBasis は、変更前提の基準 basis の設定が、更新直前の観測 observed で承認時に予定した値と同じかを返す。
// Environment そのものは、存在に加えて同一性を確かめるため、一覧から一度だけ引いた観測結果で両方を比べる。
func matchesPreconditionBasis(basis changeplan.PreconditionBasis, observed observation.Result, created createdEnvironmentBases) bool {
	switch basis.Unit.Key() {
	case setting.EnvironmentResource:
		return matchesAnticipatedEnvironment(basis, observed.Environments().Lookup(basis.Unit.Environment()), created)
	case setting.RulesetResource:
		return matchesAnticipatedRuleset(basis, observed.Rulesets().Lookup(basis.Unit.Ruleset()))
	default:
		return matchesAnticipatedValue(basis.AnticipatedValue, observed.Setting(basis.Unit))
	}
}

// matchesAnticipatedValue は、関係する現在値 current が承認時に予定した値 anticipated と、ドメインモデルの承認と変更前提の意味で同じかを返す。
// 予定した値を期待値として、期待値の充足で比べる。
// 観測不能の理由は値に対して読めないため、両方が観測不能のときだけ理由を比べる。
func matchesAnticipatedValue(anticipated changeplan.AnticipatedValue, current observation.SettingObservation[setting.Value]) bool {
	anticipatedValue, anticipatedHasValue := anticipated.Value()
	currentValue, currentObserved := current.Value()
	switch {
	case anticipatedHasValue && currentObserved:
		return anticipatedValue.SatisfiedBy(currentValue)
	case !anticipatedHasValue && !currentObserved:
		return anticipated.UnavailableReason() == current.UnavailableReason()
	default:
		return false
	}
}

// matchesAnticipatedEnvironment は、Environment そのものの基準 basis が、更新直前に引いた観測結果 current と同じかを返す。
// 存在はリポジトリ設定と同じ判定で比べる。判定できない名前が現れた観測は、存在しないことを意味しないため、存在しないと予定した基準と同じにならない。
// 存在すると予定したときは、さらに同じ実体かを確かめる。同じ名前で作り直された Environment は、承認した変更の相手ではないため、ID が違えば同じとしない。
// 綴りは比べない。中の設定は、削除の基準でだけ、承認の前に示した削除で失われるものとして、存在と同じ観測で比べる (matchesAnticipatedEnvironmentDeletionLoss)。
// 削除は中の設定ごと Environment を消し、承認のあとに変わった中身を示さないまま失わせるためである。ほかの基準では比べない。
// 同じ論理的な設定変更が作成した Environment は、作成に続く最初の更新操作では ID の基準がまだなく (created.inChange がゼロ値)、存在だけで足りる。
// 承認の時点で ID が定まらないため。それより後の更新操作では、created.inChange の ID と比べる。
// 存在するか存在しないかのどちらでもない基準 (観測不能、ゼロ値) は承認の前に適用不能として止め、存在すると予定した基準には changeplan が同一性の基準を必ず添え、
// 削除で失われるものを載せた基準には計画時の ID の基準を必ず添える。先行する論理的な設定変更が作成した Environment は、その変更が完了しなければ後続を開始しないため必ず持つ。
// どれかが破れた形を受け付けると、確かめていない Environment を更新し得るため、更新直前の観測によらず止まる。
func matchesAnticipatedEnvironment(basis changeplan.PreconditionBasis, current observation.EnvironmentObservation, created createdEnvironmentBases) bool {
	anticipated, ok := basis.AnticipatedValue.Value()
	if !ok {
		return invariant.Violated[bool]("execution: %s is anticipated to be neither present nor absent", basis.Unit.String())
	}
	identity := basis.EnvironmentIdentityBasis
	_, hasID := identity.ID()
	if anticipated.Equal(setting.Present()) && !hasID && !identity.IsCreatedByPrecedingOperation() && !identity.IsCreatedByPrecedingChange() {
		return invariant.Violated[bool]("execution: %s is anticipated to exist without an identity to check", basis.Unit.String())
	}
	if basis.AnticipatedEnvironmentDeletionLoss != nil && !hasID {
		return invariant.Violated[bool]("execution: %s has the loss of its deletion anticipated without an ID to check", basis.Unit.String())
	}
	createdByPrecedingChange, hasCreatedByPrecedingChange := created.byPrecedingChanges.environments.Lookup(basis.Unit.Environment()).Existing()
	if identity.IsCreatedByPrecedingChange() && !hasCreatedByPrecedingChange {
		return invariant.Violated[bool]("execution: %s is anticipated to be created by a preceding change that created no such environment", basis.Unit.String())
	}
	if !matchesAnticipatedValue(basis.AnticipatedValue, current.SettingObservation()) {
		return false
	}
	existing, exists := current.Existing()
	if !exists {
		return true
	}
	if id, ok := identity.ID(); ok {
		if existing.ID != id {
			return false
		}
		return basis.AnticipatedEnvironmentDeletionLoss == nil || matchesAnticipatedEnvironmentDeletionLoss(*basis.AnticipatedEnvironmentDeletionLoss, existing)
	}
	if identity.IsCreatedByPrecedingChange() {
		return existing.ID == createdByPrecedingChange.ID
	}
	base, hasBase := created.inChange.Existing()
	return !hasBase || existing.ID == base.ID
}

// matchesAnticipatedEnvironmentDeletionLoss は、承認の前に示した削除で失われるもの anticipated が、更新直前に引いた Environment current と同じかを返す。
// 失われる値は観測値どうしのため、値の同一で比べる。承認のあとに知らない種類の保護ルール、知らない値、返らなかった値が現れて失われる値を示せなくなった Environment は、同じとしない。
// 変数と Secret の一覧は、件数が同じで、予定したどの要素にも同じ要素が現在の一覧にあれば同じとする。並びは GitHub の返す順で、承認の意味を持たないため比べない。
// 変数は名前と値を、Secret は名前と updated_at の文字列を比べる。Secret は値を読めないため、登録し直されたことを updated_at で見分ける。
// 変数か Secret の一覧を読んでいない Environment では止まる。読んでいない一覧を空として比べると、承認のあとに足されたものごと消すため。
func matchesAnticipatedEnvironmentDeletionLoss(anticipated changeplan.EnvironmentDeletionLoss, current observation.Environment) bool {
	variables := current.Variables()
	secrets := current.Secrets()
	deletedValue, ok := current.DeletedValue().Value()
	return ok && deletedValue.Equal(anticipated.DeletedValue) &&
		sameElements(anticipated.Variables, variables.Existing, sameVariable) &&
		sameElements(anticipated.Secrets, secrets.Existing, sameEnvironmentSecret)
}

// sameElements は、anticipated と current が、same で同じとする要素を並びによらず持つかを返す。
// 名前の重複のない一覧どうしを比べるため、件数が同じで、anticipated のどの要素にも同じ要素が current にあれば同じとする。
func sameElements[T any](anticipated, current []T, same func(T, T) bool) bool {
	if len(anticipated) != len(current) {
		return false
	}
	for _, a := range anticipated {
		if !slices.ContainsFunc(current, func(c T) bool { return same(a, c) }) {
			return false
		}
	}
	return true
}

// sameVariable は、変数 a と b の名前と値が同じかを返す。名前は、GitHub が大文字にして保存するため、照合と同じ鍵で比べる。
func sameVariable(a, b observation.Variable) bool {
	return setting.FoldVariableName(a.Name) == setting.FoldVariableName(b.Name) && a.Value == b.Value
}

// sameEnvironmentSecret は、Secret a と b の名前と updated_at が同じかを返す。
// 名前は綴りのまま比べる。どちらも GitHub が保存した綴りで、綴りが変わるのは登録し直したときだけのため、大文字小文字を同一視する必要がない。
func sameEnvironmentSecret(a, b observation.EnvironmentSecret) bool {
	return a.Name == b.Name && a.UpdatedAt == b.UpdatedAt
}

// matchesAnticipatedRuleset は、Ruleset そのものの基準 basis が、更新直前に名前で引いた観測結果 current と同じかを返す。
// 綴りは比べない。
// 存在するか存在しないかのどちらでもない基準 (観測不能、ゼロ値) は承認の前に適用不能として止め、値を伴う存在の基準には changeplan が ID の基準を必ず添える。
// どちらかが破れた形を受け付けると、確かめていない Ruleset を置き換えるか消し得るため、更新直前の観測によらず止まる。
func matchesAnticipatedRuleset(basis changeplan.PreconditionBasis, current observation.RulesetObservation) bool {
	anticipated, ok := basis.AnticipatedValue.Value()
	if !ok {
		return invariant.Violated[bool]("execution: %s is anticipated to be neither present nor absent", basis.Unit.String())
	}
	id, hasID := basis.RulesetIdentityBasis.ID()
	if !anticipated.Equal(setting.Absent()) && !hasID {
		return invariant.Violated[bool]("execution: %s is anticipated to exist without an identity to check", basis.Unit.String())
	}
	if !matchesAnticipatedValue(basis.AnticipatedValue, current.SettingObservation()) {
		return false
	}
	existing, exists := current.Existing()
	return !exists || existing.ID == id
}

// environmentCreatedIn は、change が先頭の更新操作で作成する Environment の ID の基準を、更新直前の観測の並び before から引く。
// 基準は、作成に続く最初の更新操作の変更前提が成立した観測 before[1] の、その名前の Environment である。
// 基準がないことはゼロ値で表す。
// before[1] は Environment が存在することを確かめて変更前提が成立した観測のため、存在しなければ止まる。
// 作成でない変更が、先行する更新操作による作成を基準に持つ形も、ID を比べないまま更新することになるため止まる。
func environmentCreatedIn(change changeplan.LogicalChange, before []observation.Result) observation.EnvironmentObservation {
	creation := change.Operations[0]
	if !creation.CreatesEnvironment() {
		for _, operation := range change.Operations {
			for _, basis := range operation.PreconditionBases {
				if basis.EnvironmentIdentityBasis.IsCreatedByPrecedingOperation() {
					return invariant.Violated[observation.EnvironmentObservation]("execution: %s expects an environment created by a preceding update in a change without a creation", operation.Unit().String())
				}
			}
		}
		return observation.EnvironmentObservation{}
	}
	if len(before) < 2 {
		return observation.EnvironmentObservation{}
	}
	created := before[1].Environments().Lookup(creation.Unit().Environment())
	if _, ok := created.Existing(); !ok {
		return invariant.Violated[observation.EnvironmentObservation]("execution: %s does not exist in the read before the first update after its creation", creation.Unit().String())
	}
	return created
}

// precedingUpdateNotReflected は、observed が、直前の先行する更新操作の変更前提をそのまま満たすか、
// つまり先行する更新操作の直前の状態のままかを返す。先行する更新操作がなければ偽を返す。
// 先行する更新操作の直前の値でも予定どおりの値でもない値は、反映の遅れでは説明できないため偽になる。
// created は、後続の更新操作の変更前提と同じ、作成した Environment の基準である。
func precedingUpdateNotReflected(approvedID repository.ID, preceding []changeplan.UpdateOperation, observed observation.Result, created createdEnvironmentBases) bool {
	if len(preceding) == 0 {
		return false
	}
	return checkPrecondition(approvedID, preceding[len(preceding)-1], observed, created).held()
}
