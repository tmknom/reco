package planobservation

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
)

// threeRepositoriesSource は、二つ目だけが workflow permissions を宣言し、観測の範囲が対象ごとに異なる設定宣言。
const threeRepositoriesSource = "repositories:\n" +
	"  - name: owner/first\n    general:\n      allow_auto_merge: true\n" +
	"  - name: owner/second\n    actions:\n      workflow_permissions:\n        default_workflow_permissions: read\n" +
	"  - name: owner/third\n    general:\n      allow_auto_merge: true\n"

// sequence は、観測の開始の知らせと、stub に届いた要求を、起きた順に持つ。
type sequence struct {
	mu     sync.Mutex
	events []string
}

func (s *sequence) add(event string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *sequence) starting(target repository.Reference, position, total int) {
	s.add(fmt.Sprintf("start %s %d/%d", target, position, total))
}

func (s *sequence) recording(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.add(r.Method + " " + r.URL.Path)
		handler.ServeHTTP(w, r)
	})
}

// TestObserveTargets は、選んだ全対象を設定宣言の並びで、対象ごとの計画時の観測の範囲で観測し、宣言と観測結果を対にして返すことを確かめる。
// 観測の開始は、対象ごとに、その対象の最初の要求より前に、何番目かと選んだ対象の数を添えて知らせる。
//
//trace:checks FR-004 FR-008
func TestObserveTargets(t *testing.T) {
	var seq sequence
	server := githubtest.NewServer(t, seq.recording(githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/first":                               githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		"GET /repos/owner/second":                              githubtest.OK(githubtest.RepositoryBody{ID: 2}.JSON()),
		"GET /repos/owner/second/actions/permissions/workflow": githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
		"GET /repos/owner/third":                               githubtest.OK(githubtest.RepositoryBody{ID: 3}.JSON()),
	})))
	client := github.New("test-token", github.WithBaseURL(server.URL()))

	got, err := ObserveTargets(t.Context(), client, loadTargets(t, threeRepositoriesSource), seq.starting)
	if err != nil {
		t.Fatalf("ObserveTargets() error = %v", err)
	}
	want := []string{
		"start owner/first 1/3", "GET /repos/owner/first",
		"start owner/second 2/3", "GET /repos/owner/second", "GET /repos/owner/second/actions/permissions/workflow",
		"start owner/third 3/3", "GET /repos/owner/third",
	}
	if !slices.Equal(seq.events, want) {
		t.Errorf("events = %v, want %v", seq.events, want)
	}
	// 対の中身は非公開のため、変更計画に渡して、対象ごとに自分の観測結果の ID を持つことを確かめる
	type planned struct {
		target string
		id     repository.ID
	}
	var plans []planned
	for _, r := range changeplan.Generate(got).Repositories {
		plans = append(plans, planned{r.Target.String(), r.RepositoryID})
	}
	if want := []planned{{"owner/first", 1}, {"owner/second", 2}, {"owner/third", 3}}; !slices.Equal(plans, want) {
		t.Errorf("plans = %v, want %v", plans, want)
	}
}

// TestObserveTargets_FailureStopsObservation は、観測操作の失敗で残りの対象を観測せず、観測できた対象も返さないことを確かめる。
// 観測の開始は、失敗した対象までを知らせ、残りの対象は知らせない。
//
//trace:checks FR-008 INV-002
func TestObserveTargets_FailureStopsObservation(t *testing.T) {
	var seq sequence
	server := githubtest.NewServer(t, seq.recording(githubtest.Routes(t, map[string]githubtest.Response{
		"GET /repos/owner/first":  githubtest.OK(githubtest.RepositoryBody{ID: 1}.JSON()),
		"GET /repos/owner/second": {Status: http.StatusForbidden},
	})))
	client := github.New("test-token", github.WithBaseURL(server.URL()))
	const src = "repositories:\n" +
		"  - name: owner/first\n    general:\n      allow_auto_merge: true\n" +
		"  - name: owner/second\n    general:\n      allow_auto_merge: true\n" +
		"  - name: owner/third\n    general:\n      allow_auto_merge: true\n"

	got, err := ObserveTargets(t.Context(), client, loadTargets(t, src), seq.starting)
	if !errors.Is(err, observation.ErrForbidden) {
		t.Errorf("ObserveTargets() error = %v, want %v", err, observation.ErrForbidden)
	}
	if errors.Is(err, changeplan.ErrInvalidInput) {
		t.Errorf("ObserveTargets() error = %v, want an observation failure that is not %v", err, changeplan.ErrInvalidInput)
	}
	// 文言は対象名を含むため、包まずに返す
	if err == nil || !strings.HasPrefix(err.Error(), "fetch repository owner/second") {
		t.Errorf("ObserveTargets() error = %v, want it to start with %q", err, "fetch repository owner/second")
	}
	if got != nil {
		t.Errorf("ObserveTargets() = %+v, want nil", got)
	}
	want := []string{"start owner/first 1/3", "GET /repos/owner/first", "start owner/second 2/3", "GET /repos/owner/second"}
	if !slices.Equal(seq.events, want) {
		t.Errorf("events = %v, want %v", seq.events, want)
	}
}

// loadTargets は、設定宣言 src から、全リポジトリを選んだ対象を作る。
func loadTargets(t *testing.T, src string) changeplan.Targets {
	t.Helper()
	targets, err := changeplan.LoadTargets(configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(src)}}, Name: "reco.yaml", Path: "./reco.yaml"}, nil)
	if err != nil {
		t.Fatalf("LoadTargets() error = %v", err)
	}
	return targets
}
