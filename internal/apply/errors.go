package apply

import "github.com/tmknom/reco/internal/approval"

// NotApprovedError は、承認の手段が、承認が得られなかったことを返す error。
// 文言と errors.Is の結果を包んだ error のままにするため、Err をそのまま示す。
type NotApprovedError struct {
	Reason approval.NotApprovedReason
	// Err は、承認が得られなかったことを利用者に示す詳細。
	Err error
}

func (e *NotApprovedError) Error() string { return e.Err.Error() }

func (e *NotApprovedError) Unwrap() error { return e.Err }

// PresentationError は、変更計画、承認プロンプト、自動承認の通知のどれかを書けず、承認が成立する前に提示を終えられなかったことを表す。
// 文言と errors.Is の結果を包んだ error のままにするため、Err をそのまま示す。
type PresentationError struct {
	Err error
}

func (e *PresentationError) Error() string { return e.Err.Error() }

func (e *PresentationError) Unwrap() error { return e.Err }
