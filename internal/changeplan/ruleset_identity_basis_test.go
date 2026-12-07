package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
)

//trace:checks INV-004
func TestRulesetIdentityBasis(t *testing.T) {
	cases := []struct {
		name      string
		identity  RulesetIdentityBasis
		wantID    observation.RulesetID
		wantHasID bool
	}{
		{name: "observed identity has its ID", identity: ObservedRulesetIdentityBasis(42), wantID: 42, wantHasID: true},
		{name: "observed identity of ID 0 still has a basis", identity: ObservedRulesetIdentityBasis(0), wantHasID: true},
		{name: "zero value has no basis", identity: RulesetIdentityBasis{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, hasID := tc.identity.ID()
			if id != tc.wantID || hasID != tc.wantHasID {
				t.Errorf("ID() = %v, %v, want %v, %v", id, hasID, tc.wantID, tc.wantHasID)
			}
		})
	}
}
