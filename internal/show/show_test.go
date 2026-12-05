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
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

var errWrite = errors.New("write failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

//trace:checks FR-004 QR-002
func TestWriteObservationResult(t *testing.T) {
	target := mustReference(t, "owner/repo")
	// 非公開リポジトリと公開リポジトリでは観測できる設定が違うため、基準を公開範囲ごとに作る。
	// 各ケースは、どちらかの基準の一部を差し替えて作る。どのケースも同じ General の値にする
	private := observationOfAllAreas()
	private.SecretScanning = &github.SecretScanning{
		Enabled: github.Unavailable[bool](github.UnavailablePrivateRepository), PushProtection: github.Unavailable[bool](github.UnavailablePrivateRepository),
	}
	private.PrivateVulnerabilityReporting = &github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](github.UnavailablePrivateRepository)}
	private.CodeScanningDefaultSetup = &github.CodeScanningDefaultSetup{
		State:       github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailablePrivateRepository),
		Languages:   github.Unavailable[[]string](github.UnavailablePrivateRepository),
		QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailablePrivateRepository),
		ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailablePrivateRepository),
	}
	private.Rulesets = &github.Rulesets{Existing: github.Unavailable[[]github.Ruleset](github.UnavailablePrivateRepository)}
	public := observationOfAllAreas()
	public.ActionsAccess = &github.ActionsAccess{AccessLevel: github.Unavailable[setting.AccessLevel](github.UnavailablePublicRepository)}
	public.ForkPullRequestApproval = &github.ForkPullRequestApproval{ApprovalPolicy: github.Observed(setting.ForkPullRequestApprovalFirstTimeContributors)}
	public.PrivateForkPullRequestWorkflows = &github.PrivateForkPullRequestWorkflows{
		Conditions: github.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](github.UnavailablePublicRepository),
	}
	general := private.General
	allPolicy := private.ActionsPermissions
	readOnly := private.WorkflowPermissions
	notShared := private.ActionsAccess
	privateApproval := private.ForkPullRequestApproval
	noForkWorkflows := private.PrivateForkPullRequestWorkflows
	retention := private.Retention
	defaultOIDCSubject := private.OIDCSubject
	noVariables := private.RepositoryVariables
	noEnvironments := private.Environments
	enabledDependabot := private.Dependabot
	privateSecretScanning := private.SecretScanning
	privateVulnerabilityReporting := private.PrivateVulnerabilityReporting
	privateDefaultSetup := private.CodeScanningDefaultSetup
	privateRulesets := private.Rulesets
	const (
		noRulesets          = "    # rulesets: none\n"
		privateRulesetLines = "    # rulesets: unavailable (the repository is private)\n"
		header              = "repositories:\n  - name: owner/repo\n"
		generalLines        = "    general:\n      delete_branch_on_merge: true\n      allow_auto_merge: false\n" +
			"      allow_squash_merge: true\n      allow_merge_commit: false\n      allow_rebase_merge: false\n      allow_update_branch: false\n" +
			"      squash_merge_commit:\n        title: COMMIT_OR_PR_TITLE\n        message: COMMIT_MESSAGES\n" +
			"      merge_commit:\n        title: MERGE_MESSAGE\n        message: PR_TITLE\n" +
			"      has_issues: false\n      has_projects: false\n      has_wiki: false\n      web_commit_signoff_required: false\n" +
			"      description: \"\"\n      homepage: \"\"\n" +
			"      topics: []\n      is_template: false\n" +
			"      has_pull_requests: true\n      pull_request_creation_policy: all\n      default_branch: \"main\"\n"
		allPermissions                      = "    actions:\n      permissions:\n        enabled: true\n        allowed_actions: all\n        sha_pinning_required: true\n"
		readOnlyWorkflow                    = "      workflow_permissions:\n        default_workflow_permissions: read\n        can_approve_pull_request_reviews: false\n"
		notSharedAccess                     = "      access:\n        access_level: none\n"
		privateForkPullRequestsAndRetention = "      # fork_pr_contributor_approval:\n      #   approval_policy: unavailable (the repository is private)\n" +
			"      fork_pr_workflows_private_repos:\n" +
			"        run_workflows_from_fork_pull_requests: false\n        send_write_tokens_to_workflows: false\n" +
			"        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: false\n" +
			"      artifact_and_log_retention:\n        days: 30 # maximum allowed: 400\n"
		defaultOIDCSubjectLines = "      oidc_subject:\n        use_default: true\n        use_immutable_subject: false\n"
		noVariable              = "      # variables: none\n"
		noEnvironment           = "    # environments: none\n"
		publicSecurity          = "    security:\n      dependabot_alerts: true\n      dependabot_security_updates: true\n" +
			"      secret_scanning: true\n      secret_scanning_push_protection: true\n      private_vulnerability_reporting: false\n" +
			"      code_scanning_default_setup:\n        state: not-configured\n"
		privateSecurity = "    security:\n      dependabot_alerts: true\n      dependabot_security_updates: true\n" +
			"      # secret_scanning: unavailable (the repository is private)\n" +
			"      # secret_scanning_push_protection: unavailable (the repository is private)\n" +
			"      # private_vulnerability_reporting: unavailable (the repository is private)\n" +
			"      # code_scanning_default_setup:\n      #   state: unavailable (the repository is private)\n"
	)
	cases := []struct {
		name     string
		observed github.ObservationResult
		want     string
	}{
		{
			name:     "all areas of a private repository are shown in the configuration structure with rulesets after security, and the all policy omits the criteria",
			observed: private,
			want: header +
				generalLines +
				allPermissions + readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "opposite workflow and access values are shown as observed",
			observed: github.ObservationResult{
				RepositoryID:                    1,
				General:                         general,
				ActionsPermissions:              allPolicy,
				WorkflowPermissions:             &github.WorkflowPermissions{DefaultWorkflowPermissions: github.Observed(setting.PermissionWrite), CanApprovePullRequestReviews: true},
				ActionsAccess:                   &github.ActionsAccess{AccessLevel: github.Observed(setting.AccessUser)},
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header +
				generalLines +
				allPermissions +
				"      workflow_permissions:\n        default_workflow_permissions: write\n        can_approve_pull_request_reviews: true\n" +
				"      access:\n        access_level: user\n" +
				privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "selected policy shows the three criteria with one quoted pattern per line",
			observed: github.ObservationResult{
				RepositoryID: 1,
				General:      general,
				ActionsPermissions: &github.ActionsPermissions{
					Enabled:            true,
					AllowedActions:     github.Observed(setting.AllowedActionsSelected),
					SHAPinningRequired: github.Observed(false),
					SelectedActions: github.Observed(setting.SelectedActionsCriteria{
						GitHubOwnedAllowed: true,
						VerifiedAllowed:    false,
						PatternsAllowed:    []string{"actions/checkout@v4", "example/*"},
					}),
				},
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   notShared,
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: true\n        allowed_actions: selected\n        selected_actions:\n" +
				"          github_owned_allowed: true\n          verified_allowed: false\n          patterns_allowed:\n" +
				"            - \"actions/checkout@v4\"\n            - \"example/*\"\n        sha_pinning_required: false\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "selected policy without patterns shows the empty sequence",
			observed: github.ObservationResult{
				RepositoryID: 1,
				General:      general,
				ActionsPermissions: &github.ActionsPermissions{
					Enabled:            true,
					AllowedActions:     github.Observed(setting.AllowedActionsSelected),
					SHAPinningRequired: github.Observed(false),
					SelectedActions:    github.Observed(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true}),
				},
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   notShared,
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: true\n        allowed_actions: selected\n        selected_actions:\n" +
				"          github_owned_allowed: true\n          verified_allowed: true\n          patterns_allowed: []\n        sha_pinning_required: false\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "disabled actions shows only enabled without the policy, the criteria, and sha_pinning_required",
			observed: github.ObservationResult{
				RepositoryID: 1,
				General:      general,
				ActionsPermissions: &github.ActionsPermissions{
					AllowedActions:     github.Unavailable[setting.AllowedActionsPolicy](github.UnavailableActionsDisabled),
					SHAPinningRequired: github.Unavailable[bool](github.UnavailableActionsDisabled),
					SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableActionsDisabled),
				},
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   notShared,
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: false\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "public repository shows the settings readable only on public repositories, and access and private fork workflows as comments",
			observed: github.ObservationResult{
				RepositoryID:                    1,
				General:                         general,
				ActionsPermissions:              allPolicy,
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   public.ActionsAccess,
				ForkPullRequestApproval:         public.ForkPullRequestApproval,
				PrivateForkPullRequestWorkflows: public.PrivateForkPullRequestWorkflows,
				Retention:                       &github.Retention{Days: 30, MaximumAllowedDays: 90},
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  public.SecretScanning,
				PrivateVulnerabilityReporting:   public.PrivateVulnerabilityReporting,
				CodeScanningDefaultSetup:        public.CodeScanningDefaultSetup,
				Rulesets:                        public.Rulesets,
			},
			want: header + generalLines + allPermissions + readOnlyWorkflow +
				"      # access:\n      #   access_level: unavailable (the repository is public)\n" +
				"      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n" +
				"      # fork_pr_workflows_private_repos: unavailable (the repository is public)\n" +
				"      artifact_and_log_retention:\n        days: 30 # maximum allowed: 90\n" +
				defaultOIDCSubjectLines + noVariable + noEnvironment + publicSecurity + noRulesets,
		},
		{
			name: "organization access level is shown as observed",
			observed: github.ObservationResult{
				RepositoryID:                    1,
				General:                         general,
				ActionsPermissions:              allPolicy,
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   &github.ActionsAccess{AccessLevel: github.Observed(setting.AccessOrganization)},
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines + allPermissions + readOnlyWorkflow +
				"      access:\n        access_level: organization\n" +
				privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "an unknown allowed_actions value is a comment, selected_actions is omitted, and sha_pinning_required is shown",
			observed: github.ObservationResult{
				RepositoryID: 1,
				General:      general,
				ActionsPermissions: &github.ActionsPermissions{
					Enabled:            true,
					AllowedActions:     github.Unavailable[setting.AllowedActionsPolicy](github.UnavailableUnknownValue),
					SHAPinningRequired: github.Observed(true),
					SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableUnknownValue),
				},
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   notShared,
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: true\n" +
				"        # allowed_actions: unavailable (GitHub returned a value that reco does not know)\n" +
				"        sha_pinning_required: true\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "an unknown default_workflow_permissions value is a comment and can_approve_pull_request_reviews is shown",
			observed: github.ObservationResult{
				RepositoryID:       1,
				General:            general,
				ActionsPermissions: allPolicy,
				WorkflowPermissions: &github.WorkflowPermissions{
					DefaultWorkflowPermissions:   github.Unavailable[setting.PermissionLevel](github.UnavailableUnknownValue),
					CanApprovePullRequestReviews: true,
				},
				ActionsAccess:                   notShared,
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines + allPermissions +
				"      workflow_permissions:\n        # default_workflow_permissions: unavailable (GitHub returned a value that reco does not know)\n        can_approve_pull_request_reviews: true\n" +
				notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "an unknown access_level value comments out the whole access key",
			observed: github.ObservationResult{
				RepositoryID:                    1,
				General:                         general,
				ActionsPermissions:              allPolicy,
				WorkflowPermissions:             readOnly,
				ActionsAccess:                   &github.ActionsAccess{AccessLevel: github.Unavailable[setting.AccessLevel](github.UnavailableUnknownValue)},
				ForkPullRequestApproval:         privateApproval,
				PrivateForkPullRequestWorkflows: noForkWorkflows,
				Retention:                       retention,
				OIDCSubject:                     defaultOIDCSubject,
				RepositoryVariables:             noVariables,
				Environments:                    noEnvironments,
				Dependabot:                      enabledDependabot,
				SecretScanning:                  privateSecretScanning,
				PrivateVulnerabilityReporting:   privateVulnerabilityReporting,
				CodeScanningDefaultSetup:        privateDefaultSetup,
				Rulesets:                        privateRulesets,
			},
			want: header + generalLines + allPermissions + readOnlyWorkflow +
				"      # access:\n      #   access_level: unavailable (GitHub returned a value that reco does not know)\n" +
				privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeObservationResult(&out, target, tc.observed); err != nil {
				t.Fatalf("writeObservationResult() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeObservationResult() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		err := writeObservationResult(failingWriter{}, target, private)
		if !errors.Is(err, errWrite) {
			t.Errorf("writeObservationResult() error = %v, want %v", err, errWrite)
		}
	})
}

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
			if !errors.Is(err, github.ErrForbidden) {
				t.Errorf("Run() error = %v, want %v", err, github.ErrForbidden)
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

	if !errors.Is(err, github.ErrForbidden) {
		t.Errorf("RunJSON() error = %v, want %v", err, github.ErrForbidden)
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
