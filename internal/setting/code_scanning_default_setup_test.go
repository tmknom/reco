package setting

import "testing"

//trace:checks FR-004
func TestParseCodeScanningDefaultSetupState(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   CodeScanningDefaultSetupState
		wantOK bool
	}{
		{name: "configured is accepted", input: "configured", want: CodeScanningDefaultSetupConfigured, wantOK: true},
		{name: "not-configured is accepted", input: "not-configured", want: CodeScanningDefaultSetupNotConfigured, wantOK: true},
		{name: "different case is rejected", input: "Configured"},
		{name: "underscore instead of hyphen is rejected", input: "not_configured"},
		{name: "empty string is rejected", input: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseCodeScanningDefaultSetupState(tc.input)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseCodeScanningDefaultSetupState(%q) = (%q, %t), want (%q, %t)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

//trace:checks FR-004
func TestParseCodeScanningQuerySuite(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   CodeScanningQuerySuite
		wantOK bool
	}{
		{name: "default is accepted", input: "default", want: CodeScanningQuerySuiteDefault, wantOK: true},
		{name: "extended is accepted", input: "extended", want: CodeScanningQuerySuiteExtended, wantOK: true},
		{name: "different case is rejected", input: "Default"},
		{name: "empty string is rejected", input: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseCodeScanningQuerySuite(tc.input)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseCodeScanningQuerySuite(%q) = (%q, %t), want (%q, %t)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

//trace:checks FR-004
func TestParseCodeScanningThreatModel(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   CodeScanningThreatModel
		wantOK bool
	}{
		{name: "remote is accepted", input: "remote", want: CodeScanningThreatModelRemote, wantOK: true},
		{name: "remote_and_local is accepted", input: "remote_and_local", want: CodeScanningThreatModelRemoteAndLocal, wantOK: true},
		{name: "hyphen instead of underscore is rejected", input: "remote-and-local"},
		{name: "empty string is rejected", input: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseCodeScanningThreatModel(tc.input)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseCodeScanningThreatModel(%q) = (%q, %t), want (%q, %t)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
