package jsonoutputtest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// spyTB は、helper が報告した致命的な失敗を、実行中のテストを失敗させずに記録する。
// Fatalf は呼び出し元の goroutine を終えるため、helper は runFatal の goroutine で呼ぶ。
type spyTB struct {
	testing.TB
	failures []string
}

// fixtureSchema は、トップレベルの制約、開いた列挙、型を持つオブジェクトを一つずつ持つスキーマ。
const fixtureSchema = `{
	"$schema": "https://json-schema.org/draft/2020-12/schema",
	"oneOf": [{"$ref": "#/$defs/item"}],
	"$defs": {
		"item": {"type": "object", "properties": {"kind": {"$ref": "#/$defs/kind"}}, "required": ["kind"]},
		"kind": {"type": "string", "anyOf": [{"enum": ["known"]}, true]},
		"count": {"type": "object", "properties": {"n": {"type": "integer"}}, "required": ["n"]}
	}
}`

func TestDocument(t *testing.T) {
	path := writeFile(t, `{"$defs": {"a": {"type": "string"}}}`)
	got := Document(t, path)
	want := map[string]any{"$defs": map[string]any{"a": map[string]any{"type": "string"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Document() = %v, want %v", got, want)
	}
}

func TestDocument_Failures(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{name: "a missing file is reported as a read failure", path: filepath.Join(t.TempDir(), "missing.json"), want: "read"},
		{name: "a file that is not a JSON object is reported as a decode failure", path: writeFile(t, `[]`), want: "decode"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runFatal(t, func(tb testing.TB) { Document(tb, tc.path) })
			if len(got) != 1 || !strings.HasPrefix(got[0], tc.want) {
				t.Errorf("reported failures = %q, want one starting with %q", got, tc.want)
			}
		})
	}
}

func TestPublishedAndStrict(t *testing.T) {
	path := writeFile(t, fixtureSchema)
	count := map[string]any{"$ref": "#/$defs/count"}
	cases := []struct {
		name          string
		root          map[string]any
		instance      string
		wantPublished bool
		wantStrict    bool
	}{
		{name: "without a root, a known value is accepted by both", instance: `{"kind": "known"}`, wantPublished: true, wantStrict: true},
		{name: "without a root, the top level of the schema applies", instance: `{"n": 1}`, wantPublished: false, wantStrict: false},
		{name: "an unknown value of an open enumeration is accepted only by the published reading", instance: `{"kind": "unknown"}`, wantPublished: true, wantStrict: false},
		{name: "an unknown field is accepted only by the published reading", instance: `{"kind": "known", "x": 1}`, wantPublished: true, wantStrict: false},
		{name: "a root replaces the top level of the schema", root: count, instance: `{"n": 1}`, wantPublished: true, wantStrict: true},
		{name: "a root keeps the definitions of the schema", root: count, instance: `{"n": "1"}`, wantPublished: false, wantStrict: false},
		{name: "an unknown field under a root is accepted only by the published reading", root: count, instance: `{"n": 1, "x": 1}`, wantPublished: true, wantStrict: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := decode(t, tc.instance)
			if got := Published(t, path, tc.root).Validate(instance) == nil; got != tc.wantPublished {
				t.Errorf("Published() accepts %s = %v, want %v", tc.instance, got, tc.wantPublished)
			}
			if got := Strict(t, path, tc.root).Validate(instance) == nil; got != tc.wantStrict {
				t.Errorf("Strict() accepts %s = %v, want %v", tc.instance, got, tc.wantStrict)
			}
		})
	}
}

func TestStrict_DoesNotChangeTheRoot(t *testing.T) {
	path := writeFile(t, fixtureSchema)
	root := map[string]any{"type": "object", "allOf": []any{map[string]any{"$ref": "#/$defs/count"}}}
	Strict(t, path, root)
	if err := Published(t, path, root).Validate(decode(t, `{"n": 1, "x": 1}`)); err != nil {
		t.Errorf("the published reading after the strict reading rejects an unknown field: %v", err)
	}
}

func TestPublished_Failures(t *testing.T) {
	path := writeFile(t, fixtureSchema)
	cases := []struct {
		name string
		root map[string]any
		want string
	}{
		{name: "a root that cannot be JSON is reported as an encode failure", root: map[string]any{"x": func() {}}, want: "encode"},
		{name: "a root that is not a schema is reported as a decode failure", root: map[string]any{"type": 5}, want: "decode"},
		{name: "a root with an unresolvable reference is reported as a resolve failure", root: map[string]any{"$ref": "#/$defs/missing"}, want: "resolve"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runFatal(t, func(tb testing.TB) { Published(tb, path, tc.root) })
			if len(got) != 1 || !strings.HasPrefix(got[0], tc.want) {
				t.Errorf("reported failures = %q, want one starting with %q", got, tc.want)
			}
		})
	}
}

func (s *spyTB) Fatalf(format string, args ...any) {
	s.failures = append(s.failures, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

// runFatal は、f を別の goroutine で spyTB とともに呼び、報告された致命的な失敗を返す。
func runFatal(t *testing.T, f func(testing.TB)) []string {
	t.Helper()
	spy := &spyTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		f(spy)
	}()
	<-done
	return spy.failures
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "schema.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
