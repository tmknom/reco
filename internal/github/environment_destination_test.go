package github

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
)

// TestEnvironmentDestinationOf は、Environment の更新要求の宛先の綴りを確かめる (Environments の設計の更新方式)。
//
//trace:checks INV-001 INV-004
func TestEnvironmentDestinationOf(t *testing.T) {
	cases := []struct {
		name     string
		declared string
		existing []observation.Environment
		want     string
	}{
		{name: "existing environment is addressed by the observed spelling", declared: "production", existing: []observation.Environment{{ID: 7, Name: "Production"}}, want: "Production"},
		{name: "absent environment is addressed by the declared spelling", declared: "Production", existing: []observation.Environment{{ID: 7, Name: "staging"}}, want: "Production"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EnvironmentDestinationOf(observation.Environments{Existing: tc.existing}, mustEnvironmentName(t, tc.declared)).name; got != tc.want {
				t.Errorf("EnvironmentDestinationOf() = %q, want %q", got, tc.want)
			}
		})
	}
}
