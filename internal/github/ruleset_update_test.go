package github

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

//trace:checks INV-001 FR-011
func TestEncodeRulesetCreation(t *testing.T) {
	pullRequest := setting.PullRequestRule(setting.PullRequestParameters{
		RequiredApprovingReviewCount:               1,
		DismissStaleReviewsOnPush:                  true,
		RequireCodeOwnerReview:                     false,
		RequireLastPushApproval:                    true,
		RequiredReviewThreadResolution:             false,
		AllowedMergeMethods:                        []setting.AllowedMergeMethod{setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodMerge},
		RequireExtraApprovalForUnattributedChanges: false,
	})
	statusChecks := setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{
		RequiredStatusChecks:             []setting.StatusCheck{{Context: "test"}, {Context: "lint", IntegrationID: 15368}},
		StrictRequiredStatusChecksPolicy: true,
	})
	full := setting.Ruleset{
		Target:      setting.RulesetTargetBranch,
		Enforcement: setting.RulesetEnforcementActive,
		Conditions:  setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH", "refs/heads/release"}, Exclude: []string{"refs/heads/tmp"}}},
		BypassActors: []setting.BypassActor{
			{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways},
			{ActorType: setting.BypassActorDeployKey, BypassMode: setting.BypassModeAlways},
		},
		Rules: []setting.RulesetRule{pullRequest, setting.DeletionRule(), setting.NonFastForwardRule(), statusChecks},
	}
	cases := []struct {
		name    string
		ruleset string
		value   setting.Ruleset
		// want は、キーの並びとエスケープの形まで固定するため、本文の JSON の文字列で持つ。
		want string
	}{
		{
			name:    "sends every field in the declared order, with null actor_id for DeployKey and the declared pull_request parameters",
			ruleset: "protect",
			value:   full,
			want: `{"name":"protect","target":"branch","enforcement":"active",` +
				`"conditions":{"ref_name":{"include":["~DEFAULT_BRANCH","refs/heads/release"],"exclude":["refs/heads/tmp"]}},` +
				`"bypass_actors":[{"actor_type":"RepositoryRole","actor_id":5,"bypass_mode":"always"},{"actor_type":"DeployKey","actor_id":null,"bypass_mode":"always"}],` +
				`"rules":[{"type":"pull_request","parameters":{"required_approving_review_count":1,"dismiss_stale_reviews_on_push":true,"require_code_owner_review":false,"require_last_push_approval":true,"required_review_thread_resolution":false,"allowed_merge_methods":["squash","merge"],"require_extra_approval_for_unattributed_changes":false}},{"type":"deletion"},{"type":"non_fast_forward"},` +
				`{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"},{"context":"lint","integration_id":15368}],"strict_required_status_checks_policy":true,"do_not_enforce_on_create":false}}]}`,
		},
		{
			name:    "nil collections are sent as empty arrays",
			ruleset: "protect",
			value: setting.Ruleset{
				Target:      setting.RulesetTargetBranch,
				Enforcement: setting.RulesetEnforcementDisabled,
				Conditions:  setting.RulesetConditions{RefName: &setting.RefNameCondition{}},
			},
			want: `{"name":"protect","target":"branch","enforcement":"disabled","conditions":{"ref_name":{"include":[],"exclude":[]}},"bypass_actors":[],"rules":[]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(encodeRulesetCreation(mustRulesetName(t, tc.ruleset), tc.value)); got != tc.want {
				t.Errorf("encodeRulesetCreation() = %s, want %s", got, tc.want)
			}
		})
	}
}

//trace:checks INV-001 FR-011
func TestEncodeRulesetValueUpdate(t *testing.T) {
	pullRequest := setting.PullRequestRule(setting.PullRequestParameters{
		RequiredApprovingReviewCount:               1,
		DismissStaleReviewsOnPush:                  true,
		RequireCodeOwnerReview:                     false,
		RequireLastPushApproval:                    true,
		RequiredReviewThreadResolution:             false,
		AllowedMergeMethods:                        []setting.AllowedMergeMethod{setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodMerge},
		RequireExtraApprovalForUnattributedChanges: false,
	})
	statusChecks := setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{
		RequiredStatusChecks:             []setting.StatusCheck{{Context: "test"}, {Context: "lint", IntegrationID: 15368}},
		StrictRequiredStatusChecksPolicy: true,
	})
	full := setting.Ruleset{
		Target:      setting.RulesetTargetBranch,
		Enforcement: setting.RulesetEnforcementActive,
		Conditions:  setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH", "refs/heads/release"}, Exclude: []string{"refs/heads/tmp"}}},
		BypassActors: []setting.BypassActor{
			{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways},
			{ActorType: setting.BypassActorDeployKey, BypassMode: setting.BypassModeAlways},
		},
		Rules: []setting.RulesetRule{pullRequest, setting.DeletionRule(), setting.NonFastForwardRule(), statusChecks},
	}
	cases := []struct {
		name  string
		value setting.Ruleset
		// want は、キーの並びとエスケープの形まで固定するため、本文の JSON の文字列で持つ。
		want string
	}{
		{
			name:  "sends every value field in the declared order without name, with null actor_id for DeployKey and the declared pull_request parameters",
			value: full,
			want: `{"target":"branch","enforcement":"active",` +
				`"conditions":{"ref_name":{"include":["~DEFAULT_BRANCH","refs/heads/release"],"exclude":["refs/heads/tmp"]}},` +
				`"bypass_actors":[{"actor_type":"RepositoryRole","actor_id":5,"bypass_mode":"always"},{"actor_type":"DeployKey","actor_id":null,"bypass_mode":"always"}],` +
				`"rules":[{"type":"pull_request","parameters":{"required_approving_review_count":1,"dismiss_stale_reviews_on_push":true,"require_code_owner_review":false,"require_last_push_approval":true,"required_review_thread_resolution":false,"allowed_merge_methods":["squash","merge"],"require_extra_approval_for_unattributed_changes":false}},{"type":"deletion"},{"type":"non_fast_forward"},` +
				`{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"},{"context":"lint","integration_id":15368}],"strict_required_status_checks_policy":true,"do_not_enforce_on_create":false}}]}`,
		},
		{
			name: "sends the tag target and tag patterns as they are",
			value: setting.Ruleset{
				Target:       setting.RulesetTargetTag,
				Enforcement:  setting.RulesetEnforcementActive,
				Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"refs/tags/v*"}, Exclude: []string{}}},
				BypassActors: []setting.BypassActor{},
				Rules:        []setting.RulesetRule{setting.DeletionRule()},
			},
			want: `{"target":"tag","enforcement":"active","conditions":{"ref_name":{"include":["refs/tags/v*"],"exclude":[]}},"bypass_actors":[],"rules":[{"type":"deletion"}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(encodeRulesetValueUpdate(mustRulesetName(t, "protect"), tc.value)); got != tc.want {
				t.Errorf("encodeRulesetValueUpdate() = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestEncodeRulesetRule は、ルールの本文が、false のパラメータも省かずに送り、integration_id だけを持つときに送ることを確かめる。
//
//trace:checks INV-001 FR-011
func TestEncodeRulesetRule(t *testing.T) {
	cases := []struct {
		name string
		rule setting.RulesetRule
		want string
	}{
		{
			name: "do_not_enforce_on_create true is sent",
			rule: setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{RequiredStatusChecks: []setting.StatusCheck{}, DoNotEnforceOnCreate: true}),
			want: `{"type":"required_status_checks","parameters":{"required_status_checks":[],"strict_required_status_checks_policy":false,"do_not_enforce_on_create":true}}`,
		},
		{
			name: "nil checks are sent as an empty array",
			rule: setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{StrictRequiredStatusChecksPolicy: true}),
			want: `{"type":"required_status_checks","parameters":{"required_status_checks":[],"strict_required_status_checks_policy":true,"do_not_enforce_on_create":false}}`,
		},
		{
			name: "required_deployments is sent with its environments in the declared order",
			rule: setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"staging", "production"}}),
			want: `{"type":"required_deployments","parameters":{"required_deployment_environments":["staging","production"]}}`,
		},
		{
			name: "code_scanning is sent with its tools and both thresholds in the declared order",
			rule: setting.CodeScanningRule(setting.CodeScanningParameters{CodeScanningTools: []setting.CodeScanningTool{
				{Tool: "ESLint", AlertsThreshold: setting.AlertsThresholdAll, SecurityAlertsThreshold: setting.SecurityAlertsThresholdNone},
				{Tool: "CodeQL", AlertsThreshold: setting.AlertsThresholdErrors, SecurityAlertsThreshold: setting.SecurityAlertsThresholdHighOrHigher},
			}}),
			want: `{"type":"code_scanning","parameters":{"code_scanning_tools":[` +
				`{"tool":"ESLint","alerts_threshold":"all","security_alerts_threshold":"none"},` +
				`{"tool":"CodeQL","alerts_threshold":"errors","security_alerts_threshold":"high_or_higher"}]}}`,
		},
		{
			name: "nil deployment environments are sent as an empty array",
			rule: setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{}),
			want: `{"type":"required_deployments","parameters":{"required_deployment_environments":[]}}`,
		},
		{
			name: "required_signatures is sent with its type only",
			rule: setting.RequiredSignaturesRule(),
			want: `{"type":"required_signatures"}`,
		},
		{
			name: "required_linear_history is sent with its type only",
			rule: setting.RequiredLinearHistoryRule(),
			want: `{"type":"required_linear_history"}`,
		},
		{
			name: "creation is sent with its type only",
			rule: setting.CreationRule(),
			want: `{"type":"creation"}`,
		},
		{
			name: "update is sent with its type only and no update_allows_fetch_and_merge",
			rule: setting.UpdateRule(),
			want: `{"type":"update"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(mustMarshalJSON(encodeRulesetRule(tc.rule))); got != tc.want {
				t.Errorf("encodeRulesetRule() = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestEncodeRulesetCreationPanics は、宣言から作られない値を補って送らず、不変条件の破れとして止めることを確かめる。
func TestEncodeRulesetCreationPanics(t *testing.T) {
	cases := []struct {
		name  string
		value setting.Ruleset
	}{
		{name: "conditions without ref_name panics", value: setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive}},
		{name: "undefined rule type panics", value: setting.Ruleset{
			Target:      setting.RulesetTargetBranch,
			Enforcement: setting.RulesetEnforcementActive,
			Conditions:  setting.RulesetConditions{RefName: &setting.RefNameCondition{}},
			Rules:       []setting.RulesetRule{{}},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("encodeRulesetCreation() did not panic")
				}
			}()
			encodeRulesetCreation(mustRulesetName(t, "protect"), tc.value)
		})
	}
}

//trace:checks INV-001 FR-011 INV-005
func TestUpdate_RulesetCreation(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{name: "201 with a body that meets the read contract succeeds", body: rulesetDetail(t, nil)},
		{name: "201 with a body that has uninterpreted parts succeeds", body: rulesetDetail(t, func(body map[string]any) {
			body["rules"] = []any{map[string]any{"type": "workflows"}}
		})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			var gotMethod, gotPath, gotRawQuery, gotContentType string
			var gotBody []byte
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				gotMethod, gotPath, gotRawQuery, gotContentType = r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Content-Type")
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write(tc.body)
			})
			name, value := mustRulesetName(t, "protect"), interpretedRulesetValue()

			values := []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(name), setting.RulesetValue(value))}
			outcome, err := c.Update(t.Context(), mustReference(t, "owner/repo"), settingdef.RulesetCreationEndpoint(name), values, UpdateDestination{})
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("Update() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
			if gotMethod != http.MethodPost || gotPath != "/repos/owner/repo/rulesets" || gotRawQuery != "" {
				t.Errorf("request = %s %s?%s, want POST /repos/owner/repo/rulesets without a query", gotMethod, gotPath, gotRawQuery)
			}
			if gotContentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", gotContentType)
			}
			if want := string(encodeRulesetCreation(name, value)); string(gotBody) != want {
				t.Errorf("request body = %s, want %s", gotBody, want)
			}
		})
	}
}

// TestUpdate_RulesetCreationOutcome は、作成の応答の分類と、要求を送り直さないこと、GitHub が返した本文を文言に入れないことを確かめる。
//
//trace:checks FR-013 INV-005 QR-001
func TestUpdate_RulesetCreationOutcome(t *testing.T) {
	const bodyMarker = "Name must be unique"
	cases := []struct {
		name        string
		handler     http.HandlerFunc
		wantOutcome UpdateOutcome
		wantErr     error
	}{
		{
			name: "422 is rejected without the response body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"message":"Validation Failed","errors":["` + bodyMarker + `"]}`))
			},
			wantOutcome: UpdateRejected,
			wantErr:     observation.ErrUnprocessable,
		},
		{
			name: "200 is unknown",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(rulesetDetail(t, nil))
			},
			wantOutcome: UpdateUnknown,
			wantErr:     observation.ErrUnexpectedResponse,
		},
		{
			name: "201 with a body missing fields is unknown",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{}`))
			},
			wantOutcome: UpdateUnknown,
			wantErr:     observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				tc.handler(w, r)
			})

			name := mustRulesetName(t, "protect")
			values := []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(name), setting.RulesetValue(interpretedRulesetValue()))}
			outcome, err := c.Update(t.Context(), mustReference(t, "example/project-a"), settingdef.RulesetCreationEndpoint(name), values, UpdateDestination{})

			if outcome != tc.wantOutcome {
				t.Errorf("Update() outcome = %v, want %v", outcome, tc.wantOutcome)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Update() error = %v, want %v", err, tc.wantErr)
			}
			if want := `create ruleset "protect" example/project-a: `; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error = %q, want prefix %q", err, want)
			}
			if strings.Contains(err.Error(), bodyMarker) {
				t.Errorf("error = %q, must not contain the response body", err)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
		})
	}
}

//trace:checks INV-001 FR-011 INV-005
func TestUpdate_RulesetValueUpdate(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{name: "200 with a body that meets the read contract succeeds", body: rulesetDetail(t, nil)},
		{name: "200 with a body that has uninterpreted parts succeeds", body: rulesetDetail(t, func(body map[string]any) {
			body["rules"] = []any{map[string]any{"type": "workflows"}}
		})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			var gotMethod, gotPath, gotRawQuery, gotContentType string
			var gotBody []byte
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				gotMethod, gotPath, gotRawQuery, gotContentType = r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Content-Type")
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(tc.body)
			})
			name, value := mustRulesetName(t, "protect"), interpretedRulesetValue()

			values := []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(name), setting.RulesetValue(value))}
			outcome, err := c.Update(t.Context(), mustReference(t, "owner/repo"), settingdef.RulesetValueUpdateEndpoint(name), values, UpdateDestination{}.WithRulesetID(42))
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("Update() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
			if gotMethod != http.MethodPut || gotPath != "/repos/owner/repo/rulesets/42" || gotRawQuery != "" {
				t.Errorf("request = %s %s?%s, want PUT /repos/owner/repo/rulesets/42 without a query", gotMethod, gotPath, gotRawQuery)
			}
			if gotContentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", gotContentType)
			}
			if want := string(encodeRulesetValueUpdate(name, value)); string(gotBody) != want {
				t.Errorf("request body = %s, want %s", gotBody, want)
			}
		})
	}
}

// TestUpdate_RulesetValueUpdateOutcome は、値の変更の応答の分類と、要求を送り直さないこと、GitHub が返した本文を文言に入れないことを確かめる。
//
//trace:checks FR-013 INV-005 QR-001
func TestUpdate_RulesetValueUpdateOutcome(t *testing.T) {
	const bodyMarker = "Name must be unique"
	cases := []struct {
		name        string
		handler     http.HandlerFunc
		wantOutcome UpdateOutcome
		wantErr     error
	}{
		{
			name: "422 is rejected without the response body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"message":"Validation Failed","errors":["` + bodyMarker + `"]}`))
			},
			wantOutcome: UpdateRejected,
			wantErr:     observation.ErrUnprocessable,
		},
		{
			name: "201 is unknown",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write(rulesetDetail(t, nil))
			},
			wantOutcome: UpdateUnknown,
			wantErr:     observation.ErrUnexpectedResponse,
		},
		{
			name: "200 with a body missing fields is unknown",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{}`))
			},
			wantOutcome: UpdateUnknown,
			wantErr:     observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				tc.handler(w, r)
			})

			name := mustRulesetName(t, "protect")
			values := []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(name), setting.RulesetValue(interpretedRulesetValue()))}
			outcome, err := c.Update(t.Context(), mustReference(t, "example/project-a"), settingdef.RulesetValueUpdateEndpoint(name), values, UpdateDestination{}.WithRulesetID(42))

			if outcome != tc.wantOutcome {
				t.Errorf("Update() outcome = %v, want %v", outcome, tc.wantOutcome)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Update() error = %v, want %v", err, tc.wantErr)
			}
			if want := `update ruleset "protect" example/project-a: `; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error = %q, want prefix %q", err, want)
			}
			if strings.Contains(err.Error(), bodyMarker) {
				t.Errorf("error = %q, must not contain the response body", err)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
		})
	}
}

// TestUpdate_RulesetDeletion は、削除が引数の ID の URL へ、本文も Content-Type もなしで DELETE を一度だけ送ることを確かめる。
//
//trace:checks INV-001 FR-011 INV-005
func TestUpdate_RulesetDeletion(t *testing.T) {
	var received atomic.Int32
	var gotMethod, gotPath, gotRawQuery, gotContentType string
	var gotBody []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		gotMethod, gotPath, gotRawQuery, gotContentType = r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	})

	name := mustRulesetName(t, "legacy")
	values := []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(name), setting.Absent())}
	outcome, err := c.Update(t.Context(), mustReference(t, "owner/repo"), settingdef.RulesetDeletionEndpoint(name), values, UpdateDestination{}.WithRulesetID(42))
	if err != nil || outcome != UpdateSucceeded {
		t.Fatalf("Update() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
	}

	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
	if gotMethod != http.MethodDelete || gotPath != "/repos/owner/repo/rulesets/42" || gotRawQuery != "" {
		t.Errorf("request = %s %s?%s, want DELETE /repos/owner/repo/rulesets/42 without a query", gotMethod, gotPath, gotRawQuery)
	}
	if len(gotBody) != 0 || gotContentType != "" {
		t.Errorf("request body = %q, Content-Type = %q, want neither", gotBody, gotContentType)
	}
}

// TestUpdate_RulesetDeletionOutcome は、削除の応答の分類と、要求を送り直さないことを確かめる。
//
//trace:checks FR-012 FR-013 INV-005
func TestUpdate_RulesetDeletionOutcome(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		wantOutcome UpdateOutcome
		wantErr     error
	}{
		{name: "404 is rejected, not read as already absent", status: http.StatusNotFound, wantOutcome: UpdateRejected, wantErr: observation.ErrNotFound},
		{name: "500 is unknown and not retried", status: http.StatusInternalServerError, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "200 is unknown", status: http.StatusOK, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				received.Add(1)
				w.WriteHeader(tc.status)
			})

			name := mustRulesetName(t, "legacy")
			values := []settingdef.SentValue{settingdef.SendValue(setting.RulesetUnit(name), setting.Absent())}
			outcome, err := c.Update(t.Context(), mustReference(t, "owner/repo"), settingdef.RulesetDeletionEndpoint(name), values, UpdateDestination{}.WithRulesetID(42))

			if outcome != tc.wantOutcome {
				t.Errorf("Update() outcome = %v, want %v", outcome, tc.wantOutcome)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Update() error = %v, want %v", err, tc.wantErr)
			}
			if want := `delete ruleset "legacy" owner/repo: `; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error = %q, want prefix %q", err, want)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
		})
	}
}
