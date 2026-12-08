package observationview

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
)

func TestUnknownOrNotReturnedText(t *testing.T) {
	cases := []struct {
		name   string
		reason observation.UnavailableReason
		want   string
	}{
		{
			name:   "an unknown value is the unknown value text",
			reason: observation.UnverifiableUnknownValue,
			want:   "unavailable (GitHub returned a value that reco does not know)",
		},
		{
			name:   "a value not returned is the not returned text",
			reason: observation.UnverifiableNotReturned,
			want:   "unavailable (GitHub did not return the value)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unknownOrNotReturnedText("reviewers", tc.reason); got != tc.want {
				t.Errorf("unknownOrNotReturnedText() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("another reason panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("unknownOrNotReturnedText() did not panic for the private repository reason")
			}
		}()
		unknownOrNotReturnedText("reviewers", observation.RepositoryVisibility(repository.VisibilityPrivate))
	})
}
