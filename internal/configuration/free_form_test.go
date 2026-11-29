package configuration

import (
	"strings"
	"testing"
)

//trace:checks FR-001
func TestValidateDescription(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		wantErr string
	}{
		{name: "empty description is the unset value and accepted", text: ""},
		{name: "plain description is accepted", text: "Repository Configurator"},
		{name: "zero width space is not whitespace and accepted", text: "\u200b"},
		{name: "emoji is accepted", text: "reco \U0001F600"},
		{name: "description longer than the observed GitHub limit is accepted", text: strings.Repeat("a", 351)},
		{name: "tab is rejected as a control character", text: "a\tb", wantErr: "must not contain control characters; found U+0009"},
		{name: "line feed is rejected as a control character", text: "a\nb", wantErr: "must not contain control characters; found U+000A"},
		{name: "NUL is rejected as a control character", text: "a\x00b", wantErr: "must not contain control characters; found U+0000"},
		{name: "DEL is rejected as a control character", text: "a\x7fb", wantErr: "must not contain control characters; found U+007F"},
		{name: "NEL is rejected as a control character", text: "a\u0085b", wantErr: "must not contain control characters; found U+0085"},
		{name: "last C1 control is rejected as a control character", text: "a\u009fb", wantErr: "must not contain control characters; found U+009F"},
		{name: "first control character is reported", text: "\x01a\x00", wantErr: "found U+0001"},
		{name: "single space is rejected as whitespace only", text: " ", wantErr: "must not consist only of whitespace"},
		{name: "no-break space is rejected as whitespace only", text: "\u00a0", wantErr: "must not consist only of whitespace"},
		{name: "ideographic space is rejected as whitespace only", text: "\u3000", wantErr: "must not consist only of whitespace"},
		{name: "em space and line separator are rejected as whitespace only", text: "\u2003\u2028", wantErr: "must not consist only of whitespace"},
		{name: "whitespace with a tab is rejected as a control character first", text: " \t ", wantErr: "must not contain control characters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateDescription(tc.text)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateDescription(%q) = %v, want nil", tc.text, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("validateDescription(%q) = %v, want an error containing %q", tc.text, err, tc.wantErr)
			}
		})
	}
}

//trace:checks FR-001
func TestValidateHomepage(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		wantErr string
	}{
		{name: "empty homepage is the unset value and accepted", text: ""},
		{name: "URL is accepted", text: "https://example.com"},
		{name: "text that is not a URL is accepted", text: "not a url"},
		{name: "whitespace only is accepted because GitHub saves it as sent", text: " "},
		{name: "control characters are accepted because GitHub saves them as sent", text: "a\tb\n\x00"},
		{name: "last 3-byte character is accepted", text: "\uffff"},
		{name: "homepage longer than the observed GitHub limit is accepted", text: strings.Repeat("a", 256)},
		{name: "first 4-byte character is rejected", text: "\U00010000", wantErr: "must not contain characters that take 4 bytes in UTF-8, such as emoji; found U+10000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateHomepage(tc.text)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateHomepage(%q) = %v, want nil", tc.text, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("validateHomepage(%q) = %v, want an error containing %q", tc.text, err, tc.wantErr)
			}
		})
	}
}
