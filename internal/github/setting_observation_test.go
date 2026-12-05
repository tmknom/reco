package github

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

// TestUnavailableReasons は、UnavailableReasons が setting_observation.go で宣言したすべての理由を宣言の並びで返すことを確かめる。
// 定数の一覧を宣言から読むのは、定数を足して一覧に足し忘れたことを、写した期待値では検出できないため。
// 理由は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestUnavailableReasons(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "setting_observation.go", nil, 0)
	if err != nil {
		t.Fatalf("parse setting_observation.go: %v", err)
	}
	var want []UnavailableReason
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		first := gen.Specs[0].(*ast.ValueSpec)
		if ident, ok := first.Type.(*ast.Ident); !ok || ident.Name != "UnavailableReason" {
			continue
		}
		for i := range gen.Specs {
			want = append(want, UnavailableReason(i+1))
		}
	}
	if got := UnavailableReasons(); !slices.Equal(got, want) {
		t.Errorf("UnavailableReasons() = %v, want %v", got, want)
	}
}

//trace:checks FR-004 QR-002
func TestSettingObservation(t *testing.T) {
	t.Run("observed false is an observed value", func(t *testing.T) {
		got, ok := Observed(false).Value()
		if got || !ok {
			t.Errorf("Observed(false).Value() = (%t, %t), want (false, true)", got, ok)
		}
	})

	t.Run("unavailable has no value and keeps its reason", func(t *testing.T) {
		o := Unavailable[bool](UnavailableNotInUse)
		if got, ok := o.Value(); got || ok {
			t.Errorf("Value() = (%t, %t), want (false, false)", got, ok)
		}
		if got := o.UnavailableReason(); got != UnavailableNotInUse {
			t.Errorf("UnavailableReason() = %v, want %v", got, UnavailableNotInUse)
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

//trace:checks FR-004 QR-002
func TestUnavailableInPrivateRepository(t *testing.T) {
	cases := []struct {
		name            string
		private         bool
		wantReason      UnavailableReason
		wantUnavailable bool
	}{
		{name: "private repository is unavailable as private", private: true, wantReason: UnavailablePrivateRepository, wantUnavailable: true},
		{name: "public repository is available", private: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := unavailableInPrivateRepository(tc.private)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("unavailableInPrivateRepository(%t) = (%v, %t), want (%v, %t)", tc.private, reason, unavailable, tc.wantReason, tc.wantUnavailable)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestUnavailableInPublicRepository(t *testing.T) {
	cases := []struct {
		name            string
		private         bool
		wantReason      UnavailableReason
		wantUnavailable bool
	}{
		{name: "public repository is unavailable as public", private: false, wantReason: UnavailablePublicRepository, wantUnavailable: true},
		{name: "private repository is available", private: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := unavailableInPublicRepository(tc.private)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("unavailableInPublicRepository(%t) = (%v, %t), want (%v, %t)", tc.private, reason, unavailable, tc.wantReason, tc.wantUnavailable)
			}
		})
	}
}
