package invariant

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

type testKind int

func TestUnhandledCase_PanicsWithTheValueAndItsType(t *testing.T) {
	defer func() {
		got, ok := recover().(string)
		if !ok {
			t.Fatalf("recovered value is not a string")
		}
		if !strings.Contains(got, "9") || !strings.Contains(got, "invariant.testKind") {
			t.Errorf("panic message = %q, want the value 9 and its type invariant.testKind", got)
		}
	}()
	_ = UnhandledCase[string](testKind(9))
}

func TestCatch(t *testing.T) {
	t.Run("completed function returns nil", func(t *testing.T) {
		if err := Catch(func() {}); err != nil {
			t.Errorf("Catch() = %v, want nil", err)
		}
	})

	t.Run("violation returns an error with its message and how to report it, without the stack", func(t *testing.T) {
		err := Catch(func() { _ = Violated[string]("apply: %s is broken", "x") })
		if err == nil || !strings.HasPrefix(err.Error(), "internal error: apply: x is broken; ") {
			t.Fatalf("Catch() = %v, want an internal error starting with the message", err)
		}
		if !strings.Contains(err.Error(), BugReportURL) || !strings.Contains(err.Error(), "whole error") {
			t.Errorf("Catch() = %q, want it to tell to report the whole error at %s", err, BugReportURL)
		}
		if strings.Contains(err.Error(), "\n") {
			t.Errorf("Catch() = %q, want no stack in the message", err)
		}
	})

	t.Run("runtime panic returns an error that wraps the runtime error and tells how to report it", func(t *testing.T) {
		var nilMap map[string]int
		err := Catch(func() { nilMap["key"] = 1 })
		var runtimeErr runtime.Error
		if !errors.As(err, &runtimeErr) || !strings.HasPrefix(err.Error(), "internal error: ") {
			t.Fatalf("Catch() = %v, want an internal error that wraps a runtime.Error", err)
		}
		if !strings.Contains(err.Error(), BugReportURL) {
			t.Errorf("Catch() = %q, want it to tell to report at %s", err, BugReportURL)
		}
	})
}

func stopInFirst()  { _ = Violated[string]("first") }
func stopInSecond() { _ = Violated[string]("second") }

func TestStacks(t *testing.T) {
	first, second := Catch(stopInFirst), Catch(stopInSecond)
	cases := []struct {
		name string
		err  error
		// want は、返すスタックが並びのとおりに含む、止まった関数の名前。
		want []string
	}{
		{name: "error without an internal error has no stack", err: errors.New("failed"), want: nil},
		{
			name: "every internal error in joined and wrapped errors has the stack where it stopped, in order",
			err:  errors.Join(first, errors.New("failed"), fmt.Errorf("change owner/repo: %w", second)),
			want: []string{"stopInFirst", "stopInSecond"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Stacks(tc.err)
			if len(got) != len(tc.want) {
				t.Fatalf("Stacks() = %q, want %d stacks", got, len(tc.want))
			}
			for i, function := range tc.want {
				if !strings.Contains(got[i], function) {
					t.Errorf("Stacks()[%d] = %q, want it to name %s", i, got[i], function)
				}
			}
		})
	}
}

func TestViolated_PanicsWithTheFormattedMessage(t *testing.T) {
	defer func() {
		got, ok := recover().(string)
		if !ok {
			t.Fatalf("recovered value is not a string")
		}
		if want := "apply: environment \"prod\" has no ID"; got != want {
			t.Errorf("panic message = %q, want %q", got, want)
		}
	}()
	_ = Violated[string]("apply: environment %q has no ID", "prod")
}
