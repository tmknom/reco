package jsonoutput

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/observation"
)

//trace:checks FR-014
func TestCauseOf(t *testing.T) {
	cases := []struct {
		kind error
		want Cause
	}{
		{kind: observation.ErrUnauthorized, want: "unauthorized"},
		{kind: observation.ErrForbidden, want: "forbidden"},
		{kind: observation.ErrRateLimited, want: "rate_limited"},
		{kind: observation.ErrNotFound, want: "not_found"},
		{kind: observation.ErrUnprocessable, want: "unprocessable"},
		{kind: observation.ErrConflict, want: "conflict"},
		{kind: observation.ErrRedirect, want: "redirect"},
		{kind: observation.ErrUnexpectedResponse, want: "unexpected_response"},
		{kind: observation.ErrCommunicationFailure, want: "communication_failure"},
		{kind: observation.ErrArchivedRepository, want: "archived_repository"},
	}
	for _, tc := range cases {
		t.Run(string(tc.want), func(t *testing.T) {
			got, ok := CauseOf(fmt.Errorf("fetch repository o/r: %w (HTTP 400)", tc.kind))
			if !ok || got != tc.want {
				t.Errorf("CauseOf() = %q, %v, want %q, true", got, ok, tc.want)
			}
		})
	}

	for _, err := range []error{errors.New("no token"), context.Canceled} {
		t.Run(err.Error()+" has no cause", func(t *testing.T) {
			if got, ok := CauseOf(fmt.Errorf("wrapped: %w", err)); ok {
				t.Errorf("CauseOf() = %q, true, want false", got)
			}
		})
	}
}

func TestCauseOf_CoversEveryFailureKind(t *testing.T) {
	seen := map[Cause]error{}
	for _, kind := range observation.FailureKinds() {
		cause, ok := CauseOf(kind)
		if !ok {
			t.Errorf("CauseOf(%v) has no cause", kind)
			continue
		}
		if other, duplicate := seen[cause]; duplicate {
			t.Errorf("CauseOf(%v) = %q, the same as for %v", kind, cause, other)
		}
		seen[cause] = kind
	}
	for _, cause := range Causes() {
		if _, ok := seen[cause]; !ok {
			t.Errorf("cause %q is not the cause of any failure kind", cause)
		}
	}
	if len(Causes()) != len(slices.Compact(slices.Sorted(slices.Values(Causes())))) {
		t.Errorf("Causes() = %v, has a duplicate", Causes())
	}
}
