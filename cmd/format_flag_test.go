package cmd

import (
	"strconv"
	"strings"
	"testing"
)

func TestFormatFlag_Set(t *testing.T) {
	t.Run("unset flag selects the default format", func(t *testing.T) {
		var f formatFlag
		if f.format() != formatDefault {
			t.Errorf("format() = %q, want %q", f.format(), formatDefault)
		}
	})

	accepted := []struct {
		value string
		want  outputFormat
	}{
		{value: "default", want: formatDefault},
		{value: "json", want: formatJSON},
	}
	for _, tc := range accepted {
		t.Run(tc.value+" is accepted", func(t *testing.T) {
			var f formatFlag
			if err := f.Set(tc.value); err != nil {
				t.Fatalf("Set(%q) error = %v", tc.value, err)
			}
			if f.format() != tc.want {
				t.Errorf("format() = %q, want %q", f.format(), tc.want)
			}
		})
	}

	// 大文字小文字を区別し、許容値のほかは既定値で代用しない
	for _, value := range []string{"JSON", "yaml", ""} {
		t.Run(strconv.Quote(value)+" is rejected", func(t *testing.T) {
			var f formatFlag
			if err := f.Set(value); err == nil {
				t.Errorf("Set(%q) error = nil, want error", value)
			}
		})
	}

	t.Run("second value is rejected", func(t *testing.T) {
		var f formatFlag
		if err := f.Set("json"); err != nil {
			t.Fatalf("Set() error = %v", err)
		}
		err := f.Set("default")
		if err == nil || !strings.Contains(err.Error(), "only once") {
			t.Errorf("Set() error = %v, want it to contain %q", err, "only once")
		}
	})
}
