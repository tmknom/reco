package apply

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestApplyPlan_ReviewerSet は、担当者の集合の変更予定を含む変更計画を、承認を一度だけ求めてから実行するつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-011
func TestApplyPlan_ReviewerSet(t *testing.T) {
	approve := func(calls *int) func(context.Context) error {
		return func(context.Context) error {
			*calls++
			return nil
		}
	}
	reviewers := func(ids ...int64) *githubtest.RequiredReviewersBody {
		body := &githubtest.RequiredReviewersBody{}
		for _, id := range ids {
			body.Reviewers = append(body.Reviewers, githubtest.ReviewerBody{Type: "User", ID: id})
		}
		return body
	}

	t.Run("reviewers change is applied with only the reviewers after a single approval", func(t *testing.T) {
		before := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(1)}
		after := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(2)}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(before), okEnvironment(after),
			okRepository(1, false, false), okEnvironments(after))
		var out bytes.Buffer
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, reviewerSetMismatch(t, "production")...))

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		want := []string{
			"GET /repos/owner/repo", "GET /repos/owner/repo/environments", "PUT /repos/owner/repo/environments/production",
			"GET /repos/owner/repo", "GET /repos/owner/repo/environments",
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		wantBody := map[string]any{"reviewers": []any{map[string]any{"type": "User", "id": float64(2)}}}
		if body := server.Requests()[2].Body; !reflect.DeepEqual(body, wantBody) {
			t.Errorf("update request body = %v, want %v", body, wantBody)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	// 作成する Environment の空集合の宣言は作成の期待状態に加わり、担当者の更新要求を送らない
	t.Run("creation with no reviewers declared is applied by the creation alone", func(t *testing.T) {
		preview := githubtest.EnvironmentBody{ID: 8, Name: "preview"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(), okEnvironment(preview),
			okRepository(1, false, false), okEnvironments(preview))
		var out bytes.Buffer
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, noReviewersOfCreation(t, "preview")...))

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		want := []string{
			"GET /repos/owner/repo", "GET /repos/owner/repo/environments", "PUT /repos/owner/repo/environments/preview",
			"GET /repos/owner/repo", "GET /repos/owner/repo/environments",
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})
}

// TestRun_ReviewerSet は、担当者の集合の宣言を、計画の生成から実行と結果の表示までつなぐことを確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-011 FR-013
func TestRun_ReviewerSet(t *testing.T) {
	newConfig := func(source string, out *bytes.Buffer, baseURL *url.URL) Config {
		return Config{
			Token:           staticToken("test-token"),
			Configuration:   configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(source)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:             out,
			PresentationOut: out,
			Approve:         func(context.Context) error { return nil },
			After:           elapsedAtOnce,
			GitHubOptions:   []github.Option{github.WithBaseURL(baseURL)},
		}
	}
	reviewers := func(ids ...int64) *githubtest.RequiredReviewersBody {
		body := &githubtest.RequiredReviewersBody{}
		for _, id := range ids {
			body.Reviewers = append(body.Reviewers, githubtest.ReviewerBody{Type: "User", ID: id})
		}
		return body
	}
	putBodies := func(server *githubtest.Server) []map[string]any {
		var bodies []map[string]any
		for _, r := range server.Requests() {
			if r.Method == http.MethodPut {
				bodies = append(bodies, r.Body)
			}
		}
		return bodies
	}
	reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments"}
	const putProduction = "PUT /repos/owner/repo/environments/production"

	// 先行する方式の PUT が担当者を送らず、後続の担当者の PUT が方式を送らないため、互いの変更を古い値で上書きしない
	t.Run("mode and reviewers of the same environment are sent in two update requests each with only its own key", func(t *testing.T) {
		all := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(1)}
		protected := githubtest.EnvironmentBody{ID: 7, Name: "production", DeploymentBranchPolicy: protectedBranchesBody(), RequiredReviewers: reviewers(1)}
		reviewed := githubtest.EnvironmentBody{ID: 7, Name: "production", DeploymentBranchPolicy: protectedBranchesBody(), RequiredReviewers: reviewers(2)}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(all),
			okRepository(1, false, false), okEnvironments(all), okEnvironment(protected),
			okRepository(1, false, false), okEnvironments(protected),
			okRepository(1, false, false), okEnvironments(protected), okEnvironment(reviewed),
			okRepository(1, false, false), okEnvironments(reviewed))
		var out bytes.Buffer

		err := Run(context.Background(), newConfig(`repositories:
  - name: owner/repo
    environments:
      - name: production
        deployment_branch_policy:
          mode: protected_branches
        reviewers:
          - type: User
            id: 2
`, &out, baseURL))

		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		want := slices.Concat(reads, reads, []string{putProduction}, reads, reads, []string{putProduction}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		wantBodies := []map[string]any{
			{"deployment_branch_policy": map[string]any{"protected_branches": true, "custom_branch_policies": false}},
			{"reviewers": []any{map[string]any{"type": "User", "id": float64(2)}}},
		}
		if bodies := putBodies(server); !reflect.DeepEqual(bodies, wantBodies) {
			t.Errorf("update request bodies = %v, want %v", bodies, wantBodies)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("Out = %q, want the repository completed", out.String())
		}
	})

	// 作成と担当者の設定は別々の論理的な設定変更で、担当者の PUT が拒否されても作成は完了のまま残る
	t.Run("reviewers declared for an absent environment are sent after the creation and their rejection leaves the creation completed", func(t *testing.T) {
		created := githubtest.EnvironmentBody{ID: 9, Name: "production"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(),
			okRepository(1, false, false), okEnvironments(), okEnvironment(created),
			okRepository(1, false, false), okEnvironments(created),
			okRepository(1, false, false), okEnvironments(created), response{status: http.StatusUnprocessableEntity})
		var out bytes.Buffer

		err := Run(context.Background(), newConfig(`repositories:
  - name: owner/repo
    environments:
      - name: production
        reviewers:
          - type: User
            id: 2
`, &out, baseURL))

		if err == nil {
			t.Error("Run() error = nil, want an error")
		}
		if want := slices.Concat(reads, reads, []string{putProduction}, reads, reads, []string{putProduction}); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		wantBodies := []map[string]any{nil, {"reviewers": []any{map[string]any{"type": "User", "id": float64(2)}}}}
		if bodies := putBodies(server); !reflect.DeepEqual(bodies, wantBodies) {
			t.Errorf("update request bodies = %v, want %v", bodies, wantBodies)
		}
		for _, line := range []string{"environments.production: completed", "environments.production.reviewers: failed", "Update request: rejected"} {
			if !strings.Contains(out.String(), line) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), line)
			}
		}
	})

	t.Run("reviewers rejected with 422 are reported as rejected and not checked and stop the following change", func(t *testing.T) {
		production := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(1)}
		staging := githubtest.EnvironmentBody{ID: 8, Name: "staging"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(production, staging),
			okRepository(1, false, false), okEnvironments(production, staging), response{status: http.StatusUnprocessableEntity})
		var out bytes.Buffer

		err := Run(context.Background(), newConfig(`repositories:
  - name: owner/repo
    environments:
      - name: production
        reviewers:
          - type: User
            id: 2
      - name: staging
        deployment_branch_policy:
          mode: protected_branches
`, &out, baseURL))

		if err == nil {
			t.Error("Run() error = nil, want an error")
		}
		if want := slices.Concat(reads, reads, []string{putProduction}); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		for _, line := range []string{"Update request: rejected", "Desired state: not checked", "Stopped: a preceding change did not complete"} {
			if !strings.Contains(out.String(), line) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), line)
			}
		}
	})

	// GitHub は担当者にできない ID を 200 で黙って除くため、更新要求の成功だけで完了にしない
	t.Run("reviewers dropped by GitHub with 200 are reported as not matching", func(t *testing.T) {
		before := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(1)}
		dropped := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(2)}
		responses := []response{
			okRepository(1, false, false), okEnvironments(before),
			okRepository(1, false, false), okEnvironments(before), okEnvironment(dropped),
		}
		// 期待状態と一致しないあいだは観測し直すため、最初の観測と観測し直しの分だけ同じ応答を返す
		for range len(reobservationDelays) + 1 {
			responses = append(responses, okRepository(1, false, false), okEnvironments(dropped))
		}
		baseURL, _ := newSequenceServer(t, responses...)
		var out bytes.Buffer

		err := Run(context.Background(), newConfig(`repositories:
  - name: owner/repo
    environments:
      - name: production
        reviewers:
          - type: User
            id: 2
          - type: User
            id: 3
`, &out, baseURL))

		if err == nil {
			t.Error("Run() error = nil, want an error")
		}
		for _, line := range []string{"Update request: succeeded", "Desired state: does not match"} {
			if !strings.Contains(out.String(), line) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), line)
			}
		}
	})
}

// TestRun_ProtectionSettings は、担当者の集合、自己承認の禁止、デプロイの待機時間、管理者による迂回の宣言を、計画の生成から実行までつなぐことを確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-011
func TestRun_ProtectionSettings(t *testing.T) {
	reviewers := func(preventSelfReview bool, ids ...int64) *githubtest.RequiredReviewersBody {
		body := &githubtest.RequiredReviewersBody{PreventSelfReview: preventSelfReview}
		for _, id := range ids {
			body.Reviewers = append(body.Reviewers, githubtest.ReviewerBody{Type: "User", ID: id})
		}
		return body
	}
	reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments"}
	const putProduction = "PUT /repos/owner/repo/environments/production"

	// 自己承認の禁止は担当者がいない状態では GitHub が拒むため担当者のあとに送り、どの PUT もその設定だけを送る
	t.Run("reviewers, prevent_self_review, wait_timer and can_admins_bypass are sent in four update requests in this order each with only its own key", func(t *testing.T) {
		unprotected := githubtest.EnvironmentBody{ID: 7, Name: "production", CanAdminsBypass: true}
		reviewed := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(false, 1), CanAdminsBypass: true}
		selfReviewPrevented := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(true, 1), CanAdminsBypass: true}
		waiting := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(true, 1), WaitTimer: new(30), CanAdminsBypass: true}
		bypassDenied := githubtest.EnvironmentBody{ID: 7, Name: "production", RequiredReviewers: reviewers(true, 1), WaitTimer: new(30)}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(unprotected),
			okRepository(1, false, false), okEnvironments(unprotected), okEnvironment(reviewed),
			okRepository(1, false, false), okEnvironments(reviewed),
			okRepository(1, false, false), okEnvironments(reviewed), okEnvironment(selfReviewPrevented),
			okRepository(1, false, false), okEnvironments(selfReviewPrevented),
			okRepository(1, false, false), okEnvironments(selfReviewPrevented), okEnvironment(waiting),
			okRepository(1, false, false), okEnvironments(waiting),
			okRepository(1, false, false), okEnvironments(waiting), okEnvironment(bypassDenied),
			okRepository(1, false, false), okEnvironments(bypassDenied))
		var out bytes.Buffer

		err := Run(context.Background(), Config{
			Token: staticToken("test-token"),
			Configuration: configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(`repositories:
  - name: owner/repo
    environments:
      - name: production
        reviewers:
          - type: User
            id: 1
        prevent_self_review: true
        wait_timer: 30
        can_admins_bypass: false
`)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:             &out,
			PresentationOut: &out,
			Approve:         func(context.Context) error { return nil },
			After:           elapsedAtOnce,
			GitHubOptions:   []github.Option{github.WithBaseURL(baseURL)},
		})

		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		change := slices.Concat(reads, []string{putProduction}, reads)
		if want := slices.Concat(reads, change, change, change, change); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		var bodies []map[string]any
		for _, r := range server.Requests() {
			if r.Method == http.MethodPut {
				bodies = append(bodies, r.Body)
			}
		}
		wantBodies := []map[string]any{
			{"reviewers": []any{map[string]any{"type": "User", "id": float64(1)}}},
			{"prevent_self_review": true},
			{"wait_timer": float64(30)},
			{"can_admins_bypass": false},
		}
		if !reflect.DeepEqual(bodies, wantBodies) {
			t.Errorf("update request bodies = %v, want %v", bodies, wantBodies)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("Out = %q, want the repository completed", out.String())
		}
	})

	// can_admins_bypass は公式の REST API のドキュメントにないフィールドで、GitHub が無視するようになっても 200 だけで完了にしない
	t.Run("can_admins_bypass accepted with 200 but unchanged after the update fails as a desired state mismatch", func(t *testing.T) {
		allowed := githubtest.EnvironmentBody{ID: 7, Name: "production", CanAdminsBypass: true}
		responses := []response{
			okRepository(1, false, false), okEnvironments(allowed),
			okRepository(1, false, false), okEnvironments(allowed), okEnvironment(allowed),
		}
		// 期待状態と一致しないあいだは観測し直すため、最初の観測と観測し直しの分だけ同じ応答を返す
		for range len(reobservationDelays) + 1 {
			responses = append(responses, okRepository(1, false, false), okEnvironments(allowed))
		}
		baseURL, _ := newSequenceServer(t, responses...)
		var out bytes.Buffer

		err := Run(context.Background(), Config{
			Token: staticToken("test-token"),
			Configuration: configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(`repositories:
  - name: owner/repo
    environments:
      - name: production
        can_admins_bypass: false
`)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:             &out,
			PresentationOut: &out,
			Approve:         func(context.Context) error { return nil },
			After:           elapsedAtOnce,
			GitHubOptions:   []github.Option{github.WithBaseURL(baseURL)},
		})

		if err == nil {
			t.Error("Run() error = nil, want an error")
		}
		for _, line := range []string{"Update request: succeeded", "Desired state: does not match"} {
			if !strings.Contains(out.String(), line) {
				t.Errorf("Out = %q, want it to contain %q", out.String(), line)
			}
		}
	})
}

// reviewerSetMismatch は、存在する Environment name の一致した存在の計画と、その担当者の集合を User 1 から User 2 に変える適用可能な変更予定。
func reviewerSetMismatch(t *testing.T, name string) []changeplan.SettingPlan {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	return []changeplan.SettingPlan{
		{
			Unit: setting.EnvironmentUnit(environment), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
			EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(7), Judgment: changeplan.MatchJudgment(),
		},
		{
			Unit:     setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, environment),
			Observed: observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))),
			Desired:  setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}})), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
	}
}

// noReviewersOfCreation は、存在しない Environment name の作成の計画と、担当者がいないことを宣言した比較不能で適用可能な変更予定。
func noReviewersOfCreation(t *testing.T, name string) []changeplan.SettingPlan {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	return []changeplan.SettingPlan{
		{
			Unit: setting.EnvironmentUnit(environment), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
		{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, environment), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
			Desired: setting.ReviewerSetValue(setting.ReviewerSetOf(nil)), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
		},
	}
}
