package invariant

import (
	"errors"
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

	// どこで止まったかを不具合の報告で示せるよう、止まった関数を含むスタックを添える
	t.Run("violation returns an error with its message and the stack where it stopped", func(t *testing.T) {
		err := Catch(func() { _ = Violated[string]("apply: %s is broken", "x") })
		if err == nil || !strings.HasPrefix(err.Error(), "internal error: apply: x is broken\n") {
			t.Fatalf("Catch() = %v, want an internal error starting with the message", err)
		}
		if !strings.Contains(err.Error(), "TestCatch") {
			t.Errorf("Catch() = %q, want the stack to name the test function", err)
		}
	})

	t.Run("runtime panic returns an error that wraps the runtime error", func(t *testing.T) {
		var nilMap map[string]int
		err := Catch(func() { nilMap["key"] = 1 })
		var runtimeErr runtime.Error
		if !errors.As(err, &runtimeErr) || !strings.HasPrefix(err.Error(), "internal error: ") {
			t.Errorf("Catch() = %v, want an internal error that wraps a runtime.Error", err)
		}
	})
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
