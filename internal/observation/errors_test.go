package observation

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tmknom/reco/internal/repository"
)

// TestFailure は、観測操作の失敗が、包んだ error の文言と種類を保ち、失敗した Repository を判定に使えることを確かめる。
//
//trace:checks FR-004
func TestFailure(t *testing.T) {
	reference, err := repository.ParseReference("owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	wrapped := fmt.Errorf("fetch repository owner/repo: %w", ErrNotFound)
	var got error = &Failure{Repository: reference, Err: wrapped}

	if got.Error() != wrapped.Error() {
		t.Errorf("Error() = %q, want %q", got.Error(), wrapped.Error())
	}
	if !errors.Is(got, ErrNotFound) {
		t.Errorf("errors.Is(%v, ErrNotFound) = false, want true", got)
	}
	var failure *Failure
	if !errors.As(got, &failure) || failure.Repository != reference {
		t.Errorf("errors.As() = %+v, want the failure of %s", failure, reference)
	}
}

// TestFailureKinds は、観測操作が失敗した種類が互いに区別でき、別の形式へ写すときに一つの失敗が二つの種類に当たらないことを確かめる。
//
//trace:checks FR-004
func TestFailureKinds(t *testing.T) {
	kinds := FailureKinds()
	for i, kind := range kinds {
		for j, other := range kinds {
			if got := errors.Is(kind, other); got != (i == j) {
				t.Errorf("errors.Is(%v, %v) = %v, want %v", kind, other, got, i == j)
			}
		}
	}
}
