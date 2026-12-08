package show

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

var errWrite = errors.New("write failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

//trace:checks FR-004
func TestRun(t *testing.T) {
	target := mustReference(t, "owner/repo")

	t.Run("all areas are observed with GET only and written to Out", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, privateRepositoryRoutes()))
		var out bytes.Buffer
		cfg := Config{Token: "test-token", Target: target, Out: &out, GitHubOptions: []github.Option{github.WithBaseURL(server.URL())}}

		if err := Run(context.Background(), cfg); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		// 非公開リポジトリのため、承認ポリシーと CodeQL Default setup の取得は送らない
		want := []string{"GET " + repositoryPath, "GET " + actionsPermissionsPath, "GET " + workflowPermissionsPath, "GET " + actionsAccessPath,
			"GET " + privateForkPullRequestWorkflowsPath, "GET " + retentionPath, "GET " + oidcSubjectPath, "GET " + variablesPath, "GET " + environmentsPath,
			"GET " + environmentsPath + "/staging/variables", "GET " + vulnerabilityAlertsPath, "GET " + securityFixesPath}
		if got := server.RequestLines(); !slices.Equal(got, want) {
			t.Errorf("got requests %v, want %v", got, want)
		}
		for _, r := range server.Requests() {
			if !strings.Contains(r.Authorization, "test-token") {
				t.Errorf("got Authorization %q, want it to contain the token", r.Authorization)
			}
		}
		for _, observed := range []string{
			"default_workflow_permissions: write", `        - name: "GO_VERSION"`, `- name: "staging"`, `          - name: "REGION"`, "dependabot_security_updates: true # paused",
			"      #   approval_policy: unavailable (the repository is private)",
			"        days: 90 # maximum allowed: 400",
			"        include_claim_keys:\n          - \"repo\"",
			"# secret_scanning: unavailable (the repository is private)",
			"# private_vulnerability_reporting: unavailable (the repository is private)",
			"      # code_scanning_default_setup:\n      #   state: unavailable (the repository is private)",
			"    # rulesets: unavailable (the repository is private)",
		} {
			if !strings.Contains(out.String(), observed) {
				t.Errorf("got Out %q, want it to contain %q", out.String(), observed)
			}
		}
	})

	failures := []struct {
		name       string
		failedPath string
	}{
		{name: "actions permissions failure is returned as an error instead of omitting the settings", failedPath: actionsPermissionsPath},
		{name: "workflow permissions failure is returned without writing to Out", failedPath: workflowPermissionsPath},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			// 失敗した取得より後の領域は登録しない。失敗のあとに観測を続ければ、stub が登録のない要求として報告する
			routes := map[string]githubtest.Response{
				"GET " + repositoryPath:         githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, Admin: true}.JSON()),
				"GET " + actionsPermissionsPath: githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()),
			}
			routes["GET "+tc.failedPath] = githubtest.Response{Status: http.StatusForbidden}
			server := githubtest.NewServer(t, githubtest.Routes(t, routes))
			var out bytes.Buffer
			cfg := Config{Token: "test-token", Target: target, Out: &out, GitHubOptions: []github.Option{github.WithBaseURL(server.URL())}}

			err := Run(context.Background(), cfg)
			if !errors.Is(err, observation.ErrForbidden) {
				t.Errorf("Run() error = %v, want %v", err, observation.ErrForbidden)
			}
			if out.Len() != 0 {
				t.Errorf("got Out %q, want empty", out.String())
			}
		})
	}
}

const schemaPath = "../../docs/spec/json-output.schema.json"

//trace:checks FR-004 FR-014 QR-002
func TestRunJSON(t *testing.T) {
	target := mustReference(t, "owner/repo")
	strict := jsonoutputtest.Strict(t, schemaPath, nil)
	cases := []struct {
		name   string
		routes func() map[string]githubtest.Response
		golden string
	}{
		{name: "public repository is written as the golden result", routes: publicRepositoryRoutes, golden: "testdata/public.golden.json"},
		{name: "private repository is written as the golden result", routes: privateRepositoryRoutes, golden: "testdata/private.golden.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := githubtest.NewServer(t, githubtest.Routes(t, tc.routes()))
			var out bytes.Buffer
			cfg := Config{Token: "test-token", Target: target, Out: &out, GitHubOptions: []github.Option{github.WithBaseURL(server.URL())}}

			if err := RunJSON(context.Background(), cfg); err != nil {
				t.Fatalf("RunJSON() error = %v", err)
			}
			var got any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("got Out %q, want one JSON value: %v", out.String(), err)
			}
			golden, err := os.ReadFile(tc.golden)
			if err != nil {
				t.Fatalf("read %s: %v", tc.golden, err)
			}
			var want any
			if err := json.Unmarshal(golden, &want); err != nil {
				t.Fatalf("decode %s: %v", tc.golden, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("RunJSON() wrote %s, want the content of %s", out.String(), tc.golden)
			}
			if err := strict.Validate(got); err != nil {
				t.Errorf("the result does not conform to the schema: %v", err)
			}

			// 出力形式は観測の範囲と要求の並びを変えない
			defaultServer := githubtest.NewServer(t, githubtest.Routes(t, tc.routes()))
			defaultCfg := Config{Token: "test-token", Target: target, Out: &bytes.Buffer{}, GitHubOptions: []github.Option{github.WithBaseURL(defaultServer.URL())}}
			if err := Run(context.Background(), defaultCfg); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if got, want := server.RequestLines(), defaultServer.RequestLines(); !slices.Equal(got, want) {
				t.Errorf("RunJSON() sent %v, want the requests of Run %v", got, want)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		server := githubtest.NewServer(t, githubtest.Routes(t, privateRepositoryRoutes()))
		cfg := Config{Token: "test-token", Target: target, Out: failingWriter{}, GitHubOptions: []github.Option{github.WithBaseURL(server.URL())}}

		if err := RunJSON(context.Background(), cfg); !errors.Is(err, errWrite) {
			t.Errorf("RunJSON() error = %v, want %v", err, errWrite)
		}
	})
}

func TestRunJSON_UnknownValueIsNotExposed(t *testing.T) {
	routes := privateRepositoryRoutes()
	routes["GET "+actionsPermissionsPath] = githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: uninterpretedMarker}.JSON())
	server := githubtest.NewServer(t, githubtest.Routes(t, routes))
	var out bytes.Buffer
	cfg := Config{Token: "test-token", Target: mustReference(t, "owner/repo"), Out: &out, GitHubOptions: []github.Option{github.WithBaseURL(server.URL())}}

	if err := RunJSON(context.Background(), cfg); err != nil {
		t.Fatalf("RunJSON() error = %v", err)
	}

	if strings.Contains(out.String(), uninterpretedMarker) {
		t.Errorf("got Out %s, want no unknown value %q", out.String(), uninterpretedMarker)
	}
	var result struct {
		Repository struct {
			Settings []map[string]any `json:"settings"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("got Out %q, want one JSON value: %v", out.String(), err)
	}
	want := map[string]any{"key": string(setting.AllowedActions), "unavailable_reason": "unknown_value"}
	if !slices.ContainsFunc(result.Repository.Settings, func(element map[string]any) bool { return reflect.DeepEqual(element, want) }) {
		t.Errorf("got settings %v, want %v", result.Repository.Settings, want)
	}
}

func TestRunJSON_ObservationFailure(t *testing.T) {
	// 失敗した取得より後の領域は登録しない。失敗のあとに観測を続ければ、stub が登録のない要求として報告する
	server := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET " + repositoryPath:          githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, Admin: true}.JSON()),
		"GET " + actionsPermissionsPath:  githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "all"}.JSON()),
		"GET " + workflowPermissionsPath: {Status: http.StatusForbidden},
	}))
	var out bytes.Buffer
	cfg := Config{Token: "test-token", Target: mustReference(t, "owner/repo"), Out: &out, GitHubOptions: []github.Option{github.WithBaseURL(server.URL())}}

	err := RunJSON(context.Background(), cfg)

	if !errors.Is(err, observation.ErrForbidden) {
		t.Errorf("RunJSON() error = %v, want %v", err, observation.ErrForbidden)
	}
	if out.Len() != 0 {
		t.Errorf("got Out %q, want empty", out.String())
	}
}

func mustReference(t *testing.T, name string) repository.Reference {
	t.Helper()
	reference, err := repository.ParseReference(name)
	if err != nil {
		t.Fatalf("ParseReference(%q) error = %v", name, err)
	}
	return reference
}
