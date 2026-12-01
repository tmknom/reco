package github

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-005
func TestDecodeBranchExistence(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		want    bool
		wantErr error
	}{
		{name: "200 with the named branch exists", status: http.StatusOK, body: `{"name": "release/v1", "protected": false}`, want: true},
		{name: "301 for the former name of a renamed branch does not exist", status: http.StatusMovedPermanently, body: `{"message": "Moved Permanently"}`, want: false},
		{name: "404 for a missing branch does not exist", status: http.StatusNotFound, body: `{"message": "Branch not found"}`, want: false},
		{name: "404 for a missing repository is not found", status: http.StatusNotFound, body: `{"message": "Not Found"}`, wantErr: ErrNotFound},
		{name: "404 without a message is not found", status: http.StatusNotFound, body: `{}`, wantErr: ErrNotFound},
		{name: "404 whose body is not json is not found", status: http.StatusNotFound, body: `Branch not found`, wantErr: ErrNotFound},
		{name: "200 for a branch differing only in case is an unexpected response", status: http.StatusOK, body: `{"name": "Release/v1"}`, wantErr: ErrUnexpectedResponse},
		{name: "200 without a name is an unexpected response", status: http.StatusOK, body: `{"protected": false}`, wantErr: ErrUnexpectedResponse},
		{name: "200 whose body is not json is an unexpected response", status: http.StatusOK, body: `[`, wantErr: ErrUnexpectedResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeBranchExistence(tc.status, []byte(tc.body), "release/v1")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("decodeBranchExistence() error = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("decodeBranchExistence() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestObserveRepositoryNamedBranch は、名指したブランチの存在を、リポジトリの取得の直後に、名前をパスの一つの要素にして読むことを確かめる。
//
//trace:checks FR-005
func TestObserveRepositoryNamedBranch(t *testing.T) {
	const branchPath = repositoryPath + "/branches/release%2Fv1%23"

	t.Run("a named branch other than the default branch is read right after the repository", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:          githubtest.OK(repositoryBody),
			branchPath:              githubtest.OK(`{"name": "release/v1#"}`),
			workflowPermissionsPath: githubtest.OK(workflowPermissionsBody),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.ObserveRepositoryForNamedResources(t.Context(), mustReference(t, "owner/repo"), NamedResources{Branch: "release/v1#"}, setting.AreaWorkflowPermissions)
		if err != nil {
			t.Fatalf("ObserveRepositoryForNamedResources() error = %v", err)
		}
		want := &BranchExistence{Name: "release/v1#", Exists: true}
		if !reflect.DeepEqual(observed.NamedBranch, want) {
			t.Errorf("NamedBranch = %+v, want %+v", observed.NamedBranch, want)
		}
		wantRequests := []string{repositoryPath + "?", branchPath + "?", workflowPermissionsPath + "?"}
		if got := routes.Requests(); !reflect.DeepEqual(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
	})

	notRead := []struct {
		name   string
		branch string
	}{
		{name: "the default branch named is not read", branch: "main"},
		{name: "no branch named is not read", branch: ""},
	}
	for _, tc := range notRead {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{"GET " + repositoryPath: githubtest.OK(repositoryBody)}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.ObserveRepositoryForNamedResources(t.Context(), mustReference(t, "owner/repo"), NamedResources{Branch: tc.branch})
			if err != nil {
				t.Fatalf("ObserveRepositoryForNamedResources() error = %v", err)
			}
			if observed.NamedBranch != nil {
				t.Errorf("NamedBranch = %+v, want nil", observed.NamedBranch)
			}
			if got, want := s.RequestLines(), []string{"GET " + repositoryPath}; !reflect.DeepEqual(got, want) {
				t.Errorf("requests = %q, want %q", got, want)
			}
		})
	}

	failures := []struct {
		name     string
		response githubtest.Response
		want     error
	}{
		{name: "a failure response to the named branch fails the observation", response: githubtest.Response{Status: http.StatusInternalServerError}, want: ErrUnexpectedResponse},
		{name: "a not found response not for a missing branch fails the observation", response: githubtest.Response{Status: http.StatusNotFound, Body: `{"message": "Not Found"}`}, want: ErrNotFound},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
				repositoryPath: githubtest.OK(repositoryBody),
				branchPath:     tc.response,
			}}
			c := newTestClient(t, routes.ServeHTTP)

			_, err := c.ObserveRepositoryForNamedResources(t.Context(), mustReference(t, "owner/repo"), NamedResources{Branch: "release/v1#"})
			if !errors.Is(err, tc.want) {
				t.Fatalf("ObserveRepositoryForNamedResources() error = %v, want %v", err, tc.want)
			}
			if want := `fetch branch "release/v1#" of owner/repo: `; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error = %q, want prefix %q", err, want)
			}
		})
	}

	// 入力の検証が拒否する名前でも、検証済みの型を持たずに渡るため、宛先を組み立てる側で確かめる
	for _, name := range []string{".", ".."} {
		t.Run(name+" is not sent as a path element and fails the observation", func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{"GET " + repositoryPath: githubtest.OK(repositoryBody)}))
			c := New(testToken, WithBaseURL(s.URL()))

			_, err := c.ObserveRepositoryForNamedResources(t.Context(), mustReference(t, "owner/repo"), NamedResources{Branch: name})
			if !errors.Is(err, ErrUnexpectedResponse) {
				t.Fatalf("ObserveRepositoryForNamedResources() error = %v, want %v", err, ErrUnexpectedResponse)
			}
			if got, want := s.RequestLines(), []string{"GET " + repositoryPath}; !reflect.DeepEqual(got, want) {
				t.Errorf("requests = %q, want %q", got, want)
			}
		})
	}
}

func TestObservationResult_NamedBranchExists(t *testing.T) {
	observed := ObservationResult{NamedBranch: &BranchExistence{Name: "develop", Exists: false}}
	if observed.NamedBranchExists("develop") {
		t.Errorf("NamedBranchExists(%q) = true, want false", "develop")
	}
	if !(ObservationResult{NamedBranch: &BranchExistence{Name: "develop", Exists: true}}).NamedBranchExists("develop") {
		t.Errorf("NamedBranchExists(%q) = false, want true", "develop")
	}
}

func TestObservationResult_NamedBranchExistsOfUnreadBranchPanics(t *testing.T) {
	cases := []struct {
		name     string
		observed ObservationResult
	}{
		{name: "no branch read", observed: ObservationResult{}},
		{name: "another branch read", observed: ObservationResult{NamedBranch: &BranchExistence{Name: "Develop", Exists: true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("NamedBranchExists() did not panic")
				}
			}()
			_ = tc.observed.NamedBranchExists("develop")
		})
	}
}
