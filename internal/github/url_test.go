package github

import (
	"net/url"
	"testing"
)

// TestEnvironmentURL は、名前を1つのパス要素として送ることを確かめる。
//
//trace:checks FR-004 FR-011 QR-002
func TestEnvironmentURL(t *testing.T) {
	cases := []struct {
		name            string
		environmentName string
		wantEscaped     string
		wantPath        string
	}{
		{name: "plain name is one path element", environmentName: "production", wantEscaped: "/repos/owner/repo/environments/production", wantPath: "/repos/owner/repo/environments/production"},
		{name: "slash is escaped as %2F", environmentName: "a/b", wantEscaped: "/repos/owner/repo/environments/a%2Fb", wantPath: "/repos/owner/repo/environments/a/b"},
		{name: "space is escaped as %20", environmentName: "a b", wantEscaped: "/repos/owner/repo/environments/a%20b", wantPath: "/repos/owner/repo/environments/a b"},
		{name: "percent is escaped as %25", environmentName: "100%", wantEscaped: "/repos/owner/repo/environments/100%25", wantPath: "/repos/owner/repo/environments/100%"},
		{name: "literal %2F is not decoded", environmentName: "a%2Fb", wantEscaped: "/repos/owner/repo/environments/a%252Fb", wantPath: "/repos/owner/repo/environments/a%2Fb"},
		{name: "question mark is escaped as %3F", environmentName: "a?b", wantEscaped: "/repos/owner/repo/environments/a%3Fb", wantPath: "/repos/owner/repo/environments/a?b"},
		{name: "hash is escaped as %23", environmentName: "a#b", wantEscaped: "/repos/owner/repo/environments/a%23b", wantPath: "/repos/owner/repo/environments/a#b"},
		{name: "dots inside a name are kept", environmentName: "a..b", wantEscaped: "/repos/owner/repo/environments/a..b", wantPath: "/repos/owner/repo/environments/a..b"},
	}
	c := New(testToken)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, ok := c.environmentURL(mustReference(t, "owner/repo"), tc.environmentName)
			if !ok {
				t.Fatalf("environmentURL(%q) ok = false, want true", tc.environmentName)
			}
			if got := u.EscapedPath(); got != tc.wantEscaped {
				t.Errorf("environmentURL(%q) escaped path = %q, want %q", tc.environmentName, got, tc.wantEscaped)
			}
			if u.Path != tc.wantPath {
				t.Errorf("environmentURL(%q) path = %q, want %q", tc.environmentName, u.Path, tc.wantPath)
			}
			if u.Host != "api.github.com" || u.Scheme != "https" {
				t.Errorf("environmentURL(%q) = %q, want the client origin", tc.environmentName, u)
			}
		})
	}

	for _, name := range []string{".", ".."} {
		t.Run("dot segment "+name+" is not addressable", func(t *testing.T) {
			if u, ok := c.environmentURL(mustReference(t, "owner/repo"), name); ok {
				t.Errorf("environmentURL(%q) = %q, true, want false", name, u)
			}
		})
	}
}

// TestEnvironmentSubresourceURL は、Environment の URL の下に、個別パターン、変数、Secret の URL を、Path と RawPath の両方が同じ要素を指す形で足し、
// もとの Environment の URL を書き換えないことを確かめる。名前のエスケープは TestEnvironmentURL が確かめる。
//
//trace:checks FR-004 FR-011
func TestEnvironmentSubresourceURL(t *testing.T) {
	environment := New(testToken).destinationURL(mustReference(t, "owner/repo"), destination("a b/c"))
	cases := []struct {
		name        string
		got         *url.URL
		wantEscaped string
		wantPath    string
	}{
		{name: "deployment branch policies", got: deploymentBranchPoliciesURL(environment), wantEscaped: "/repos/owner/repo/environments/a%20b%2Fc/deployment-branch-policies", wantPath: "/repos/owner/repo/environments/a b/c/deployment-branch-policies"},
		{name: "deployment branch policy", got: deploymentBranchPolicyURL(environment, 42), wantEscaped: "/repos/owner/repo/environments/a%20b%2Fc/deployment-branch-policies/42", wantPath: "/repos/owner/repo/environments/a b/c/deployment-branch-policies/42"},
		{name: "environment variables", got: environmentVariablesURL(environment), wantEscaped: "/repos/owner/repo/environments/a%20b%2Fc/variables", wantPath: "/repos/owner/repo/environments/a b/c/variables"},
		{name: "environment variable", got: environmentVariableURL(environment, "REGION"), wantEscaped: "/repos/owner/repo/environments/a%20b%2Fc/variables/REGION", wantPath: "/repos/owner/repo/environments/a b/c/variables/REGION"},
		{name: "environment secrets", got: environmentSecretsURL(environment), wantEscaped: "/repos/owner/repo/environments/a%20b%2Fc/secrets", wantPath: "/repos/owner/repo/environments/a b/c/secrets"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.got.EscapedPath(); got != tc.wantEscaped {
				t.Errorf("escaped path = %q, want %q", got, tc.wantEscaped)
			}
			if tc.got.Path != tc.wantPath {
				t.Errorf("path = %q, want %q", tc.got.Path, tc.wantPath)
			}
		})
	}
	if got, want := environment.EscapedPath(), "/repos/owner/repo/environments/a%20b%2Fc"; got != want {
		t.Errorf("environment URL escaped path = %q after building the subresources, want %q", got, want)
	}
}

func TestRepositoryURL(t *testing.T) {
	cases := []struct {
		name   string
		client *Client
		want   string
	}{
		{
			name:   "default client targets api.github.com",
			client: New(testToken),
			want:   "https://api.github.com/repos/owner/repo",
		},
		{
			name:   "base URL path and query are ignored",
			client: New(testToken, WithBaseURL(&url.URL{Scheme: "http", Host: "127.0.0.1:1", Path: "/api/v3", RawQuery: "x=1"})),
			want:   "http://127.0.0.1:1/repos/owner/repo",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.client.repositoryURL(mustReference(t, "owner/repo")).String(); got != tc.want {
				t.Errorf("repositoryURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRepositoryVariableURL(t *testing.T) {
	cases := []struct {
		name         string
		variableName string
		wantEscaped  string
		wantPath     string
	}{
		{name: "plain name is one path element", variableName: "GO_VERSION", wantEscaped: "/repos/owner/repo/actions/variables/GO_VERSION", wantPath: "/repos/owner/repo/actions/variables/GO_VERSION"},
		{name: "slash is escaped as %2F", variableName: "A/B", wantEscaped: "/repos/owner/repo/actions/variables/A%2FB", wantPath: "/repos/owner/repo/actions/variables/A/B"},
	}
	c := New(testToken)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := c.repositoryVariableURL(mustReference(t, "owner/repo"), tc.variableName)
			if got := u.EscapedPath(); got != tc.wantEscaped {
				t.Errorf("repositoryVariableURL(%q) escaped path = %q, want %q", tc.variableName, got, tc.wantEscaped)
			}
			if u.Path != tc.wantPath {
				t.Errorf("repositoryVariableURL(%q) path = %q, want %q", tc.variableName, u.Path, tc.wantPath)
			}
		})
	}
}
