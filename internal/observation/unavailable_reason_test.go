package observation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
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
		RepositoryVisibility(repository.VisibilityPublic),
		RepositoryVisibility(repository.VisibilityPrivate),
		ParentExistence(setting.EnvironmentResource),
	}
	if got := RetrievalConditions(); !slices.Equal(got, want) {
		t.Errorf("RetrievalConditions() = %v, want %v", got, want)
	}
}

// TestRetrievalConditionsOf は、取得条件の一覧を、設定の定義にある事実だけから導くことを、テスト用の事実で確かめる。
// テスト用の事実は、公開範囲の取得条件を公開の一つだけにし、上位と属する先を二つの事実で重ねる。
func TestRetrievalConditionsOf(t *testing.T) {
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	d := settingdef.Definitions{
		UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
			settingdef.KeptOutside(setting.HasIssues, setting.HasWiki, enabled),
			settingdef.KeptOutside(setting.HasProjects, setting.HasWiki, enabled),
		},
		VisibilityRetrievals: []settingdef.RetrievalInVisibility{{Setting: setting.HasWiki, UnavailableIn: repository.VisibilityPublic, Meaning: settingdef.VisibilityNotAppliedByGitHub}},
		ParentRetrievals:     []settingdef.RetrievalUnderParent{{Setting: setting.HasIssues, Parent: setting.HasWiki}, {Setting: setting.HasProjects, Parent: setting.HasWiki}},
	}
	want := []UnavailableReason{
		UpperSettingStateCondition{upper: setting.HasWiki},
		VisibilityCondition{visibility: repository.VisibilityPublic},
		ParentExistenceCondition{parent: setting.HasWiki},
	}
	if got := retrievalConditionsOf(d); !slices.Equal(got, want) {
		t.Errorf("retrievalConditionsOf() = %v, want %v", got, want)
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
		{name: "undefined repository visibility panics", build: func() { _ = RepositoryVisibility(repository.Visibility(0)) }},
		{name: "parent existence of a kind that is not a parent panics", build: func() { _ = ParentExistence(setting.RulesetResource) }},
		// 下位の設定は、ほかの設定の上位にも属する先にもならない
		{name: "upper setting state of a lower setting panics", build: func() { _ = UpperSettingState(setting.SelectedActions) }},
		{name: "parent existence of a setting in an environment panics", build: func() { _ = ParentExistence(setting.EnvironmentWaitTimer) }},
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
		{name: "visibility conditions of different visibilities differ", a: RepositoryVisibility(repository.VisibilityPublic), b: RepositoryVisibility(repository.VisibilityPrivate), want: false},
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
		if got := RepositoryVisibility(repository.VisibilityPrivate).Visibility(); got != repository.VisibilityPrivate {
			t.Errorf("Visibility() = %v, want %v", got, repository.VisibilityPrivate)
		}
	})

	t.Run("parent existence returns the kind of the parent", func(t *testing.T) {
		if got := ParentExistence(setting.EnvironmentResource).Parent(); got != setting.EnvironmentResource {
			t.Errorf("Parent() = %v, want %v", got, setting.EnvironmentResource)
		}
	})
}

// TestRetrievalConditionAccessors_ZeroConditionPanics は、コンストラクタを通さないゼロ値の取得条件から、空の設定を上位の設定や属する先として読ませないことを確かめる。
func TestRetrievalConditionAccessors_ZeroConditionPanics(t *testing.T) {
	cases := []struct {
		name string
		read func() setting.Key
	}{
		{name: "upper of a zero upper setting state condition", read: UpperSettingStateCondition{}.Upper},
		{name: "parent of a zero parent existence condition", read: ParentExistenceCondition{}.Parent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("the accessor did not panic")
				}
			}()
			tc.read()
		})
	}
}

// TestUnavailableForVisibility は、設定の定義の公開範囲の取得条件から、設定が観測できない公開範囲なら理由と真を、観測できる公開範囲なら偽を返すことを確かめる。
//
//trace:checks FR-004 QR-002
func TestUnavailableForVisibility(t *testing.T) {
	cases := []struct {
		name            string
		key             setting.Key
		private         bool
		wantReason      UnavailableReason
		wantUnavailable bool
	}{
		{name: "a setting unavailable in private repositories is unavailable as private", key: setting.ForkPullRequestApproval, private: true, wantReason: RepositoryVisibility(repository.VisibilityPrivate), wantUnavailable: true},
		{name: "a setting unavailable in private repositories is available in a public repository", key: setting.ForkPullRequestApproval, private: false},
		{name: "a setting unavailable in public repositories is unavailable as public", key: setting.ActionsAccessLevel, private: false, wantReason: RepositoryVisibility(repository.VisibilityPublic), wantUnavailable: true},
		{name: "a setting unavailable in public repositories is available in a private repository", key: setting.ActionsAccessLevel, private: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := UnavailableForVisibility(tc.key, tc.private)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("UnavailableForVisibility(%s, %t) = (%v, %t), want (%v, %t)", tc.key, tc.private, reason, unavailable, tc.wantReason, tc.wantUnavailable)
			}
		})
	}
	// 公開範囲の取得条件を持たない設定の判定は、設定の定義と GitHub Access の食い違いのため止まる
	t.Run("a setting without a visibility retrieval condition stops", func(t *testing.T) {
		assertPanics(t, func() { _, _ = UnavailableForVisibility(setting.HasWiki, true) })
	})
}
