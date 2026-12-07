package github

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestOptionalEnumObservation(t *testing.T) {
	successes := []struct {
		name string
		raw  json.RawMessage
		want observation.SettingObservation[setting.PullRequestCreationPolicy]
	}{
		{name: "missing is unavailable as not returned", raw: nil, want: observation.Unavailable[setting.PullRequestCreationPolicy](observation.UnverifiableNotReturned)},
		{name: "known string is observed", raw: json.RawMessage(`"collaborators_only"`), want: observation.Observed(setting.PullRequestCreationPolicyCollaboratorsOnly)},
		{name: "unknown string is unavailable as unknown value", raw: json.RawMessage(`"members_only"`), want: observation.Unavailable[setting.PullRequestCreationPolicy](observation.UnverifiableUnknownValue)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := optionalEnumObservation("pull_request_creation_policy", tc.raw, setting.ParsePullRequestCreationPolicy)
			if err != nil || got != tc.want {
				t.Errorf("optionalEnumObservation(%s) = (%+v, %v), want (%+v, nil)", tc.raw, got, err, tc.want)
			}
		})
	}
	failures := []struct {
		name string
		raw  string
	}{
		{name: "null is unexpected response naming the field", raw: `null`},
		{name: "non-string is unexpected response naming the field", raw: `1`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := optionalEnumObservation("pull_request_creation_policy", json.RawMessage(tc.raw), setting.ParsePullRequestCreationPolicy)
			if !errors.Is(err, observation.ErrUnexpectedResponse) || !strings.Contains(err.Error(), "pull_request_creation_policy") {
				t.Errorf("optionalEnumObservation(%s) error = %v, want %v naming pull_request_creation_policy", tc.raw, err, observation.ErrUnexpectedResponse)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestOptionalBoolObservation(t *testing.T) {
	successes := []struct {
		name string
		raw  json.RawMessage
		want observation.SettingObservation[bool]
	}{
		{name: "missing is unavailable as not returned", raw: nil, want: observation.Unavailable[bool](observation.UnverifiableNotReturned)},
		{name: "true is observed", raw: json.RawMessage(`true`), want: observation.Observed(true)},
		{name: "false is observed", raw: json.RawMessage(`false`), want: observation.Observed(false)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := optionalBoolObservation("is_template", tc.raw)
			if err != nil || got != tc.want {
				t.Errorf("optionalBoolObservation(%s) = (%+v, %v), want (%+v, nil)", tc.raw, got, err, tc.want)
			}
		})
	}
	failures := []struct {
		name string
		raw  string
	}{
		// 省略を許されるのは欠落だけで、null は省略ではない
		{name: "null is unexpected response naming the field", raw: `null`},
		{name: "non-boolean is unexpected response naming the field", raw: `"yes"`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := optionalBoolObservation("is_template", json.RawMessage(tc.raw))
			if !errors.Is(err, observation.ErrUnexpectedResponse) || !strings.Contains(err.Error(), "is_template") {
				t.Errorf("optionalBoolObservation(%s) error = %v, want %v naming is_template", tc.raw, err, observation.ErrUnexpectedResponse)
			}
		})
	}
}
