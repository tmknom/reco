package observation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestUnverifiableReasons は、UnverifiableReasons が unavailable_reason.go で宣言したすべての値を確かめられない理由を宣言の並びで返すことを確かめる。
// 定数の一覧を宣言から読むのは、定数を足して一覧に足し忘れたことを、写した期待値では検出できないため。
// 理由は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestUnverifiableReasons(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "unavailable_reason.go", nil, 0)
	if err != nil {
		t.Fatalf("parse unavailable_reason.go: %v", err)
	}
	var want []UnverifiableReason
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		first := gen.Specs[0].(*ast.ValueSpec)
		if ident, ok := first.Type.(*ast.Ident); !ok || ident.Name != "UnverifiableReason" {
			continue
		}
		for i := range gen.Specs {
			want = append(want, UnverifiableReason(i+1))
		}
	}
	if got := UnverifiableReasons(); !slices.Equal(got, want) {
		t.Errorf("UnverifiableReasons() = %v, want %v", got, want)
	}
}

// TestRetrievalConditions は、取得条件の一覧が、3種類の取得条件をすべて含み、どれもコンストラクタで作れることを確かめる。
// 一覧は、取得条件を JSON の語や表示の文言に写す package のテストが、足し忘れを検出するために回す。
func TestRetrievalConditions(t *testing.T) {
	want := []UnavailableReason{
		UpperSettingState(setting.ActionsEnabled),
		UpperSettingState(setting.AllowedActions),
		UpperSettingState(setting.DefaultSetupState),
		RepositoryVisibility(VisibilityPublic),
		RepositoryVisibility(VisibilityPrivate),
		ParentExistence(setting.EnvironmentResource),
	}
	if got := RetrievalConditions(); !slices.Equal(got, want) {
		t.Errorf("RetrievalConditions() = %v, want %v", got, want)
	}
}

// TestRetrievalConditionConstructors は、取得条件の一覧にない条件を作れないことを確かめる。
// 一覧にない条件を作れると、それを語や文言に写す package で、テストを通ったまま実行時に止まるため。
func TestRetrievalConditionConstructors(t *testing.T) {
	cases := []struct {
		name  string
		build func()
	}{
		{name: "upper setting state of a setting that is not an upper setting panics", build: func() { _ = UpperSettingState(setting.HasWiki) }},
		{name: "undefined repository visibility panics", build: func() { _ = RepositoryVisibility(Visibility(0)) }},
		{name: "parent existence of a kind that is not a parent panics", build: func() { _ = ParentExistence(setting.RulesetResource) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("the constructor did not panic")
				}
			}()
			tc.build()
		})
	}
}

// TestUnavailableReason_Equality は、二つの観測不能が同じ理由によるかを == で判定できることを確かめる。
// 変更前提の確認が、計画時と更新直前の観測不能の理由をこの比較で突き合わせるため。
func TestUnavailableReason_Equality(t *testing.T) {
	cases := []struct {
		name string
		a, b UnavailableReason
		want bool
	}{
		{name: "same upper setting state conditions are equal", a: UpperSettingState(setting.ActionsEnabled), b: UpperSettingState(setting.ActionsEnabled), want: true},
		{name: "upper setting state conditions of different settings differ", a: UpperSettingState(setting.ActionsEnabled), b: UpperSettingState(setting.AllowedActions), want: false},
		{name: "visibility conditions of different visibilities differ", a: RepositoryVisibility(VisibilityPublic), b: RepositoryVisibility(VisibilityPrivate), want: false},
		{name: "unverifiable reason and retrieval condition differ", a: UnverifiableNotReturned, b: UpperSettingState(setting.ActionsEnabled), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a == tc.b; got != tc.want {
				t.Errorf("%v == %v is %t, want %t", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestRetrievalConditionAccessors(t *testing.T) {
	t.Run("upper setting state returns the upper setting", func(t *testing.T) {
		for _, upper := range []setting.Key{setting.ActionsEnabled, setting.AllowedActions, setting.DefaultSetupState} {
			if got := UpperSettingState(upper).Upper(); got != upper {
				t.Errorf("UpperSettingState(%v).Upper() = %v, want %v", upper, got, upper)
			}
		}
	})

	t.Run("repository visibility returns the observed visibility", func(t *testing.T) {
		if got := RepositoryVisibility(VisibilityPrivate).Visibility(); got != VisibilityPrivate {
			t.Errorf("Visibility() = %v, want %v", got, VisibilityPrivate)
		}
	})

	t.Run("parent existence returns the kind of the parent", func(t *testing.T) {
		if got := ParentExistence(setting.EnvironmentResource).Parent(); got != setting.EnvironmentResource {
			t.Errorf("Parent() = %v, want %v", got, setting.EnvironmentResource)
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
		{name: "private repository is unavailable as private", private: true, wantReason: RepositoryVisibility(VisibilityPrivate), wantUnavailable: true},
		{name: "public repository is available", private: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := UnavailableInPrivateRepository(tc.private)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("UnavailableInPrivateRepository(%t) = (%v, %t), want (%v, %t)", tc.private, reason, unavailable, tc.wantReason, tc.wantUnavailable)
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
		{name: "public repository is unavailable as public", private: false, wantReason: RepositoryVisibility(VisibilityPublic), wantUnavailable: true},
		{name: "private repository is available", private: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := UnavailableInPublicRepository(tc.private)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("UnavailableInPublicRepository(%t) = (%v, %t), want (%v, %t)", tc.private, reason, unavailable, tc.wantReason, tc.wantUnavailable)
			}
		})
	}
}
