// Package approval は、承認と実行の文脈の語のうち、承認を求める側が持つ承認方法と承認の結果の区別を持つ。
package approval

// Method は、利用者が選んだ承認方法。承認を求めなかった実行でも一つ定まる。
type Method int

const (
	Interactive Method = iota + 1
	Automatic
)

// Result は、承認の結果の区別。
type Result int

const (
	NotRequested Result = iota + 1
	Approved
	NotApproved
)

// NotApprovedReason は、承認が得られない形。
type NotApprovedReason int

const (
	Declined NotApprovedReason = iota + 1
	TerminalUnavailable
	Interrupted
)
