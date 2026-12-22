package configuration

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

//trace:checks FR-001
func TestDocumentTopicsValue(t *testing.T) {
	twenty := make([]string, 20)
	for i := range twenty {
		twenty[i] = fmt.Sprintf("t%d", i)
	}
	cases := []struct {
		name     string
		src      string
		want     []string
		wantPath string
		wantErr  string
	}{
		{name: "topics are read in the declared order", src: "[go, cli]\n", want: []string{"go", "cli"}},
		{name: "an empty sequence is read as non-nil empty to remove every topic", src: "[]\n", want: []string{}},
		{name: "twenty topics are accepted", src: "[" + strings.Join(twenty, ", ") + "]\n", want: twenty},
		{name: "twenty-one topics are rejected", src: "[" + strings.Join(twenty, ", ") + ", t20]\n", wantPath: "v", wantErr: "must not have more than 20 topics; got 21"},
		{name: "a scalar is rejected as not a sequence", src: "go\n", wantPath: "v", wantErr: "must be a sequence"},
		{name: "null is rejected", src: "~\n", wantPath: "v", wantErr: "must not be null"},
		{name: "a null element is rejected", src: "[null]\n", wantPath: "v[0]", wantErr: "must not be null"},
		{name: "an unquoted number is rejected with the quoted form as the fix", src: "[2026]\n", wantPath: "v[0]", wantErr: `must be a string; got 2026; write "2026" in quotes`},
		{name: "an unquoted date is rejected with the quoted form as the fix", src: "[2026-01-01]\n", wantPath: "v[0]", wantErr: `write "2026-01-01" in quotes`},
		{name: "unquoted yes, no, on, and off are read as names", src: "[yes, no, on, off]\n", want: []string{"yes", "no", "on", "off"}},
		{name: "an unquoted Yes is rejected for the lowercase rule, not as a non-string", src: "[Yes]\n", wantPath: "v[0]", wantErr: `must be lowercase because GitHub saves topics in lowercase; write "yes"`},
		{name: "an invalid name is rejected", src: "[go, \"-go\"]\n", wantPath: "v[1]", wantErr: `got "-go"`},
		{name: "a duplicate name is rejected pointing at the first one", src: "[go, cli, go]\n", wantPath: "v[2]", wantErr: `duplicate topic "go"; same as v[0]`},
		{name: "an element error is reported before too many topics", src: "[" + strings.Join(twenty, ", ") + ", T]\n", wantPath: "v[20]", wantErr: `write "t"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.topicsValue(doc.root, "v")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("topicsValue() error = %v, want it to start with %q and contain %q", err, tc.wantPath+" (", tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("topicsValue() error = %v", err)
			}
			if got == nil || !slices.Equal(got, tc.want) {
				t.Errorf("topicsValue() = %#v, want %#v", got, tc.want)
			}
		})
	}

	// 引用符で囲んでも名前の規則に合わない値に、囲んだ表記を直し方として示すと、直し方が誤りになる
	for _, src := range []string{"[1.5]\n", "[[go]]\n", "[{go: 1}]\n"} {
		t.Run("an element that is not a topic name even when quoted is rejected without a fix: "+strings.TrimSpace(src), func(t *testing.T) {
			doc := decodeSnippet(t, src)
			_, err := doc.topicsValue(doc.root, "v")
			if err == nil || !strings.HasSuffix(err.Error(), ": must be a string") {
				t.Errorf("topicsValue() error = %v, want it to end with %q", err, ": must be a string")
			}
		})
	}
}

//trace:checks FR-001
func TestValidateTopicName(t *testing.T) {
	const nameRule = "must start with a lowercase letter or number, consist only of lowercase letters, numbers, and hyphens, and be 50 characters or less"
	cases := []struct {
		name    string
		topic   string
		wantErr string
	}{
		{name: "lowercase letters are accepted", topic: "go"},
		{name: "a name starting with a number is accepted", topic: "1password"},
		{name: "a name of numbers only is accepted", topic: "2026"},
		{name: "a trailing hyphen is accepted", topic: "go-"},
		{name: "consecutive hyphens are accepted", topic: "a--b"},
		{name: "fifty characters are accepted", topic: strings.Repeat("a", 50)},
		{name: "fifty-one characters are rejected", topic: strings.Repeat("a", 51), wantErr: nameRule},
		{name: "an empty name is rejected", topic: "", wantErr: nameRule + `; got ""`},
		{name: "a leading hyphen is rejected", topic: "-go", wantErr: nameRule},
		{name: "a space is rejected", topic: "go lang", wantErr: nameRule},
		{name: "an underscore is rejected", topic: "go_lang", wantErr: nameRule},
		{name: "a period is rejected", topic: "go.dev", wantErr: nameRule},
		{name: "a non-ASCII letter is rejected", topic: "日本語", wantErr: nameRule},
		{name: "a control character is shown escaped", topic: "go\n", wantErr: `got "go\n"`},
		{name: "an uppercase name is rejected with its lowercase spelling", topic: "GitHub-Actions", wantErr: `must be lowercase because GitHub saves topics in lowercase; write "github-actions"`},
		{name: "an uppercase name that breaks the rule even in lowercase is rejected for the rule", topic: "Go_Lang", wantErr: nameRule},
		{name: "a non-ASCII uppercase letter is rejected for the rule, not lowercased", topic: "K", wantErr: nameRule},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTopicName(tc.topic)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateTopicName(%q) = %v, want nil", tc.topic, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("validateTopicName(%q) = %v, want an error containing %q", tc.topic, err, tc.wantErr)
			}
		})
	}
}
