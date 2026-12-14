package settingdef

import "github.com/tmknom/reco/internal/setting"

// UpdatePrerequisite は更新の前提で、依存する設定の更新を GitHub が受け付ける、前提の設定の求める状態と、満たさないときの GitHub の応答の組。
// フィールドを公開しないのは、応答が拒否でない前提は、更新直前に確かめる一つの値 (求める状態そのもの) を必ず持つ状態を、
// RejectedWithout、UnchangedWithout、PrerequisiteChangedWithout を通してしか作れなくするため。
type UpdatePrerequisite struct {
	dependent    setting.Key
	prerequisite setting.Key
	required     RequiredState
	// onlyWhenDesired は、前提が要る遷移を限るときだけ持つ、前提が要る依存する設定の期待値。nil なら両向きに要る。
	onlyWhenDesired *setting.Value
	response        UnsatisfiedResponse
	// anticipated は、応答が拒否でない前提が持つ、更新直前に前提の設定が取っていると見込む値。
	anticipated setting.Value
	// rejectionStatus は、応答が拒否の前提が持つ、拒否の応答の HTTP ステータス。
	rejectionStatus int
}

// RequiredState は、設定の値に求める状態で、値か、担当者が一人以上いることのどちらか。
type RequiredState struct {
	value     setting.Value
	reviewers bool
}

// UnsatisfiedResponse は、前提を満たさない更新への GitHub の応答。
// 拒否なら前提を誤って見込んでも更新操作の失敗として現れるが、成功を応答するなら反映されない更新を成功と取り違えるため、確かめ方を分ける。
type UnsatisfiedResponse int

// ゼロ値を定義済みの応答と取り違えないよう 1 から始める。
const (
	// ResponseRejected は、GitHub が更新を拒否して値を変えないこと。
	ResponseRejected UnsatisfiedResponse = iota + 1
	// ResponseAcceptedUnchanged は、GitHub が成功を応答して値を変えないこと。
	ResponseAcceptedUnchanged
	// ResponseAcceptedChangingPrerequisite は、GitHub が成功を応答し、前提の設定を求める状態に変えること。
	ResponseAcceptedChangingPrerequisite
)

// RejectedWithout は、前提の設定 prerequisite が状態 required でないと GitHub が dependent の更新をステータス status の応答で拒否する、更新の前提を返す。
func RejectedWithout(dependent, prerequisite setting.Key, required RequiredState, status int) UpdatePrerequisite {
	return UpdatePrerequisite{dependent: dependent, prerequisite: prerequisite, required: required, response: ResponseRejected, rejectionStatus: status}
}

// UnchangedWithout は、前提の設定 prerequisite が値 value でないと、GitHub が dependent の更新に成功を応答して値を変えない、更新の前提を返す。
func UnchangedWithout(dependent, prerequisite setting.Key, value setting.Value) UpdatePrerequisite {
	return UpdatePrerequisite{dependent: dependent, prerequisite: prerequisite, required: RequiresValue(value), response: ResponseAcceptedUnchanged, anticipated: value}
}

// PrerequisiteChangedWithout は、前提の設定 prerequisite が値 value でないと、GitHub が dependent の更新に成功を応答して前提の設定を value に変える、更新の前提を返す。
func PrerequisiteChangedWithout(dependent, prerequisite setting.Key, value setting.Value) UpdatePrerequisite {
	return UpdatePrerequisite{dependent: dependent, prerequisite: prerequisite, required: RequiresValue(value), response: ResponseAcceptedChangingPrerequisite, anticipated: value}
}

// OnlyWhenDesired は、前提が要る遷移を、依存する設定の期待値が v の変更に限った更新の前提を返す。
func (p UpdatePrerequisite) OnlyWhenDesired(v setting.Value) UpdatePrerequisite {
	p.onlyWhenDesired = &v
	return p
}

// Dependent は、依存する設定を返す。
func (p UpdatePrerequisite) Dependent() setting.Key {
	return p.dependent
}

// Prerequisite は、前提の設定を返す。
func (p UpdatePrerequisite) Prerequisite() setting.Key {
	return p.prerequisite
}

// Required は、前提の設定に求める状態を返す。
func (p UpdatePrerequisite) Required() RequiredState {
	return p.required
}

// Response は、前提を満たさない更新への GitHub の応答を返す。
func (p UpdatePrerequisite) Response() UnsatisfiedResponse {
	return p.response
}

// AppliesTo は、依存する設定を期待値 desired にする変更が、この前提を要するかを返す。
func (p UpdatePrerequisite) AppliesTo(desired setting.Value) bool {
	return p.onlyWhenDesired == nil || desired.Equal(*p.onlyWhenDesired)
}

// RejectsWith は、前提を満たさない更新を GitHub がステータス status の応答で拒否するかを返す。
func (p UpdatePrerequisite) RejectsWith(status int) bool {
	return p.response == ResponseRejected && status == p.rejectionStatus
}

// AnticipatedPrerequisite は、応答が拒否でない前提で、更新直前に前提の設定が取っていると見込む値と真を返す。応答が拒否なら偽を返す。
// 拒否なら、承認のあとに前提が崩れても GitHub が値を変えないため、変更前提で確かめる必要がない。
func (p UpdatePrerequisite) AnticipatedPrerequisite() (setting.Value, bool) {
	if p.response == ResponseRejected {
		return setting.Value{}, false
	}
	return p.anticipated, true
}

// RequiresValue は、設定の値が v であることを求める状態を返す。
func RequiresValue(v setting.Value) RequiredState {
	return RequiredState{value: v}
}

// RequiresReviewers は、設定の値 (担当者の集合) に担当者が一人以上いることを求める状態を返す。
func RequiresReviewers() RequiredState {
	return RequiredState{reviewers: true}
}

// SatisfiedBy は、設定の値 v が、この求める状態を満たすかを返す。
func (r RequiredState) SatisfiedBy(v setting.Value) bool {
	if r.reviewers {
		return !v.ReviewerSet().HasNoReviewers()
	}
	return r.value.SatisfiedBy(v)
}
