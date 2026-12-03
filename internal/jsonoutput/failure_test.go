package jsonoutput

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutputtest"
)

//trace:checks FR-014 QR-002
func TestNewFailureResult(t *testing.T) {
	strict := jsonoutputtest.Strict(t, schemaPath, nil)
	cases := []struct {
		name   string
		detail ErrorDetail
		want   string
	}{
		{
			name:   "an observation failure has the cause and the repository",
			detail: ErrorDetail{Code: ErrorCodeObservationFailed, Cause: CauseNotFound, Repository: "example/missing", Message: "fetch repository example/missing: not found"},
			want: `{"format_version": "v1alpha1", "status": "errored", "error": {
				"code": "observation_failed", "cause": "not_found", "repository": "example/missing", "message": "fetch repository example/missing: not found"}}`,
		},
		{
			name:   "another failure has neither the cause nor the repository",
			detail: ErrorDetail{Code: ErrorCodeCredentialsUnavailable, Message: "no token"},
			want:   `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "credentials_unavailable", "message": "no token"}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, NewFailureResult(tc.detail))
			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("NewFailureResult() = %v, want %v", got, want)
			}
			if err := strict.Validate(got); err != nil {
				t.Errorf("the failure result does not conform to the schema: %v", err)
			}
		})
	}
}

// TestFailureSchema_RejectsBrokenShapes は、未知のフィールドの拒否に頼らず、公開するスキーマ自身が失敗結果の区別を守ることを確かめる。
//
//trace:checks FR-014 QR-002
func TestFailureSchema_RejectsBrokenShapes(t *testing.T) {
	published := jsonoutputtest.Published(t, schemaPath, nil)
	cases := []struct {
		name     string
		instance string
	}{
		{name: "an observation failure without the cause", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "observation_failed", "repository": "o/r", "message": "m"}}`},
		{name: "an observation failure without the repository", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "observation_failed", "cause": "not_found", "message": "m"}}`},
		{name: "another failure with the cause", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "interrupted", "cause": "communication_failure", "message": "m"}}`},
		{name: "another failure with the repository", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "internal_error", "repository": "o/r", "message": "m"}}`},
		{name: "a failure without the message", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "internal_error"}}`},
		{name: "a failure with an unknown code", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "new_code", "message": "m"}}`},
		{name: "a failure with a partial result", instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "internal_error", "message": "m"}, "repository": {"settings": [], "resources": []}}`},
		{name: "an error with a status other than errored", instance: `{"format_version": "v1alpha1", "status": "succeeded", "error": {"code": "internal_error", "message": "m"}}`},
		{name: "a failure without the format version", instance: `{"status": "errored", "error": {"code": "internal_error", "message": "m"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if published.Validate(decodeJSON(t, tc.instance)) == nil {
				t.Errorf("the schema accepts %s", tc.instance)
			}
		})
	}
}
