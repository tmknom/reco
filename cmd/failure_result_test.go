package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/tmknom/reco/internal/apply"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/jsonresult"
	"github.com/tmknom/reco/internal/repository"
)

//trace:checks FR-014
func TestWriteFailureResultOnError(t *testing.T) {
	target, err := repository.ParseReference("owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	observationFailure := &observation.Failure{Repository: target, Err: fmt.Errorf("fetch repository owner/repo: %w", observation.ErrNotFound)}

	t.Run("the failure result is written when the operation fails before writing", func(t *testing.T) {
		var stdout bytes.Buffer
		got := writeFailureResultOnError(t.Context(), &stdout, func(context.Context, io.Writer) error { return observationFailure })
		if !errors.Is(got, observationFailure) || got.Error() != observationFailure.Error() {
			t.Errorf("writeFailureResultOnError() error = %v, want the operation's error unchanged", got)
		}
		var result map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
			t.Fatalf("stdout %q is not one JSON object: %v", stdout.String(), err)
		}
		if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
			t.Errorf("the failure result does not conform to the schema: %v", err)
		}
		if result["status"] != "errored" {
			t.Errorf("got status %v, want errored", result["status"])
		}
	})

	t.Run("nothing more is written after the operation tried to write its result", func(t *testing.T) {
		var stdout bytes.Buffer
		writeFailure := errors.New("write failed")
		got := writeFailureResultOnError(t.Context(), &stdout, func(_ context.Context, out io.Writer) error {
			_, _ = out.Write([]byte("{"))
			return writeFailure
		})
		if !errors.Is(got, writeFailure) || got.Error() != writeFailure.Error() {
			t.Errorf("writeFailureResultOnError() error = %v, want %v", got, writeFailure)
		}
		if stdout.String() != "{" {
			t.Errorf("got stdout %q, want only what the operation wrote", stdout.String())
		}
	})

	t.Run("nothing is written when the operation succeeds", func(t *testing.T) {
		var stdout bytes.Buffer
		if got := writeFailureResultOnError(t.Context(), &stdout, func(context.Context, io.Writer) error { return nil }); got != nil {
			t.Errorf("writeFailureResultOnError() error = %v, want nil", got)
		}
		if stdout.Len() != 0 {
			t.Errorf("got stdout %q, want empty", stdout.String())
		}
	})

	t.Run("failing to write the failure result keeps the operation's error", func(t *testing.T) {
		got := writeFailureResultOnError(t.Context(), failingWriter{err: errors.New("stdout closed")}, func(context.Context, io.Writer) error { return observationFailure })
		if !errors.Is(got, observation.ErrNotFound) {
			t.Errorf("writeFailureResultOnError() error = %v, want it to wrap the operation's error", got)
		}
		if got.Error() == observationFailure.Error() {
			t.Errorf("writeFailureResultOnError() error = %v, want it to tell that the failure result was not written", got)
		}
	})
}

//trace:checks FR-014 QR-002
func TestFailureDetail(t *testing.T) {
	target, err := repository.ParseReference("Owner/Repo")
	if err != nil {
		t.Fatal(err)
	}
	observationFailure := func(err error) error { return &observation.Failure{Repository: target, Err: err} }
	cases := []struct {
		name string
		err  error
		// interrupted は、操作に渡した ctx が中断済みか。
		interrupted bool
		want        jsonresult.ErrorDetail
	}{
		{
			name:        "gh failure during an interrupt is interrupted, not credentials unavailable",
			err:         fmt.Errorf("%w: set GH_TOKEN: %w", errNoToken, newGitHubCLIError(githubCLIFailed, "", nil)),
			interrupted: true,
			want:        jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeInterrupted},
		},
		{
			name:        "request cut off by an interrupt is interrupted, not a communication failure",
			err:         observationFailure(fmt.Errorf("fetch repository Owner/Repo: %w: %w", observation.ErrCommunicationFailure, context.Canceled)),
			interrupted: true,
			want:        jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeInterrupted},
		},
		{
			name: "missing token is credentials unavailable without a repository",
			err:  fmt.Errorf("%w: set GH_TOKEN: %w", errNoToken, newGitHubCLIError(githubCLINotFound, "", nil)),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeCredentialsUnavailable},
		},
		{
			name: "invalid input is invalid input without a repository",
			err:  fmt.Errorf("plan: %w", changeplan.ErrInvalidInput),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeInvalidInput},
		},
		{
			name: "request failure is observation failed with its cause and the repository the error carries",
			err:  fmt.Errorf("plan: %w", observationFailure(fmt.Errorf("fetch repository Owner/Repo: %w (HTTP 404)", observation.ErrNotFound))),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeObservationFailed, Cause: jsonresult.CauseNotFound, Repository: "Owner/Repo"},
		},
		{
			name: "archived repository is observation failed",
			err:  observationFailure(fmt.Errorf("repository Owner/Repo: %w", observation.ErrArchivedRepository)),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeObservationFailed, Cause: jsonresult.CauseArchivedRepository, Repository: "Owner/Repo"},
		},
		{
			name: "presentation failure of apply is presentation failed without a repository",
			err:  fmt.Errorf("apply: %w", &apply.PresentationError{Err: errors.New("write approval prompt: broken pipe")}),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodePresentationFailed},
		},
		{
			name: "observation error without a kind of failure is internal error",
			err:  observationFailure(errors.New("something reco did not expect")),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeInternalError},
		},
		{
			name: "kind of failure outside an observation error is internal error, since no repository is known",
			err:  fmt.Errorf("fetch repository Owner/Repo: %w (HTTP 404)", observation.ErrNotFound),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeInternalError},
		},
		{
			name: "unclassified error is internal error",
			err:  errors.New("something reco did not expect"),
			want: jsonresult.ErrorDetail{Code: jsonresult.ErrorCodeInternalError},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.interrupted {
				cancel()
			}
			tc.want.Message = tc.err.Error()
			if got := failureDetail(ctx, tc.err); got != tc.want {
				t.Errorf("failureDetail() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
