package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004
func TestVariables_Lookup(t *testing.T) {
	observed := Variables{Existing: []Variable{{Name: "GO_ARCH", Value: "amd64"}, {Name: "go_version", Value: "1.27"}, {Name: "EMPTY", Value: ""}}}
	cases := []struct {
		name     string
		variable string
		want     SettingObservation[setting.Value]
	}{
		{name: "same spelling returns the value", variable: "GO_ARCH", want: Observed(setting.VariableValue("amd64"))},
		{name: "lower case spelling in the list returns that variable", variable: "GO_VERSION", want: Observed(setting.VariableValue("1.27"))},
		{name: "empty value is an existing variable", variable: "EMPTY", want: Observed(setting.VariableValue(""))},
		{name: "name missing from the list is absent", variable: "GO", want: Observed(setting.Absent())},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Lookup(mustVariableName(t, tc.variable)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Lookup(%q) = %+v, want %+v", tc.variable, got, tc.want)
			}
		})
	}
}
