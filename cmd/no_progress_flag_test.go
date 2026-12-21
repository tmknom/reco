package cmd

import (
	"bytes"
	"testing"

	"github.com/tmknom/reco/internal/repository"
)

func TestNoProgressFlag_Writer(t *testing.T) {
	cases := []struct {
		name        string
		flag        noProgressFlag
		wantWritten bool
	}{
		{name: "omitted option returns a writer that writes to stderr", flag: noProgressFlag{}, wantWritten: true},
		{name: "specified option returns a writer that writes nothing", flag: noProgressFlag{suppressed: true}, wantWritten: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer

			tc.flag.writer(&stderr).PlanObservationStarting(repository.Reference{}, 1, 1)

			if got := stderr.Len() > 0; got != tc.wantWritten {
				t.Errorf("got stderr %q, want written %t", stderr.String(), tc.wantWritten)
			}
		})
	}
}
