package setting

import (
	"slices"
	"testing"
)

func TestTopicsNotIn(t *testing.T) {
	cases := []struct {
		name           string
		topics, others []string
		want           []string
	}{
		{name: "names not in the others are returned in the order of the topics", topics: []string{"go", "cli", "yaml"}, others: []string{"cli"}, want: []string{"go", "yaml"}},
		{name: "a duplicate name is returned once", topics: []string{"go", "go"}, others: nil, want: []string{"go"}},
		{name: "topics all in the others return nothing", topics: []string{"go"}, others: []string{"cli", "go"}, want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TopicsNotIn(tc.topics, tc.others); !slices.Equal(got, tc.want) {
				t.Errorf("TopicsNotIn(%q, %q) = %q, want %q", tc.topics, tc.others, got, tc.want)
			}
		})
	}
}
