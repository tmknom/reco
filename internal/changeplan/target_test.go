package changeplan

import (
	"errors"
	"io/fs"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

//trace:checks FR-001 FR-002
func TestLoadTargets(t *testing.T) {
	file := func(files fstest.MapFS) configuration.File {
		return configuration.File{Dir: files, Name: "reco.yaml", Path: "./reco.yaml"}
	}
	declared := fstest.MapFS{"reco.yaml": {Data: []byte(twoRepositoriesSource)}}

	t.Run("valid configuration returns the selected declarations", func(t *testing.T) {
		sel := mustReference(t, "owner/second")
		got, err := LoadTargets(file(declared), &sel)
		if err != nil {
			t.Fatalf("LoadTargets() error = %v", err)
		}
		if want := []repository.Reference{mustReference(t, "owner/second")}; !slices.Equal(referencesOf(got.repositories), want) {
			t.Errorf("LoadTargets() = %v, want %v", referencesOf(got.repositories), want)
		}
	})

	t.Run("missing configuration file is invalid input with the message of the load failure", func(t *testing.T) {
		missing := file(fstest.MapFS{})
		_, err := LoadTargets(missing, nil)
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("LoadTargets() error = %v, want %v", err, fs.ErrNotExist)
		}
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("LoadTargets() error = %v, want %v", err, ErrInvalidInput)
		}
		// 文言は configuration が決めるため、読み込みの失敗の文言を変えずに返すことだけを確かめる
		_, loadErr := missing.Load()
		if err == nil || loadErr == nil || err.Error() != loadErr.Error() {
			t.Errorf("LoadTargets() error = %v, want the message of the load failure %v", err, loadErr)
		}
	})

	t.Run("invalid declaration of an unselected repository is invalid input", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/first\n    general:\n      allow_auto_merge: true\n  - name: owner/second\n    general:\n      allow_auto_merge: yes\n"
		sel := mustReference(t, "owner/first")
		_, err := LoadTargets(file(fstest.MapFS{"reco.yaml": {Data: []byte(src)}}), &sel)
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("LoadTargets() error = %v, want %v", err, ErrInvalidInput)
		}
	})

	t.Run("undeclared selection is invalid input naming it", func(t *testing.T) {
		sel := mustReference(t, "owner/other")
		_, err := LoadTargets(file(declared), &sel)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("LoadTargets() error = %v, want %v", err, ErrInvalidInput)
		}
		if !strings.Contains(err.Error(), "repository owner/other is not declared") {
			t.Errorf("LoadTargets() error = %q, want it to name the undeclared repository", err.Error())
		}
	})
}

//trace:checks FR-002
func TestSelectTargets(t *testing.T) {
	// 宣言は名前順と逆に並べ、並べ替える実装を失敗させる。
	first := repositoryDeclaration(t, "owner/second", true)
	second := repositoryDeclaration(t, "owner/repo", false)

	t.Run("no selection returns all declarations in the declared order", func(t *testing.T) {
		d := configuration.Declaration{Repositories: []configuration.RepositoryDeclaration{first, second}}
		got, err := selectTargets(d, nil)
		if err != nil {
			t.Fatalf("selectTargets() error = %v", err)
		}
		if want := []repository.Reference{first.Reference, second.Reference}; !slices.Equal(referencesOf(got), want) {
			t.Errorf("selectTargets() = %v, want %v", referencesOf(got), want)
		}
	})

	t.Run("selection differing only in letter case returns the declared spelling", func(t *testing.T) {
		d := configuration.Declaration{Repositories: []configuration.RepositoryDeclaration{first}}
		sel := mustReference(t, "Owner/SECOND")
		got, err := selectTargets(d, &sel)
		if err != nil {
			t.Fatalf("selectTargets() error = %v", err)
		}
		if want := []repository.Reference{first.Reference}; !slices.Equal(referencesOf(got), want) {
			t.Errorf("selectTargets() = %v, want the declared %v", referencesOf(got), want)
		}
	})

	t.Run("selection matching the middle declaration returns only it", func(t *testing.T) {
		third := repositoryDeclaration(t, "owner/third", true)
		d := configuration.Declaration{Repositories: []configuration.RepositoryDeclaration{first, second, third}}
		sel := second.Reference
		got, err := selectTargets(d, &sel)
		if err != nil {
			t.Fatalf("selectTargets() error = %v", err)
		}
		if want := []repository.Reference{second.Reference}; !slices.Equal(referencesOf(got), want) {
			t.Errorf("selectTargets() = %v, want %v", referencesOf(got), want)
		}
	})

	t.Run("undeclared selection is an error naming it", func(t *testing.T) {
		d := configuration.Declaration{Repositories: []configuration.RepositoryDeclaration{first, second}}
		sel := mustReference(t, "owner/other")
		_, err := selectTargets(d, &sel)
		if err == nil {
			t.Fatal("selectTargets() error = nil, want an error")
		}
		for _, want := range []string{"owner/other", "plan and apply take only declared repositories", "reco show"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("selectTargets() error = %q, want it to contain %q", err.Error(), want)
			}
		}
	})
}

// TestTargets_All は、選んだ対象リポジトリを設定宣言の並びで返し、それぞれがその宣言の名前と計画時の観測の範囲を返すことを確かめる。
// 範囲に加えるものの規則は TestPlanScope が確かめるため、ここでは対象ごとに自分の宣言から範囲を作ることだけを確かめる。
//
//trace:checks FR-002 FR-004
func TestTargets_All(t *testing.T) {
	// 二つ目だけが workflow permissions を宣言し、範囲が対象ごとに異なる
	const src = "repositories:\n" +
		"  - name: owner/second\n    general:\n      allow_auto_merge: true\n" +
		"  - name: owner/first\n    actions:\n      workflow_permissions:\n        default_workflow_permissions: read\n"
	targets, err := LoadTargets(configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}, nil)
	if err != nil {
		t.Fatalf("LoadTargets() error = %v", err)
	}

	got := targets.All()
	if len(got) != len(targets.repositories) {
		t.Fatalf("All() = %+v, want one target per declaration", got)
	}
	for i, target := range got {
		declaration := targets.repositories[i]
		if target.Reference() != declaration.Reference {
			t.Errorf("All()[%d].Reference() = %v, want %v", i, target.Reference(), declaration.Reference)
		}
		if want := planScope(declaration.DesiredState, settingdef.All()); !reflect.DeepEqual(target.PlanScope(), want) {
			t.Errorf("All()[%d].PlanScope() = %+v, want %+v", i, target.PlanScope(), want)
		}
	}
}

// TestTarget_WithObservation は、計画時の観測の範囲を覆う観測結果だけを対象と組にし、宣言した領域を読んでいない観測結果では止まることを確かめる。
//
//trace:checks FR-005
func TestTarget_WithObservation(t *testing.T) {
	const src = "repositories:\n" +
		"  - name: owner/repo\n    general:\n      allow_auto_merge: true\n" +
		"    actions:\n      workflow_permissions:\n        default_workflow_permissions: read\n"
	targets, err := LoadTargets(configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}, nil)
	if err != nil {
		t.Fatalf("LoadTargets() error = %v", err)
	}
	target := targets.All()[0]

	t.Run("observation covering the plan scope is paired with the declaration", func(t *testing.T) {
		observed := observationtest.ResultIn(target.PlanScope(), observationtest.RepositoryID(7))
		got := target.WithObservation(observed)
		if !reflect.DeepEqual(got, ObservedTarget{declaration: target.declaration, observed: observed}) {
			t.Errorf("WithObservation() = %+v, want the declaration with the given observation", got)
		}
	})

	t.Run("observation without a declared area panics", func(t *testing.T) {
		// 宣言した workflow permissions の領域を読まない観測結果
		observed := observationtest.ResultOf(observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false)))
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("WithObservation() did not panic")
			}
			if _, isRuntimeError := r.(runtime.Error); isRuntimeError {
				t.Errorf("WithObservation() stopped by a runtime error: %v", r)
			}
		}()
		target.WithObservation(observed)
	})
}

func repositoryDeclaration(t *testing.T, name string, desired bool) configuration.RepositoryDeclaration {
	t.Helper()
	return configuration.RepositoryDeclaration{
		Reference:    mustReference(t, name),
		DesiredState: configuration.DesiredState{General: configuration.General{AllowAutoMerge: &desired}},
	}
}

func referencesOf(declarations []configuration.RepositoryDeclaration) []repository.Reference {
	var references []repository.Reference
	for _, d := range declarations {
		references = append(references, d.Reference)
	}
	return references
}
