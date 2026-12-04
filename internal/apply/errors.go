package apply

// NotApprovedError は、承認の手段が、承認が得られなかったことを返す error。
// 文言と errors.Is の結果を包んだ error のままにするため、Err をそのまま示す。
type NotApprovedError struct {
	Reason NotApprovedReason
	// Err は、承認が得られなかったことを利用者に示す詳細。
	Err error
}

func (e *NotApprovedError) Error() string { return e.Err.Error() }

func (e *NotApprovedError) Unwrap() error { return e.Err }
