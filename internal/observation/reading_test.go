package observation

import (
	"strings"
	"testing"
)

//trace:checks FR-004
func TestReading(t *testing.T) {
	t.Run("a read value is returned", func(t *testing.T) {
		if got := readingOf(Variables{Existing: []Variable{{Name: "REGION", Value: "eu"}}}).get("variables"); len(got.Existing) != 1 {
			t.Errorf("get() = %+v, want the read variables", got)
		}
	})
	t.Run("a read empty value is returned instead of stopping", func(t *testing.T) {
		if got := readingOf(Variables{}).get("variables"); got.Existing != nil {
			t.Errorf("get() = %+v, want the read empty variables", got)
		}
	})
	t.Run("an unread value stops naming what was not read", func(t *testing.T) {
		defer func() {
			if msg, ok := recover().(string); !ok || !strings.Contains(msg, "repository variables") {
				t.Errorf("recovered %v, want an invariant violation naming what was not read", msg)
			}
		}()
		reading[Variables]{}.get("repository variables")
	})
}
