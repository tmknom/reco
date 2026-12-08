package observationview

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteRepositoryVariables(t *testing.T) {
	cases := []struct {
		name      string
		variables []observation.Variable
		want      string
	}{
		{
			name:      "no variables shows none as a comment on the key",
			variables: []observation.Variable{},
			want:      "      # variables: none\n",
		},
		{
			name:      "variables are shown as keys under actions",
			variables: []observation.Variable{{Name: "RELEASE", Value: "1.27"}},
			want:      "      variables:\n        - name: \"RELEASE\"\n          value: \"1.27\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeRepositoryVariables(&b, observationtest.ResultOf(observationtest.RepositoryVariables(tc.variables...)))
			if b.String() != tc.want {
				t.Errorf("writeRepositoryVariables() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestWriteEnvironmentVariables(t *testing.T) {
	cases := []struct {
		name      string
		variables observation.Variables
		want      string
	}{
		{
			name:      "no variables shows none as a comment on the key",
			variables: observation.Variables{Existing: []observation.Variable{}},
			want:      "        # variables: none\n",
		},
		{
			name:      "variables are shown as keys under the environment",
			variables: observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "eu"}}},
			want:      "        variables:\n          - name: \"REGION\"\n            value: \"eu\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeEnvironmentVariables(&b, tc.variables)
			if b.String() != tc.want {
				t.Errorf("writeEnvironmentVariables() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestWriteVariableLines(t *testing.T) {
	longValue := strings.Repeat("a", 48_000)
	cases := []struct {
		name      string
		variables observation.Variables
		want      string
	}{
		{
			name: "variables are shown in the given order with quoted names and values after the prefix",
			variables: observation.Variables{Existing: []observation.Variable{
				{Name: "RELEASE", Value: "1.27"},
				{Name: "APP", Value: "true"},
			}},
			want: "> variables:\n" +
				">   - name: \"RELEASE\"\n>     value: \"1.27\"\n" +
				">   - name: \"APP\"\n>     value: \"true\"\n",
		},
		{
			name:      "an empty value is shown as an empty string",
			variables: observation.Variables{Existing: []observation.Variable{{Name: "EMPTY", Value: ""}}},
			want:      "> variables:\n>   - name: \"EMPTY\"\n>     value: \"\"\n",
		},
		{
			name:      "a long value is shown without truncation",
			variables: observation.Variables{Existing: []observation.Variable{{Name: "LONG", Value: longValue}}},
			want:      "> variables:\n>   - name: \"LONG\"\n>     value: \"" + longValue + "\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeVariableLines(&b, "> ", setting.RepositoryVariable, tc.variables)
			if b.String() != tc.want {
				t.Errorf("writeVariableLines() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}
