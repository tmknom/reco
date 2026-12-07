package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestSettingObservation(t *testing.T) {
	t.Run("observed false is an observed value", func(t *testing.T) {
		got, ok := Observed(false).Value()
		if got || !ok {
			t.Errorf("Observed(false).Value() = (%t, %t), want (false, true)", got, ok)
		}
	})

	t.Run("unavailable has no value and keeps its reason", func(t *testing.T) {
		reason := UpperSettingState(setting.AllowedActions)
		o := Unavailable[bool](reason)
		if got, ok := o.Value(); got || ok {
			t.Errorf("Value() = (%t, %t), want (false, false)", got, ok)
		}
		if got := o.UnavailableReason(); got != reason {
			t.Errorf("UnavailableReason() = %v, want %v", got, reason)
		}
	})

	t.Run("reason of an observed value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UnavailableReason() did not panic for an observed value")
			}
		}()
		_ = Observed(true).UnavailableReason()
	})

	t.Run("zero value is neither observed nor unavailable", func(t *testing.T) {
		var o SettingObservation[bool]
		if _, ok := o.Value(); ok {
			t.Error("Value() of the zero value reports an observed value")
		}
		defer func() {
			if recover() == nil {
				t.Error("UnavailableReason() did not panic for the zero value")
			}
		}()
		_ = o.UnavailableReason()
	})
}

// TestUnavailable は、理由を持たない観測不能を作れないことを確かめる。
// どちらの理由も持たない観測不能は、値を確かめられない理由と取得条件のどちらとして扱うかを決められないため。
func TestUnavailable(t *testing.T) {
	cases := []struct {
		name   string
		reason UnavailableReason
	}{
		{name: "nil reason panics", reason: nil},
		{name: "zero unverifiable reason panics", reason: UnverifiableReason(0)},
		{name: "zero upper setting state condition panics", reason: UpperSettingStateCondition{}},
		{name: "zero visibility condition panics", reason: VisibilityCondition{}},
		{name: "zero parent existence condition panics", reason: ParentExistenceCondition{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("Unavailable(%v) did not panic", tc.reason)
				}
			}()
			_ = Unavailable[bool](tc.reason)
		})
	}
}

func TestSettingObservation_HasUnknownValue(t *testing.T) {
	cases := []struct {
		name string
		in   SettingObservation[bool]
		want bool
	}{
		{name: "observed value is not an unknown value", in: Observed(false), want: false},
		{name: "unavailable because of an unknown value is an unknown value", in: Unavailable[bool](UnverifiableUnknownValue), want: true},
		{name: "unavailable for another reason is not an unknown value", in: Unavailable[bool](UpperSettingState(setting.ActionsEnabled)), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.HasUnknownValue(); got != tc.want {
				t.Errorf("HasUnknownValue() = %t, want %t", got, tc.want)
			}
		})
	}

	t.Run("zero value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("HasUnknownValue() did not panic for the zero value")
			}
		}()
		var o SettingObservation[bool]
		_ = o.HasUnknownValue()
	})
}

//trace:checks FR-004 QR-002
func TestOfEnum(t *testing.T) {
	parse := func(s string) (string, bool) { return s, s == "known" }
	t.Run("known value is an observed value", func(t *testing.T) {
		if got, ok := OfEnum("known", parse).Value(); got != "known" || !ok {
			t.Errorf("OfEnum(%q).Value() = (%q, %t), want (%q, true)", "known", got, ok, "known")
		}
	})

	t.Run("unknown value is unavailable because of an unknown value", func(t *testing.T) {
		if got := OfEnum("added-by-github", parse).UnavailableReason(); got != UnverifiableUnknownValue {
			t.Errorf("OfEnum(%q).UnavailableReason() = %v, want %v", "added-by-github", got, UnverifiableUnknownValue)
		}
	})
}

//trace:checks FR-004 QR-002
func TestOfOptional(t *testing.T) {
	t.Run("returned value is an observed value", func(t *testing.T) {
		if got, ok := OfOptional(false, true).Value(); got || !ok {
			t.Errorf("OfOptional(false, true).Value() = (%t, %t), want (false, true)", got, ok)
		}
	})

	t.Run("value not returned is unavailable because it was not returned", func(t *testing.T) {
		if got := OfOptional(false, false).UnavailableReason(); got != UnverifiableNotReturned {
			t.Errorf("OfOptional(false, false).UnavailableReason() = %v, want %v", got, UnverifiableNotReturned)
		}
	})
}

//trace:checks FR-004 QR-002
func TestOfOptionalEnum(t *testing.T) {
	parse := func(s string) (string, bool) { return s, s == "known" }
	cases := []struct {
		name       string
		s          string
		returned   bool
		wantValue  string
		wantReason UnavailableReason
	}{
		{name: "returned known value is an observed value", s: "known", returned: true, wantValue: "known"},
		{name: "returned unknown value is unavailable because of an unknown value", s: "added-by-github", returned: true, wantReason: UnverifiableUnknownValue},
		{name: "value not returned is unavailable because it was not returned", returned: false, wantReason: UnverifiableNotReturned},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := OfOptionalEnum(tc.s, tc.returned, parse)
			if tc.wantReason == nil {
				if got, ok := o.Value(); got != tc.wantValue || !ok {
					t.Errorf("Value() = (%q, %t), want (%q, true)", got, ok, tc.wantValue)
				}
				return
			}
			if got := o.UnavailableReason(); got != tc.wantReason {
				t.Errorf("UnavailableReason() = %v, want %v", got, tc.wantReason)
			}
		})
	}
}

// TestConvert は、設定ごとの型の観測結果を別の型に写し、観測不能は同じ理由のまま写すことを確かめる。
//
//trace:checks FR-004 QR-002
func TestConvert(t *testing.T) {
	cases := []struct {
		name     string
		observed SettingObservation[setting.PermissionLevel]
		want     SettingObservation[setting.Value]
	}{
		{name: "an observed value is converted", observed: Observed(setting.PermissionWrite), want: Observed(setting.PermissionLevelValue(setting.PermissionWrite))},
		{name: "an unavailable observation keeps its reason", observed: Unavailable[setting.PermissionLevel](UnverifiableUnknownValue), want: Unavailable[setting.Value](UnverifiableUnknownValue)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Convert(tc.observed, setting.PermissionLevelValue); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Convert() = %+v, want %+v", got, tc.want)
			}
		})
	}
	t.Run("the zero value stops", func(t *testing.T) {
		assertPanics(t, func() { Convert(SettingObservation[setting.PermissionLevel]{}, setting.PermissionLevelValue) })
	})
}
