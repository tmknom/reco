package github

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tmknom/reco/internal/observation"
)

//trace:checks FR-004 QR-002
func TestDecodePayload(t *testing.T) {
	type payload struct {
		Enabled *bool `json:"enabled"`
	}
	t.Run("object is read as both the payload and its fields", func(t *testing.T) {
		got, fields, err := decodePayload[payload]([]byte(`{"enabled": true, "extra": null}`))
		if err != nil || got.Enabled == nil || !*got.Enabled {
			t.Fatalf("decodePayload() = (%+v, %v), want enabled true", got, err)
		}
		if string(fields["extra"]) != "null" {
			t.Errorf("decodePayload() fields = %v, want extra as null", fields)
		}
	})
	t.Run("null is read as nil fields", func(t *testing.T) {
		_, fields, err := decodePayload[payload]([]byte(`null`))
		if err != nil || fields != nil {
			t.Errorf("decodePayload(null) = (%v, %v), want (nil, nil)", fields, err)
		}
	})
	failures := []struct {
		name string
		data string
	}{
		{name: "non-object is an error", data: `[]`},
		{name: "mistyped field is an error", data: `{"enabled": "yes"}`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := decodePayload[payload]([]byte(tc.data)); err == nil {
				t.Errorf("decodePayload(%s) error = nil, want an error", tc.data)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestRequireFields(t *testing.T) {
	tests := []struct {
		name   string
		object string
		items  []requiredField
		want   string
	}{
		{name: "field missing from the object is reported as missing fields", object: `{"b": 1}`, items: []requiredField{{key: "a"}}, want: "unexpected response: missing fields: p.a"},
		{name: "null field is reported as unsupported value", object: `{"a": null}`, items: []requiredField{{key: "a"}}, want: "unexpected response: unsupported value: p.a"},
		{name: "field not read despite a value under its key is reported as unsupported value", object: `{"a": 1}`, items: []requiredField{{key: "a"}}, want: "unexpected response: unsupported value: p.a"},
		{name: "every missing field is named in order", object: `{}`, items: []requiredField{{key: "a"}, {key: "b"}}, want: "unexpected response: missing fields: p.a, p.b"},
		{
			name:   "missing and null fields are both reported, missing fields first",
			object: `{"a": null}`,
			items:  []requiredField{{key: "a"}, {key: "b"}},
			want:   "unexpected response: missing fields: p.b; unsupported value: p.a",
		},
		{name: "null object reports every field as unsupported value", object: `null`, items: []requiredField{{key: "a"}, {key: "b"}}, want: "unexpected response: unsupported value: p.a, p.b"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal([]byte(tc.object), &fields); err != nil {
				t.Fatal(err)
			}
			err := requireFields(fields, "p.", tc.items...)
			if !errors.Is(err, observation.ErrUnexpectedResponse) || err.Error() != tc.want {
				t.Errorf("requireFields(%s) error = %v, want %q", tc.object, err, tc.want)
			}
		})
	}
	t.Run("fields read are accepted whatever the object holds", func(t *testing.T) {
		if err := requireFields(nil, "p.", requiredField{key: "a", read: true}); err != nil {
			t.Errorf("requireFields() error = %v, want nil", err)
		}
	})
}

//trace:checks FR-004 QR-002
func TestRequireKeys(t *testing.T) {
	object := map[string]json.RawMessage{"null": json.RawMessage(`null`), "value": json.RawMessage(`false`)}
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "missing key is reported as missing fields", key: "absent", want: "unexpected response: missing fields: p.absent"},
		{name: "null value is reported as unsupported value", key: "null", want: "unexpected response: unsupported value: p.null"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := requireKeys(object, "p.", tc.key)
			if !errors.Is(err, observation.ErrUnexpectedResponse) || err.Error() != tc.want {
				t.Errorf("requireKeys(%s) error = %v, want %q", tc.key, err, tc.want)
			}
		})
	}
	t.Run("key with a value is accepted", func(t *testing.T) {
		if err := requireKeys(object, "p.", "value"); err != nil {
			t.Errorf("requireKeys() error = %v, want nil", err)
		}
	})
}

//trace:checks FR-004 QR-002
func TestDecodeRequired(t *testing.T) {
	t.Run("value is read", func(t *testing.T) {
		got, err := decodeRequired[int64](json.RawMessage(`7`), "p.id")
		if err != nil || got != 7 {
			t.Errorf("decodeRequired(7) = (%d, %v), want (7, nil)", got, err)
		}
	})
	failures := []struct {
		name string
		raw  json.RawMessage
		want string
	}{
		{name: "missing value is reported as missing fields", raw: nil, want: "unexpected response: missing fields: p.id"},
		{name: "null is reported as unsupported value", raw: json.RawMessage(`null`), want: "unexpected response: unsupported value: p.id"},
		{name: "mistyped value names the path", raw: json.RawMessage(`"7"`), want: "unexpected response: p.id: json: cannot unmarshal string into Go value of type int64"},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeRequired[int64](tc.raw, "p.id")
			if !errors.Is(err, observation.ErrUnexpectedResponse) || err.Error() != tc.want {
				t.Errorf("decodeRequired(%s) error = %v, want %q", tc.raw, err, tc.want)
			}
		})
	}
}
