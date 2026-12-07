package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
)

//trace:checks INV-004
func TestEnvironmentIdentityBasis(t *testing.T) {
	cases := []struct {
		name                   string
		identity               EnvironmentIdentityBasis
		wantID                 observation.EnvironmentID
		wantHasID              bool
		wantCreatedByOperation bool
		wantCreatedByChange    bool
	}{
		{name: "observed identity has its ID and is not a creation", identity: ObservedEnvironmentIdentityBasis(7), wantID: 7, wantHasID: true},
		{name: "creation by a preceding operation has no ID", identity: CreatedByPrecedingOperation(), wantCreatedByOperation: true},
		{name: "creation by a preceding change has no ID and is not a creation by a preceding operation", identity: CreatedByPrecedingChange(), wantCreatedByChange: true},
		{name: "zero value has no basis", identity: EnvironmentIdentityBasis{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, hasID := tc.identity.ID()
			if id != tc.wantID || hasID != tc.wantHasID {
				t.Errorf("ID() = %v, %v, want %v, %v", id, hasID, tc.wantID, tc.wantHasID)
			}
			if got := tc.identity.IsCreatedByPrecedingOperation(); got != tc.wantCreatedByOperation {
				t.Errorf("IsCreatedByPrecedingOperation() = %v, want %v", got, tc.wantCreatedByOperation)
			}
			if got := tc.identity.IsCreatedByPrecedingChange(); got != tc.wantCreatedByChange {
				t.Errorf("IsCreatedByPrecedingChange() = %v, want %v", got, tc.wantCreatedByChange)
			}
		})
	}
}
