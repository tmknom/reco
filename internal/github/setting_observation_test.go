package github

import "testing"

//trace:checks FR-004 QR-002
func TestSettingObservation(t *testing.T) {
	t.Run("observed false is an observed value", func(t *testing.T) {
		got, ok := Observed(false).Value()
		if got || !ok {
			t.Errorf("Observed(false).Value() = (%t, %t), want (false, true)", got, ok)
		}
	})

	t.Run("unavailable has no value and keeps its reason", func(t *testing.T) {
		o := Unavailable[bool](UnavailableNotSelected)
		if got, ok := o.Value(); got || ok {
			t.Errorf("Value() = (%t, %t), want (false, false)", got, ok)
		}
		if got := o.UnavailableReason(); got != UnavailableNotSelected {
			t.Errorf("UnavailableReason() = %v, want %v", got, UnavailableNotSelected)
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

func TestSettingObservation_HasUnknownValue(t *testing.T) {
	cases := []struct {
		name string
		in   SettingObservation[bool]
		want bool
	}{
		{name: "observed value is not an unknown value", in: Observed(false), want: false},
		{name: "unavailable because of an unknown value is an unknown value", in: Unavailable[bool](UnavailableUnknownValue), want: true},
		{name: "unavailable for another reason is not an unknown value", in: Unavailable[bool](UnavailableActionsDisabled), want: false},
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

func TestSettingObservation_IsUnavailableBecause(t *testing.T) {
	cases := []struct {
		name string
		in   SettingObservation[bool]
		want bool
	}{
		{name: "observed value is not unavailable for the reason", in: Observed(true), want: false},
		{name: "unavailable for the same reason is unavailable for the reason", in: Unavailable[bool](UnavailableArchivedRepository), want: true},
		{name: "unavailable for another reason is not unavailable for the reason", in: Unavailable[bool](UnavailablePrivateRepository), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.IsUnavailableBecause(UnavailableArchivedRepository); got != tc.want {
				t.Errorf("IsUnavailableBecause() = %t, want %t", got, tc.want)
			}
		})
	}

	t.Run("zero value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("IsUnavailableBecause() did not panic for the zero value")
			}
		}()
		var o SettingObservation[bool]
		_ = o.IsUnavailableBecause(UnavailableArchivedRepository)
	})
}

//trace:checks FR-004 QR-002
func TestEnumObservation(t *testing.T) {
	parse := func(s string) (string, bool) { return s, s == "known" }
	t.Run("known value is an observed value", func(t *testing.T) {
		if got, ok := enumObservation("known", parse).Value(); got != "known" || !ok {
			t.Errorf("enumObservation(%q).Value() = (%q, %t), want (%q, true)", "known", got, ok, "known")
		}
	})

	t.Run("unknown value is unavailable because of an unknown value", func(t *testing.T) {
		if got := enumObservation("added-by-github", parse).UnavailableReason(); got != UnavailableUnknownValue {
			t.Errorf("enumObservation(%q).UnavailableReason() = %v, want %v", "added-by-github", got, UnavailableUnknownValue)
		}
	})
}
