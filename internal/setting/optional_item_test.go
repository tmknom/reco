package setting

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

// TestOIDCSubjectOptionalItems は、subject のカスタマイズの省略できる項目の一覧が、optional_item.go で型 OptionalItem として宣言したすべての定数を宣言の並びで持つことを確かめる。
// 定数を足して一覧に足し忘れると、その項目は省略として扱われないまま exhaustive にも報告されないため、宣言から読んで突き合わせる。
func TestOIDCSubjectOptionalItems(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "optional_item.go", nil, 0)
	if err != nil {
		t.Fatalf("parse optional_item.go: %v", err)
	}
	var want []OptionalItem
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec := spec.(*ast.ValueSpec)
			if ident, ok := valueSpec.Type.(*ast.Ident); !ok || ident.Name != "OptionalItem" {
				continue
			}
			for _, value := range valueSpec.Values {
				unquoted, err := strconv.Unquote(value.(*ast.BasicLit).Value)
				if err != nil {
					t.Fatalf("unquote %v: %v", value, err)
				}
				want = append(want, OptionalItem(unquoted))
			}
		}
	}
	if !slices.Equal(oidcSubjectOptionalItems, want) {
		t.Errorf("oidcSubjectOptionalItems = %v, want %v", oidcSubjectOptionalItems, want)
	}
}

func TestValue_OmittedItems(t *testing.T) {
	omitted := newOIDCSubjectCustomization()
	omitted.UseImmutableSubject = nil
	cases := []struct {
		name  string
		value Value
		want  []OptionalItem
	}{
		{name: "customization omitting the immutable subject returns the item", value: OIDCSubjectCustomizationValue(omitted), want: []OptionalItem{OIDCSubjectUseImmutableSubject}},
		{name: "customization declaring the immutable subject returns nothing", value: OIDCSubjectCustomizationValue(newOIDCSubjectCustomization()), want: nil},
		{name: "value of a kind without optional items returns nothing", value: BoolValue(true), want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.value.OmittedItems(); !slices.Equal(got, tc.want) {
				t.Errorf("OmittedItems() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestValue_Item(t *testing.T) {
	for _, want := range []bool{true, false} {
		c := newOIDCSubjectCustomization()
		c.UseImmutableSubject = &want
		if got := OIDCSubjectCustomizationValue(c).Item(OIDCSubjectUseImmutableSubject); !got.Equal(BoolValue(want)) {
			t.Errorf("Item(%s) = %+v, want %t", OIDCSubjectUseImmutableSubject, got, want)
		}
	}
}

func TestValue_ItemPanics(t *testing.T) {
	omitted := newOIDCSubjectCustomization()
	omitted.UseImmutableSubject = nil
	cases := []struct {
		name  string
		value Value
		item  OptionalItem
	}{
		{name: "omitted item panics", value: OIDCSubjectCustomizationValue(omitted), item: OIDCSubjectUseImmutableSubject},
		{name: "undefined item panics", value: OIDCSubjectCustomizationValue(newOIDCSubjectCustomization()), item: "undefined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("Item(%s) did not panic", tc.item)
				}
			}()
			_ = tc.value.Item(tc.item)
		})
	}
}

func TestValue_WithItemsDeclaredIn(t *testing.T) {
	observed := OIDCSubjectCustomizationValue(newOIDCSubjectCustomization())
	omitted := newOIDCSubjectCustomization()
	omitted.UseImmutableSubject = nil

	t.Run("observed value drops the item the desired value omits", func(t *testing.T) {
		got := observed.WithItemsDeclaredIn(OIDCSubjectCustomizationValue(OIDCSubjectCustomization{UseDefault: true}))
		if got.OIDCSubjectCustomization().UseImmutableSubject != nil {
			t.Errorf("UseImmutableSubject = %v, want nil", *got.OIDCSubjectCustomization().UseImmutableSubject)
		}
		if want := OIDCSubjectCustomizationValue(omitted); !got.Equal(want) {
			t.Errorf("WithItemsDeclaredIn() = %+v, want %+v", got.OIDCSubjectCustomization(), want.OIDCSubjectCustomization())
		}
	})

	t.Run("observed value keeps the item the desired value declares", func(t *testing.T) {
		got := observed.WithItemsDeclaredIn(OIDCSubjectCustomizationValue(newOIDCSubjectCustomization()))
		if !got.Equal(observed) {
			t.Errorf("WithItemsDeclaredIn() = %+v, want %+v", got.OIDCSubjectCustomization(), observed.OIDCSubjectCustomization())
		}
	})

	t.Run("dropping the item leaves the original value unchanged", func(t *testing.T) {
		_ = observed.WithItemsDeclaredIn(OIDCSubjectCustomizationValue(omitted))
		if got := observed.OIDCSubjectCustomization(); !reflect.DeepEqual(got, newOIDCSubjectCustomization()) {
			t.Errorf("OIDCSubjectCustomization() = %+v, want the value before dropping", got)
		}
	})

	t.Run("values of other kinds are returned unchanged", func(t *testing.T) {
		got := BoolValue(true).WithItemsDeclaredIn(BoolValue(false))
		if !got.Equal(BoolValue(true)) {
			t.Errorf("WithItemsDeclaredIn() = %+v, want true", got)
		}
	})
}

// 未定義の項目は、省略の判定と取り除きのどちらでも、黙って省略していない扱いや何も除かない扱いにせず止まる。
func TestOIDCSubjectCustomization_UndefinedItemPanics(t *testing.T) {
	cases := []struct {
		name string
		call func()
	}{
		{name: "omits", call: func() { newOIDCSubjectCustomization().omits("undefined") }},
		{name: "without", call: func() { newOIDCSubjectCustomization().without("undefined") }},
	}
	for _, tc := range cases {
		t.Run(tc.name+" panics for an undefined item", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic for an undefined item", tc.name)
				}
			}()
			tc.call()
		})
	}
}
