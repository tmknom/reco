package jsonresult

// FailureResult は、利用者の操作が結果を作れずに終わったときの機械可読な結果。途中まで得た結果を持たないよう、error だけを持つ。
type FailureResult struct {
	ResultHeader
	Error ErrorDetail `json:"error"`
}

// ErrorDetail は、結果を作れなかった理由。
// Cause と Repository は、Code が ErrorCodeObservationFailed のときだけ持つ。
type ErrorDetail struct {
	Code  ErrorCode `json:"code"`
	Cause Cause     `json:"cause,omitempty"`
	// Repository は、観測に失敗したリポジトリのリポジトリ指定。
	Repository string `json:"repository,omitempty"`
	// Message は、stderr のエラーの1行と同じ文。外部契約にしない。
	Message string `json:"message"`
}

// ErrorCode は、結果を作れなかった理由の分類。受け手の取れる行動が変わる単位で分けた閉じた列挙で、値の一覧が JSON の契約である。
type ErrorCode string

const (
	ErrorCodeInvalidInput           ErrorCode = "invalid_input"
	ErrorCodeCredentialsUnavailable ErrorCode = "credentials_unavailable"
	ErrorCodeObservationFailed      ErrorCode = "observation_failed"
	ErrorCodeInterrupted            ErrorCode = "interrupted"
	ErrorCodePresentationFailed     ErrorCode = "presentation_failed"
	ErrorCodeInternalError          ErrorCode = "internal_error"
)

// ErrorCodes は、すべての ErrorCode を返す。JSON Schema の列挙と食い違えばテストで検出するために使う。
func ErrorCodes() []ErrorCode {
	return []ErrorCode{
		ErrorCodeInvalidInput, ErrorCodeCredentialsUnavailable, ErrorCodeObservationFailed,
		ErrorCodeInterrupted, ErrorCodePresentationFailed, ErrorCodeInternalError,
	}
}

// NewFailureResult は、理由 detail の失敗結果を返す。
func NewFailureResult(detail ErrorDetail) FailureResult {
	return FailureResult{ResultHeader: NewResultHeader(StatusErrored), Error: detail}
}
