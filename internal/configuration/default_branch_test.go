package configuration

import (
	"strings"
	"testing"
)

//trace:checks FR-001
func TestValidateDefaultBranch(t *testing.T) {
	cases := []struct {
		name    string
		branch  string
		wantErr string
	}{
		{name: "plain branch name is accepted", branch: "main"},
		{name: "name differing from git ref rules is accepted for the existence check to judge", branch: "a..b"},
		{name: "name with refs/heads/ in the middle is accepted", branch: "x/refs/heads/main"},
		{name: "three dots are accepted", branch: "..."},
		{name: "empty name is rejected", branch: "", wantErr: "must not be empty"},
		{name: "refs/heads/ prefix is rejected with the bare name as the fix", branch: "refs/heads/main", wantErr: `must not start with refs/heads/; write "main"`},
		{name: "refs/heads/ alone is rejected without a fix", branch: "refs/heads/", wantErr: "must not start with refs/heads/; write the branch name itself"},
		{name: "single dot is rejected", branch: ".", wantErr: "must not be . or .."},
		{name: "two dots are rejected", branch: "..", wantErr: "must not be . or .."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDefaultBranch(tc.branch)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateDefaultBranch(%q) = %v, want nil", tc.branch, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("validateDefaultBranch(%q) = %v, want an error containing %q", tc.branch, err, tc.wantErr)
			}
		})
	}
}
