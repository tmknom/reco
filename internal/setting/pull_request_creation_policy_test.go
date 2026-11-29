package setting

import "testing"

//trace:checks FR-004
func TestParsePullRequestCreationPolicy(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   PullRequestCreationPolicy
		wantOK bool
	}{
		{name: "all is accepted", input: "all", want: PullRequestCreationPolicyAll, wantOK: true},
		{name: "collaborators_only is accepted", input: "collaborators_only", want: PullRequestCreationPolicyCollaboratorsOnly, wantOK: true},
		{name: "undefined value is rejected", input: "members_only"},
		{name: "different case is rejected", input: "ALL"},
		{name: "surrounding space is rejected", input: " all"},
		{name: "empty string is rejected", input: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParsePullRequestCreationPolicy(tc.input)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParsePullRequestCreationPolicy(%q) = (%q, %t), want (%q, %t)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
