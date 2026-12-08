package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks INV-002 INV-003 INV-005 FR-008 FR-009 FR-013
func TestApplyPlan(t *testing.T) {
	approve := func(calls *int) func(context.Context) error {
		return func(context.Context) error {
			*calls++
			return nil
		}
	}

	match := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: changeplan.MatchJudgment()}

	t.Run("no change in any repository does not ask for approval or send a request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0
		p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{
			newRepositoryPlanOf(t, "owner/first", 1, match), newRepositoryPlanOf(t, "owner/second", 2, match),
		}}

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), p)

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		if want := "No changes.\nRepositories checked: 2\n"; out.String() != want {
			t.Errorf("got Out %q, want %q", out.String(), want)
		}
		if calls != 0 || len(server.Methods()) != 0 {
			t.Errorf("approve calls = %d, requests = %v, want none", calls, server.Methods())
		}
	})

	// 先頭を変更不要にし、先頭の対象リポジトリだけで変更の有無を判定する実装を失敗させる
	t.Run("change plan of three repositories is approved once and applied in the declared order", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(2, false, false), okRepository(2, true, false), okRepository(2, true, false),
			okRepository(3, false, false), okRepository(3, true, false), okRepository(3, true, false))
		var out bytes.Buffer
		var shown string
		calls := 0
		cfg := Config{Configuration: configuration.File{Path: "./reco.yaml"}, Out: &out, PresentationOut: &out, Approve: func(context.Context) error {
			calls++
			shown = out.String()
			return nil
		}, After: elapsedAtOnce}
		p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{
			newRepositoryPlanOf(t, "owner/first", 1, match),
			newRepositoryPlanOf(t, "owner/second", 2, allowAutoMergeMismatch()),
			newRepositoryPlanOf(t, "owner/third", 3, allowAutoMergeMismatch()),
		}}

		err := applyPlan(context.Background(), cfg, newClient(baseURL), p)

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		if calls != 1 {
			t.Errorf("approve calls = %d, want 1", calls)
		}
		wantShown := "Configuration: ./reco.yaml\n\n" +
			"Repository: owner/second\n  general.allow_auto_merge: false -> true\n\n" +
			"Repository: owner/third\n  general.allow_auto_merge: false -> true\n\n" +
			"Plan: 2 repositories to update, 2 changes\nRepositories checked: 3\n\n"
		if shown != wantShown {
			t.Errorf("Out at approval = %q, want %q", shown, wantShown)
		}
		wantRequests := []string{
			"GET /repos/owner/second", "PATCH /repos/owner/second", "GET /repos/owner/second",
			"GET /repos/owner/third", "PATCH /repos/owner/third", "GET /repos/owner/third",
		}
		if !slices.Equal(server.RequestLines(), wantRequests) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), wantRequests)
		}
		wantReport := "Applying changes...\n  owner/first: no change needed\n  owner/second: completed\n  owner/third: completed\n\nApply complete.\nRepositories completed: 2\n"
		if got := strings.TrimPrefix(out.String(), shown); got != wantReport {
			t.Errorf("Out after approval = %q, want %q", got, wantReport)
		}
	})

	t.Run("failure in the first repository returns its cause and reports the second not attempted", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), response{status: http.StatusForbidden, body: `{"message": "Forbidden"}`})
		var out bytes.Buffer
		calls := 0
		p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{
			newRepositoryPlanOf(t, "owner/first", 1, allowAutoMergeMismatch()),
			newRepositoryPlanOf(t, "owner/second", 2, allowAutoMergeMismatch()),
		}}

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), p)

		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("applyPlan() error = %v, want %v", err, observation.ErrForbidden)
		}
		if want := []string{"GET /repos/owner/first", "PATCH /repos/owner/first"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if !strings.Contains(out.String(), "owner/second: not attempted") || strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("got Out %q, want the second not attempted without Apply complete.", out.String())
		}
	})

	t.Run("change plan without a repository plan panics before asking for approval", func(t *testing.T) {
		calls := 0
		defer func() {
			if recover() == nil {
				t.Error("applyPlan() did not panic")
			}
			if calls != 0 {
				t.Errorf("approve calls = %d, want none", calls)
			}
		}()
		_ = applyPlan(context.Background(), Config{Out: &bytes.Buffer{}, PresentationOut: &bytes.Buffer{}, Approve: approve(&calls)}, nil, changeplan.Plan{})
	})

	t.Run("not-applicable changes in two repositories are all reported with the change plan without approval or requests", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0
		cfg := Config{Configuration: configuration.File{Path: "./reco.yaml"}, Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}
		p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{
			newRepositoryPlanOf(t, "owner/first", 1, shaPinningRequiredNotApplicable()),
			newRepositoryPlanOf(t, "owner/second", 2, shaPinningRequiredNotApplicable()),
		}}

		err := applyPlan(context.Background(), cfg, newClient(baseURL), p)

		// 報告の文言と全件の列挙は changeplan と changeplanview が持つため、apply は表示を書くことと no changes made を足すことだけを確かめる
		_, notApplicable := p.ChangesToApprove()
		if wantErr := notApplicable.Error() + "; no changes made"; err == nil || err.Error() != wantErr {
			t.Errorf("applyPlan() error = %v, want %q", err, wantErr)
		}
		if wantOut := changeplanview.Text("./reco.yaml", p); out.String() != wantOut {
			t.Errorf("got Out %q, want %q", out.String(), wantOut)
		}
		if calls != 0 || len(server.Methods()) != 0 {
			t.Errorf("approve calls = %d, requests = %v, want none", calls, server.Methods())
		}
	})

	t.Run("applicable first repository is not updated when the second has a not-applicable change", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0
		p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{
			newRepositoryPlanOf(t, "owner/first", 1, allowAutoMergeMismatch()),
			newRepositoryPlanOf(t, "owner/second", 2, shaPinningRequiredNotApplicable()),
		}}

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), p)

		_, notApplicable := p.ChangesToApprove()
		if wantErr := notApplicable.Error() + "; no changes made"; err == nil || err.Error() != wantErr {
			t.Errorf("applyPlan() error = %v, want %q", err, wantErr)
		}
		if calls != 0 || len(server.Methods()) != 0 {
			t.Errorf("approve calls = %d, requests = %v, want none", calls, server.Methods())
		}
	})

	t.Run("not-comparable policy and its side effect are shown before approval and declining sends no request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		var shown string
		cfg := Config{Out: &out, PresentationOut: &out, Approve: func(context.Context) error {
			shown = out.String()
			return &NotApprovedError{Reason: approval.Declined, Err: errors.New("declined")}
		}}

		if err := applyPlan(context.Background(), cfg, newClient(baseURL), newPlan(t, enableActionsNotComparable())); err == nil {
			t.Error("applyPlan() error = nil, want an error")
		}
		for _, want := range []string{"(GitHub Actions disabled) -> ", "Side effect:"} {
			if !strings.Contains(shown, want) {
				t.Errorf("Out at approval = %q, want it to contain %q", shown, want)
			}
		}
		if len(server.Methods()) != 0 {
			t.Errorf("requests = %v, want none", server.Methods())
		}
	})

	t.Run("two changes are shown before approval and both are applied with the interval between update requests", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
			okRepository(1, false, true), okRepository(1, true, true), okRepository(1, true, true))
		var out bytes.Buffer
		var shown string
		delays := &delayRecorder{}
		cfg := Config{Out: &out, PresentationOut: &out, Approve: func(context.Context) error {
			shown = out.String()
			return nil
		}, After: delays.after}

		err := applyPlan(context.Background(), cfg, newClient(baseURL), newPlan(t, deleteBranchOnMergeMismatch(), allowAutoMergeMismatch()))

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		for _, want := range []string{"general.delete_branch_on_merge: false -> true", "general.allow_auto_merge: false -> true"} {
			if !strings.Contains(shown, want) {
				t.Errorf("Out at approval = %q, want it to contain %q", shown, want)
			}
		}
		if want := []string{"GET", "PATCH", "GET", "GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if want := []time.Duration{time.Second}; !slices.Equal(delays.delays, want) {
			t.Errorf("delays = %v, want %v", delays.delays, want)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want it to contain %q", out.String(), "owner/repo: completed")
		}
	})

	t.Run("failed second change returns an error without reporting the repository completed", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t,
			okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
			okRepository(1, false, true), okRepository(1, true, true), response{status: http.StatusInternalServerError})
		var out bytes.Buffer
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, deleteBranchOnMergeMismatch(), allowAutoMergeMismatch()))

		if err == nil {
			t.Error("applyPlan() error = nil, want an error")
		}
		if strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want no repository completed line", out.String())
		}
	})

	t.Run("declined approval returns the not approved error without a request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		errDeclined := errors.New("declined")
		cfg := Config{Out: &out, PresentationOut: &out, Approve: func(context.Context) error { return &NotApprovedError{Reason: approval.Declined, Err: errDeclined} }}

		err := applyPlan(context.Background(), cfg, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, errDeclined) {
			t.Fatalf("applyPlan() error = %v, want %v", err, errDeclined)
		}
		for _, want := range []string{"apply cancelled", "no changes made"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("applyPlan() error = %q, want it to contain %q", err, want)
			}
		}
		if len(server.Methods()) != 0 {
			t.Errorf("requests = %v, want none", server.Methods())
		}
		if strings.Contains(out.String(), "Applying") {
			t.Errorf("got Out %q, want no Applying line", out.String())
		}
	})

	t.Run("change plan is shown on PresentationOut and the change result is written to Out", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		var out, presentation bytes.Buffer
		p := newPlan(t, allowAutoMergeMismatch())

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &presentation, Approve: approve(new(int)), After: elapsedAtOnce}, newClient(baseURL), p)

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		if want := changeplanview.Text("", p) + "\n"; presentation.String() != want {
			t.Errorf("got presentation %q, want only the change plan %q", presentation.String(), want)
		}
		if !strings.HasPrefix(out.String(), "Applying changes...\n") || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want the applying line and the change result", out.String())
		}
	})

	t.Run("approved change is applied and reported as complete", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		var out bytes.Buffer
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		if want := []string{"GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		for _, want := range []string{"Applying changes...\n", "owner/repo: completed", "Apply complete."} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("got Out %q, want it to contain %q", out.String(), want)
			}
		}
	})

	t.Run("unknown update outcome fails after a single update request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false),
			response{status: http.StatusTemporaryRedirect, location: "https://example.com/"},
			okRepository(1, true, false))
		var out bytes.Buffer
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, observation.ErrRedirect) {
			t.Errorf("applyPlan() error = %v, want %v", err, observation.ErrRedirect)
		}
		if want := []string{"GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if strings.Contains(out.String(), ": completed") {
			t.Errorf("got Out %q, want no completed line", out.String())
		}
	})

	t.Run("changed repository ID is reported as not attempted without an update request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(2, false, false))
		var out bytes.Buffer
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &out, PresentationOut: &out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if err == nil {
			t.Error("applyPlan() error = nil, want an error")
		}
		if want := []string{"GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if !strings.Contains(out.String(), "not attempted") {
			t.Errorf("got Out %q, want it to contain %q", out.String(), "not attempted")
		}
	})

	t.Run("change plan write failure skips approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		calls := 0

		err := applyPlan(context.Background(), Config{Out: &bytes.Buffer{}, PresentationOut: failingWriter{}, Approve: approve(&calls)}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, errWrite) {
			t.Errorf("applyPlan() error = %v, want %v", err, errWrite)
		}
		if calls != 0 || len(server.Methods()) != 0 {
			t.Errorf("approve calls = %d, requests = %v, want none", calls, server.Methods())
		}
	})

	t.Run("applying line write failure skips the update and says no update was started", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		calls := 0
		out := &failAfterWriter{n: 1}

		err := applyPlan(context.Background(), Config{Out: out, PresentationOut: out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, errWrite) || !strings.Contains(err.Error(), "no update was started") {
			t.Errorf("applyPlan() error = %v, want %v saying that no update was started", err, errWrite)
		}
		if len(server.Methods()) != 0 {
			t.Errorf("requests = %v, want none", server.Methods())
		}
	})

	t.Run("change report write failure is returned after the update and says updates were started", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		calls := 0
		out := &failAfterWriter{n: 2}

		err := applyPlan(context.Background(), Config{Out: out, PresentationOut: out, Approve: approve(&calls), After: elapsedAtOnce}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, errWrite) || !strings.Contains(err.Error(), "updates were started") {
			t.Errorf("applyPlan() error = %v, want %v saying that updates were started", err, errWrite)
		}
		if want := []string{"GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
	})
}

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../docs/spec/json-output.schema.json"

// TestApplyPlanJSON は、JSON モードの流れのつなぎ目を確かめる。変更計画を PresentationOut に提示してから承認を求め、
// Out には機械可読な結果を一度だけ書き、承認が成立する前に結果を作れなければ Out に何も書かない。
// 承認のあとは、完了しなかった論理的な設定変更があっても結果を書き、default と同じ error を返す。
//
//trace:checks FR-013 FR-014 INV-003 INV-005 QR-002
func TestApplyPlanJSON(t *testing.T) {
	strict := jsonoutputtest.Strict(t, schemaPath, nil)
	// decodeResult は、Out が一つの JSON オブジェクトで、厳しい読み方のスキーマに適合することを確かめ、読み戻した値を返す。
	decodeResult := func(t *testing.T, out *bytes.Buffer) map[string]any {
		t.Helper()
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("got Out %q, want one JSON object: %v", out.String(), err)
		}
		if err := strict.Validate(any(got)); err != nil {
			t.Errorf("the result does not conform to the schema: %v", err)
		}
		return got
	}
	match := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: changeplan.MatchJudgment()}

	t.Run("presentation failure writes nothing to Out and sends no request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0
		cfg := Config{Out: &out, PresentationOut: failingWriter{}, Approve: countApprovals(&calls)}

		err := applyPlanJSON(context.Background(), cfg, "automatic", newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if _, ok := errors.AsType[*PresentationError](err); !ok {
			t.Errorf("applyPlanJSON() error = %v, want a *PresentationError", err)
		}
		if out.Len() != 0 || calls != 0 || len(server.Methods()) != 0 {
			t.Errorf("Out = %q, approve calls = %d, requests = %v, want none", out.String(), calls, server.Methods())
		}
	})

	t.Run("no change needed shows the change plan on PresentationOut and writes succeeded to Out", func(t *testing.T) {
		var out, presentation bytes.Buffer
		p := newPlan(t, match)

		err := applyPlanJSON(context.Background(), Config{Out: &out, PresentationOut: &presentation}, "interactive", nil, p)

		if err != nil {
			t.Fatalf("applyPlanJSON() error = %v", err)
		}
		if want := changeplanview.Text("", p); presentation.String() != want {
			t.Errorf("got presentation %q, want %q", presentation.String(), want)
		}
		got := decodeResult(t, &out)
		if got["status"] != "succeeded" || !reflect.DeepEqual(got["approval"], map[string]any{"method": "interactive", "result": "not_requested"}) {
			t.Errorf("got status %v approval %v, want succeeded and not_requested", got["status"], got["approval"])
		}
	})

	t.Run("not-applicable change writes the whole change plan as not_applicable and returns the not-applicable error", func(t *testing.T) {
		var out bytes.Buffer
		p := newPlan(t, allowAutoMergeMismatch(), shaPinningRequiredNotApplicable())

		err := applyPlanJSON(context.Background(), Config{Out: &out, PresentationOut: &bytes.Buffer{}}, "automatic", nil, p)

		if !errors.Is(err, changeplan.ErrNotApplicable) {
			t.Errorf("applyPlanJSON() error = %v, want %v", err, changeplan.ErrNotApplicable)
		}
		got := decodeResult(t, &out)
		if want := jsonValue(t, changeplanview.RepositoryPlans(p)); got["status"] != "not_applicable" || !reflect.DeepEqual(got["repositories"], want) {
			t.Errorf("got status %v repositories %v, want not_applicable with %v", got["status"], got["repositories"], want)
		}
	})

	t.Run("not approved writes the approval without change results and returns its error without a request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		errNoTerminal := errors.New("no terminal")
		cfg := Config{Out: &out, PresentationOut: &bytes.Buffer{}, Approve: func(context.Context) error {
			return &NotApprovedError{Reason: approval.TerminalUnavailable, Err: errNoTerminal}
		}}

		err := applyPlanJSON(context.Background(), cfg, "interactive", newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, errNoTerminal) {
			t.Errorf("applyPlanJSON() error = %v, want %v", err, errNoTerminal)
		}
		got := decodeResult(t, &out)
		wantApproval := map[string]any{"method": "interactive", "result": "not_approved", "reason": "terminal_unavailable"}
		if got["status"] != "not_approved" || !reflect.DeepEqual(got["approval"], wantApproval) {
			t.Errorf("got status %v approval %v, want not_approved %v", got["status"], got["approval"], wantApproval)
		}
		if len(server.Methods()) != 0 {
			t.Errorf("requests = %v, want none", server.Methods())
		}
	})

	t.Run("approved change is shown before the approval, sends the same requests as default, and writes only the result to Out", func(t *testing.T) {
		responses := []response{okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false)}
		baseURL, server := newSequenceServer(t, responses...)
		var out, presentation bytes.Buffer
		var shown string
		cfg := Config{Out: &out, PresentationOut: &presentation, After: elapsedAtOnce, Approve: func(context.Context) error {
			shown = presentation.String()
			return nil
		}}
		p := newPlan(t, allowAutoMergeMismatch())

		err := applyPlanJSON(context.Background(), cfg, "automatic", newClient(baseURL), p)

		if err != nil {
			t.Fatalf("applyPlanJSON() error = %v", err)
		}
		if want := changeplanview.Text("", p) + "\n"; shown != want {
			t.Errorf("presentation at approval = %q, want %q", shown, want)
		}
		defaultURL, defaultServer := newSequenceServer(t, responses...)
		if err := applyPlan(context.Background(), Config{Out: &bytes.Buffer{}, PresentationOut: &bytes.Buffer{}, Approve: countApprovals(new(int)), After: elapsedAtOnce}, newClient(defaultURL), p); err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		if !slices.Equal(server.RequestLines(), defaultServer.RequestLines()) {
			t.Errorf("requests = %v, want the same as default %v", server.RequestLines(), defaultServer.RequestLines())
		}
		got := decodeResult(t, &out)
		repositories, _ := got["repositories"].([]any)
		if got["status"] != "succeeded" || len(repositories) != 1 || repositories[0].(map[string]any)["result"] != "completed" {
			t.Errorf("got status %v repositories %v, want succeeded with the repository completed", got["status"], got["repositories"])
		}
	})

	t.Run("change not completed writes not_completed and returns the same error as default", func(t *testing.T) {
		responses := []response{okRepository(1, false, false), {status: http.StatusForbidden, body: `{"message": "Forbidden"}`}}
		baseURL, _ := newSequenceServer(t, responses...)
		var out bytes.Buffer
		p := newPlan(t, allowAutoMergeMismatch())

		err := applyPlanJSON(context.Background(), Config{Out: &out, PresentationOut: &bytes.Buffer{}, Approve: countApprovals(new(int)), After: elapsedAtOnce}, "automatic", newClient(baseURL), p)

		defaultURL, _ := newSequenceServer(t, responses...)
		defaultErr := applyPlan(context.Background(), Config{Out: &bytes.Buffer{}, PresentationOut: &bytes.Buffer{}, Approve: countApprovals(new(int)), After: elapsedAtOnce}, newClient(defaultURL), p)
		if err == nil || defaultErr == nil || err.Error() != defaultErr.Error() {
			t.Errorf("applyPlanJSON() error = %v, want the same as default %v", err, defaultErr)
		}
		got := decodeResult(t, &out)
		if got["status"] != "not_completed" {
			t.Errorf("got status %v, want not_completed", got["status"])
		}
	})

	t.Run("write failure after an update says that updates were started", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))

		err := applyPlanJSON(context.Background(), Config{Out: failingWriter{}, PresentationOut: &bytes.Buffer{}, Approve: countApprovals(new(int)), After: elapsedAtOnce}, "automatic", newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if !errors.Is(err, errWrite) || !strings.Contains(err.Error(), "updates were started") {
			t.Errorf("applyPlanJSON() error = %v, want %v saying that updates were started", err, errWrite)
		}
	})

	t.Run("write failure before the approval says that no update was started", func(t *testing.T) {
		err := applyPlanJSON(context.Background(), Config{Out: failingWriter{}, PresentationOut: &bytes.Buffer{}}, "automatic", nil, newPlan(t, match))

		if !errors.Is(err, errWrite) || !strings.Contains(err.Error(), "no update was started") {
			t.Errorf("applyPlanJSON() error = %v, want %v saying that no update was started", err, errWrite)
		}
	})
}

// TestRunJSON は、入口が承認方法の語を GitHub への要求より前に導き、変更計画を作れなければ Out に何も書かないことを確かめる。
//
//trace:checks FR-014
func TestRunJSON(t *testing.T) {
	const source = "repositories:\n  - name: owner/repo\n    general:\n      allow_auto_merge: true\n"
	newJSONConfig := func(baseURL *url.URL, out *bytes.Buffer, method approval.Method, files fstest.MapFS) Config {
		return Config{
			Token: staticToken("test-token"), Configuration: configuration.File{Dir: files, Name: "reco.yaml", Path: "./reco.yaml"},
			Out: out, PresentationOut: &bytes.Buffer{}, ApprovalMethod: method, Approve: countApprovals(new(int)), After: elapsedAtOnce,
			GitHubOptions: []github.Option{github.WithBaseURL(baseURL)},
		}
	}

	t.Run("undefined approval method panics before any request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		defer func() {
			if recover() == nil {
				t.Error("RunJSON() did not panic")
			}
			if len(server.Methods()) != 0 {
				t.Errorf("requests = %v, want none", server.Methods())
			}
		}()
		_ = RunJSON(context.Background(), newJSONConfig(baseURL, &bytes.Buffer{}, 0, fstest.MapFS{"reco.yaml": {Data: []byte(source)}}))
	})

	t.Run("generation failure writes nothing to Out", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t)
		var out bytes.Buffer

		err := RunJSON(context.Background(), newJSONConfig(baseURL, &out, approval.Automatic, fstest.MapFS{}))

		if err == nil || out.Len() != 0 {
			t.Errorf("RunJSON() error = %v, Out = %q, want an error and nothing written", err, out.String())
		}
	})

	t.Run("approval method is written as chosen", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, true, false))
		var out bytes.Buffer

		if err := RunJSON(context.Background(), newJSONConfig(baseURL, &out, approval.Automatic, fstest.MapFS{"reco.yaml": {Data: []byte(source)}})); err != nil {
			t.Fatalf("RunJSON() error = %v", err)
		}
		if !strings.Contains(out.String(), `"method": "automatic"`) {
			t.Errorf("got Out %q, want the automatic approval method", out.String())
		}
	})
}

const configSource = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
`

// workflowConfigSource は、allow_auto_merge と default_workflow_permissions を宣言する。
const workflowConfigSource = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
    actions:
      workflow_permissions:
        default_workflow_permissions: read
`

var errToken = errors.New("no token")

//trace:checks INV-001 INV-002 INV-004 INV-005 FR-008 FR-011
func TestRun(t *testing.T) {
	newConfig := func(files fstest.MapFS, out *bytes.Buffer, baseURL *url.URL, calls *int) Config {
		return Config{
			Token:           staticToken("test-token"),
			Configuration:   configuration.File{Dir: files, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:             out,
			PresentationOut: out,
			Approve: func(context.Context) error {
				*calls++
				return nil
			},
			After:         elapsedAtOnce,
			GitHubOptions: []github.Option{github.WithBaseURL(baseURL)},
		}
	}

	t.Run("general and workflow permissions mismatches are applied after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okWorkflowPermissions("write", false),
			okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false),
			okRepository(1, true, false), okWorkflowPermissions("write", false), response{status: http.StatusNoContent},
			okRepository(1, true, false), okWorkflowPermissions("read", false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(workflowConfigSource)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if calls != 1 {
			t.Errorf("approve calls = %d, want 1", calls)
		}
		// actions.permissions を宣言しないため、Actions permissions には観測の要求も送らない
		want := []string{
			"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/workflow",
			"GET /repos/owner/repo", "PATCH /repos/owner/repo", "GET /repos/owner/repo",
			"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/workflow", "PUT /repos/owner/repo/actions/permissions/workflow",
			"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/workflow",
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if !strings.Contains(out.String(), "actions.workflow_permissions.default_workflow_permissions: write -> read") ||
			!strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want the workflow permissions change and the repository completed", out.String())
		}
	})

	// GitHub は空文字列で未設定にした説明を null で返す。観測はどちらも未設定の空文字列にするため、期待状態と一致する
	t.Run("description declared empty is applied by sending the empty string and completes when GitHub returns null", func(t *testing.T) {
		described := okRepositoryBody(githubtest.RepositoryBody{ID: 1, Description: "old", Homepage: "https://example.com/"})
		unset := okRepositoryBody(githubtest.RepositoryBody{ID: 1, Homepage: "https://example.com/"})
		baseURL, server := newSequenceServer(t, described, described, unset, unset)
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    general:\n      description: \"\"\n      homepage: https://example.com/\n")}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v\n%s", err, out.String())
		}
		if want := []string{"GET /repos/owner/repo", "GET /repos/owner/repo", "PATCH /repos/owner/repo", "GET /repos/owner/repo"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want the repository completed", out.String())
		}
	})

	t.Run("matching workflow permissions leave only the general change to apply", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okWorkflowPermissions("read", false),
			okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(workflowConfigSource)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if want := []string{"GET", "GET", "GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want the repository completed", out.String())
		}
	})

	// 計画時の観測値を関係する現在値とし、更新直前と更新後の観測が Actions access の領域を読むことを確かめる
	t.Run("access_level of a private repository is applied after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okPrivateRepository(1), okActionsAccess("none"),
			okPrivateRepository(1), okActionsAccess("none"), response{status: http.StatusNoContent},
			okPrivateRepository(1), okActionsAccess("user"))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    actions:\n      access:\n        access_level: user\n")}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/access"}
		want := slices.Concat(reads, reads, []string{"PUT /repos/owner/repo/actions/permissions/access"}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "actions.access.access_level: none -> user") || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval, the access level change, and the repository completed", calls, out.String())
		}
	})

	// 計画時の観測値を関係する現在値とし、更新直前と更新後の観測が Fork Pull Request ワークフローの承認の領域を読むことを確かめる
	t.Run("approval_policy of a public repository is applied after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okForkPullRequestApproval("first_time_contributors"),
			okRepository(1, false, false), okForkPullRequestApproval("first_time_contributors"), response{status: http.StatusNoContent},
			okRepository(1, false, false), okForkPullRequestApproval("all_external_contributors"))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    actions:\n      fork_pr_contributor_approval:\n        approval_policy: all_external_contributors\n")}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval"}
		want := slices.Concat(reads, reads, []string{"PUT /repos/owner/repo/actions/permissions/fork-pr-contributor-approval"}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "actions.fork_pr_contributor_approval.approval_policy: first_time_contributors -> all_external_contributors") || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval, the approval policy change, and the repository completed", calls, out.String())
		}
	})

	// 変更予定の注記を添える実行条件の変更も、承認を一度求めて実行し、観測が承認ポリシーの領域を読まないことを確かめる
	t.Run("fork_pr_workflows_private_repos of a private repository is applied after a single approval", func(t *testing.T) {
		declared := githubtest.PrivateForkPullRequestWorkflowsBody{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: true}
		baseURL, server := newSequenceServer(t,
			okPrivateRepository(1), okPrivateForkPullRequestWorkflows(githubtest.PrivateForkPullRequestWorkflowsBody{}),
			okPrivateRepository(1), okPrivateForkPullRequestWorkflows(githubtest.PrivateForkPullRequestWorkflowsBody{}), noContent(),
			okPrivateRepository(1), okPrivateForkPullRequestWorkflows(declared))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    actions:\n      fork_pr_workflows_private_repos:\n" +
			"        run_workflows_from_fork_pull_requests: true\n        send_write_tokens_to_workflows: false\n" +
			"        send_secrets_and_variables: true\n        require_approval_for_fork_pr_workflows: true\n")}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos"}
		want := slices.Concat(reads, reads, []string{"PUT /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos"}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "actions.fork_pr_workflows_private_repos:") || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval, the execution conditions change, and the repository completed", calls, out.String())
		}
	})

	const (
		getRepository         = "GET /repos/owner/repo"
		getActionsPermissions = "GET /repos/owner/repo/actions/permissions"
		getSelectedActions    = "GET /repos/owner/repo/actions/permissions/selected-actions"
		putActionsPermissions = "PUT /repos/owner/repo/actions/permissions"
	)

	// 計画時の観測から導いた変更前提の基準が、更新直前の同じ観測で成立することを確かめる
	t.Run("selected to all is applied after showing the side effect and a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false, "a/*"), okDefaultSetup("not-configured"),
			okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false, "a/*"),
			response{status: http.StatusNoContent},
			okRepository(1, false, false), okAllowedActions("all", false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(actionsPermissionsConfigSource("all"))}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{getRepository, getActionsPermissions, getSelectedActions}
		want := slices.Concat(reads, []string{getCodeScanningDefaultSetup}, reads, []string{putActionsPermissions, getRepository, getActionsPermissions})
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "Side effect:") || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval, the side effect, and the repository completed", calls, out.String())
		}
	})

	t.Run("policy of disabled actions is not reported as no changes and is applied after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okActionsDisabled(), okDefaultSetup("not-configured"),
			okRepository(1, false, false), okActionsDisabled(),
			response{status: http.StatusNoContent},
			okRepository(1, false, false), okAllowedActions("local_only", false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(actionsPermissionsConfigSource("local_only"))}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		want := []string{
			getRepository, getActionsPermissions, getCodeScanningDefaultSetup, getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions,
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	// 計画時に未構成だった Default setup は、副作用を示さなかった設定として、更新直前の観測で未構成のままであることを確かめる
	t.Run("disabling actions is applied in a single update after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okAllowedActions("all", true), okDefaultSetup("not-configured"),
			okRepository(1, false, false), okAllowedActions("all", true), okDefaultSetup("not-configured"),
			response{status: http.StatusNoContent},
			okRepository(1, false, false), okActionsDisabled(), okDefaultSetup("not-configured"))
		var out bytes.Buffer
		calls := 0
		source := "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        enabled: false\n"
		files := fstest.MapFS{"reco.yaml": {Data: []byte(source)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{getRepository, getActionsPermissions, getCodeScanningDefaultSetup}
		want := slices.Concat(reads, reads, []string{putActionsPermissions}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	// sha_pinning_required の変更は、先行する論理的な設定変更とは別の更新要求で、更新要求の間隔を置いてから送ることを、計画の生成から確かめる
	shaPinningCases := []struct {
		name       string
		source     string
		responses  []response
		wantBodies []map[string]any
		wantOut    string
	}{
		{
			name:   "disabled actions declaring enabled true and sha_pinning_required true is enabled and then updated",
			source: "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        enabled: true\n        sha_pinning_required: true\n",
			responses: []response{
				okRepository(1, false, false), okActionsDisabled(), okDefaultSetup("not-configured"),
				okRepository(1, false, false), okActionsDisabled(), {status: http.StatusNoContent}, okRepository(1, false, false), okAllowedActions("all", false),
				okRepository(1, false, false), okAllowedActions("all", false), {status: http.StatusNoContent}, okRepository(1, false, false), okAllowedActions("all", true),
			},
			wantBodies: []map[string]any{nil, nil, nil, nil, nil, {"enabled": true}, nil, nil, nil, nil, {"enabled": true, "sha_pinning_required": true}, nil, nil},
			wantOut:    "Resumed settings: GitHub Actions resumes with allowed_actions and selected_actions kept",
		},
		{
			name:   "policy and sha_pinning_required changes are applied in two update requests",
			source: "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        allowed_actions: local_only\n        sha_pinning_required: true\n",
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), okDefaultSetup("not-configured"),
				okRepository(1, false, false), okAllowedActions("all", false), {status: http.StatusNoContent}, okRepository(1, false, false), okAllowedActions("local_only", false),
				okRepository(1, false, false), okAllowedActions("local_only", false), {status: http.StatusNoContent}, okRepository(1, false, false), okAllowedActions("local_only", true),
			},
			wantBodies: []map[string]any{nil, nil, nil, nil, nil, {"enabled": true, "allowed_actions": "local_only"}, nil, nil, nil, nil, {"enabled": true, "sha_pinning_required": true}, nil, nil},
			wantOut:    "actions.permissions.sha_pinning_required: false -> true",
		},
	}
	for _, tc := range shaPinningCases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			var out bytes.Buffer
			calls := 0
			var requestsAtWait []int
			cfg := newConfig(fstest.MapFS{"reco.yaml": {Data: []byte(tc.source)}}, &out, baseURL, &calls)
			cfg.After = func(d time.Duration) <-chan time.Time {
				requestsAtWait = append(requestsAtWait, len(server.RequestLines()))
				return elapsedAtOnce(d)
			}

			if err := Run(context.Background(), cfg); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			readAndUpdate := []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions}
			want := slices.Concat([]string{getRepository, getActionsPermissions, getCodeScanningDefaultSetup}, readAndUpdate, readAndUpdate)
			if !slices.Equal(server.RequestLines(), want) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), want)
			}
			if !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			// 間隔は1つ目の更新後の観測のあと、2つ目の更新直前の観測より前に入る
			if want := []int{8}; !slices.Equal(requestsAtWait, want) {
				t.Errorf("requests received at each wait = %v, want %v", requestsAtWait, want)
			}
			if calls != 1 || !strings.Contains(out.String(), tc.wantOut) || !strings.Contains(out.String(), "owner/repo: completed") {
				t.Errorf("approve calls = %d, Out = %q, want one approval, %q, and the repository completed", calls, out.String(), tc.wantOut)
			}
		})
	}

	// 計画時の観測から導いた2つの更新操作の基準が、それぞれの直前の観測で成立することを確かめる
	selectedSource := "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        allowed_actions: selected\n" +
		"        selected_actions:\n          github_owned_allowed: false\n          verified_allowed: true\n          patterns_allowed: [\"a/*\"]\n"
	putSelectedActions := "PUT /repos/owner/repo/actions/permissions/selected-actions"
	readSelected := []string{getRepository, getActionsPermissions, getSelectedActions}
	readNotInUse := []string{getRepository, getActionsPermissions}
	// 1つ目のあとに GitHub が戻した3項目と、宣言した3項目
	afterFirst := []response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false)}
	afterSecond := []response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, true, "a/*")}

	t.Run("policy change to selected is applied in two updates after showing both settings and a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, slices.Concat(
			[]response{okRepository(1, false, false), okAllowedActions("all", false), okDefaultSetup("not-configured")},
			[]response{okRepository(1, false, false), okAllowedActions("all", false), {status: http.StatusNoContent}},
			afterFirst, []response{{status: http.StatusNoContent}}, afterSecond)...)
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(selectedSource)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		want := slices.Concat(readNotInUse, []string{getCodeScanningDefaultSetup}, readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "actions.permissions.allowed_actions: all -> selected\n  actions.permissions.selected_actions:\n") ||
			!strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval, both planned settings, and the repository completed", calls, out.String())
		}
	})

	t.Run("policy of disabled actions to selected is applied in two updates after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, slices.Concat(
			[]response{okRepository(1, false, false), okActionsDisabled(), okDefaultSetup("not-configured")},
			[]response{okRepository(1, false, false), okActionsDisabled(), {status: http.StatusNoContent}},
			afterFirst, []response{{status: http.StatusNoContent}}, afterSecond)...)
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(selectedSource)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		want := slices.Concat(readNotInUse, []string{getCodeScanningDefaultSetup}, readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || strings.Count(out.String(), "(GitHub Actions disabled)") != 2 ||
			!strings.Contains(out.String(), "(enables GitHub Actions)") || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval, both not-comparable settings, and the repository completed", calls, out.String())
		}
	})

	t.Run("selected criteria change is applied without an actions permissions update", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, false, "a/*"), okDefaultSetup("not-configured"),
			okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, false, "a/*"),
			response{status: http.StatusNoContent},
			okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, true, "a/*"))
		var out bytes.Buffer
		calls := 0
		source := "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        allowed_actions: selected\n" +
			"        selected_actions:\n          github_owned_allowed: false\n          verified_allowed: true\n          patterns_allowed: [\"a/*\"]\n"
		files := fstest.MapFS{"reco.yaml": {Data: []byte(source)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/permissions", "GET /repos/owner/repo/actions/permissions/selected-actions"}
		want := slices.Concat(reads, []string{getCodeScanningDefaultSetup}, reads, []string{"PUT /repos/owner/repo/actions/permissions/selected-actions"}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	t.Run("general, actions permissions, and workflow permissions changes are applied in the configuration order", func(t *testing.T) {
		const (
			getRepository         = "GET /repos/owner/repo"
			getActionsPermissions = "GET /repos/owner/repo/actions/permissions"
			getWorkflow           = "GET /repos/owner/repo/actions/permissions/workflow"
		)
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okAllowedActions("all", false), okWorkflowPermissions("write", false), okDefaultSetup("not-configured"),
			okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false),
			okRepository(1, true, false), okAllowedActions("all", false), response{status: http.StatusNoContent},
			okRepository(1, true, false), okAllowedActions("local_only", false),
			okRepository(1, true, false), okWorkflowPermissions("write", false), response{status: http.StatusNoContent},
			okRepository(1, true, false), okWorkflowPermissions("read", false))
		var out bytes.Buffer
		calls := 0
		source := configSource + "    actions:\n      permissions:\n        allowed_actions: local_only\n      workflow_permissions:\n        default_workflow_permissions: read\n"
		files := fstest.MapFS{"reco.yaml": {Data: []byte(source)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		want := []string{
			getRepository, getActionsPermissions, getWorkflow, getCodeScanningDefaultSetup,
			getRepository, "PATCH /repos/owner/repo", getRepository,
			getRepository, getActionsPermissions, "PUT /repos/owner/repo/actions/permissions", getRepository, getActionsPermissions,
			getRepository, getWorkflow, "PUT /repos/owner/repo/actions/permissions/workflow", getRepository, getWorkflow,
		}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("got Out %q, want the repository completed", out.String())
		}
	})

	t.Run("matching actions permissions leave only the general change to apply", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okAllowedActions("all", false), okDefaultSetup("not-configured"),
			okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		var out bytes.Buffer
		calls := 0
		source := configSource + "    actions:\n      permissions:\n        allowed_actions: all\n"
		files := fstest.MapFS{"reco.yaml": {Data: []byte(source)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if want := []string{"GET", "GET", "GET", "GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	// 作成と、別の Environment の方式の変更を、宣言の並びの順に実行し、宣言していない Environment には要求を送らないことを確かめる
	t.Run("creation and a mode change of another environment are applied in the declared order without a request to an undeclared environment", func(t *testing.T) {
		production := githubtest.EnvironmentBody{ID: 8, Name: "production", DeploymentBranchPolicy: protectedBranchesBody()}
		stagingProtected := githubtest.EnvironmentBody{ID: 7, Name: "staging", DeploymentBranchPolicy: protectedBranchesBody()}
		stagingAll := githubtest.EnvironmentBody{ID: 7, Name: "staging"}
		qa := githubtest.EnvironmentBody{ID: 9, Name: "qa"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(stagingProtected, qa),
			okRepository(1, false, false), okEnvironments(stagingProtected, qa), okEnvironment(production),
			okRepository(1, false, false), okEnvironments(production, stagingProtected, qa),
			okRepository(1, false, false), okEnvironments(production, stagingProtected, qa), okEnvironment(stagingAll),
			okRepository(1, false, false), okEnvironments(production, stagingAll, qa))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(`repositories:
  - name: owner/repo
    environments:
      - name: production
        deployment_branch_policy:
          mode: protected_branches
      - name: Staging
        deployment_branch_policy:
          mode: all
`)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments"}
		want := slices.Concat(reads,
			reads, []string{"PUT /repos/owner/repo/environments/production"}, reads,
			reads, []string{"PUT /repos/owner/repo/environments/staging"}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		var bodies []map[string]any
		for _, r := range server.Requests() {
			if r.Method == http.MethodPut {
				bodies = append(bodies, r.Body)
			}
		}
		wantBodies := []map[string]any{
			{"deployment_branch_policy": map[string]any{"protected_branches": true, "custom_branch_policies": false}},
			{"deployment_branch_policy": nil},
		}
		if !reflect.DeepEqual(bodies, wantBodies) {
			t.Errorf("update request bodies = %v, want %v", bodies, wantBodies)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	t.Run("mode change to selected with a pattern is applied by the mode and the pattern after a single approval", func(t *testing.T) {
		all := githubtest.EnvironmentBody{ID: 7, Name: "production"}
		selected := githubtest.EnvironmentBody{ID: 7, Name: "production", DeploymentBranchPolicy: selectedBody()}
		main := githubtest.DeploymentPatternBody{ID: 10, Name: "main", Type: "branch"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(all),
			okRepository(1, false, false), okEnvironments(all), okEnvironment(selected),
			okRepository(1, false, false), okEnvironments(selected), okDeploymentPatterns(), okDeploymentPattern(main),
			okRepository(1, false, false), okEnvironments(selected), okDeploymentPatterns(main))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(`repositories:
  - name: owner/repo
    environments:
      - name: production
        deployment_branch_policy:
          mode: selected
          patterns:
            - type: branch
              name: main
`)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments"}
		readPatterns := append(slices.Clone(reads), "GET /repos/owner/repo/environments/production/deployment-branch-policies")
		want := slices.Concat(reads,
			reads, []string{"PUT /repos/owner/repo/environments/production"},
			readPatterns, []string{"POST /repos/owner/repo/environments/production/deployment-branch-policies"}, readPatterns)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	t.Run("variables are created and updated in the declared order without a request to an undeclared variable", func(t *testing.T) {
		alphaBefore := githubtest.VariableBody{Name: "ALPHA", Value: "1"}
		alphaAfter := githubtest.VariableBody{Name: "ALPHA", Value: "2"}
		zeta := githubtest.VariableBody{Name: "ZETA", Value: "z"}
		other := githubtest.VariableBody{Name: "OTHER", Value: "o"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okVariables(alphaBefore, other),
			okRepository(1, false, false), okVariables(alphaBefore, other), createdVariable(),
			okRepository(1, false, false), okVariables(alphaBefore, other, zeta),
			okRepository(1, false, false), okVariables(alphaBefore, other, zeta), noContent(),
			okRepository(1, false, false), okVariables(alphaAfter, other, zeta))
		var out bytes.Buffer
		calls := 0
		// 宣言の並びを名前順と逆にし、名前順に並べ替える実装を失敗させる
		files := fstest.MapFS{"reco.yaml": {Data: []byte(`repositories:
  - name: owner/repo
    actions:
      variables:
        - name: ZETA
          value: z
        - name: ALPHA
          value: "2"
`)}}
		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/actions/variables"}
		want := slices.Concat(reads,
			reads, []string{"POST /repos/owner/repo/actions/variables"}, reads,
			reads, []string{"PATCH /repos/owner/repo/actions/variables/ALPHA"}, reads)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	// Environment の作成と変数の作成は別の論理的な設定変更で、作成が完了してから変数を作成することを、計画の生成から確かめる
	t.Run("variable of an absent environment is created after the environment in two update requests after a single approval", func(t *testing.T) {
		production := githubtest.EnvironmentBody{ID: 8, Name: "production"}
		baseURL, server := newSequenceServer(t,
			okRepository(1, false, false), okEnvironments(),
			okRepository(1, false, false), okEnvironments(), okEnvironment(production),
			okRepository(1, false, false), okEnvironments(production),
			okRepository(1, false, false), okEnvironments(production), okVariables(), createdVariable(),
			okRepository(1, false, false), okEnvironments(production), okVariables(githubtest.VariableBody{Name: "REGION", Value: "ap-northeast-1"}))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(`repositories:
  - name: owner/repo
    environments:
      - name: production
        variables:
          - name: REGION
            value: ap-northeast-1
`)}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		reads := []string{"GET /repos/owner/repo", "GET /repos/owner/repo/environments"}
		readVariables := append(slices.Clone(reads), "GET /repos/owner/repo/environments/production/variables")
		want := slices.Concat(reads,
			reads, []string{"PUT /repos/owner/repo/environments/production"}, reads,
			readVariables, []string{"POST /repos/owner/repo/environments/production/variables"}, readVariables)
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") || !strings.Contains(out.String(), "Apply complete.") {
			t.Errorf("approve calls = %d, Out = %q, want one approval and the repository completed", calls, out.String())
		}
	})

	t.Run("missing configuration file stops before approval and requests", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0

		err := Run(context.Background(), newConfig(fstest.MapFS{}, &out, baseURL, &calls))

		if err == nil {
			t.Error("Run() error = nil, want an error")
		}
		if calls != 0 || len(server.Methods()) != 0 {
			t.Errorf("approve calls = %d, requests = %v, want none", calls, server.Methods())
		}
	})

	t.Run("matching observation reports no changes with the token", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, true, false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}

		err := Run(context.Background(), newConfig(files, &out, baseURL, &calls))

		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if !strings.HasPrefix(out.String(), "No changes.") {
			t.Errorf("got Out %q, want it to start with %q", out.String(), "No changes.")
		}
		authorization := ""
		if requests := server.Requests(); len(requests) > 0 {
			authorization = requests[len(requests)-1].Authorization
		}
		if !strings.Contains(authorization, "test-token") {
			t.Errorf("got Authorization %q, want it to contain the token", authorization)
		}
		if calls != 0 {
			t.Errorf("approve calls = %d, want none", calls)
		}
	})

	// 選択を渡し損ねると、宣言したリポジトリの計画が作られて成功する
	t.Run("invalid input is returned without asking for the token", func(t *testing.T) {
		baseURL, server := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}
		cfg := newConfig(files, &out, baseURL, &calls)
		selection := mustReference(t, "owner/other")
		cfg.Selection = &selection
		cfg.Token = func(context.Context) (string, error) {
			t.Error("Token was called, want it not to be called for invalid input")
			return "", errToken
		}

		if err := Run(context.Background(), cfg); !errors.Is(err, changeplan.ErrInvalidInput) {
			t.Errorf("Run() error = %v, want %v", err, changeplan.ErrInvalidInput)
		}
		if len(server.Methods()) != 0 {
			t.Errorf("requests = %v, want none", server.Methods())
		}
	})

	t.Run("token failure is returned", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t)
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(configSource)}}
		cfg := newConfig(files, &out, baseURL, &calls)
		cfg.Token = func(context.Context) (string, error) { return "", errToken }

		if err := Run(context.Background(), cfg); !errors.Is(err, errToken) {
			t.Errorf("Run() error = %v, want %v", err, errToken)
		}
	})

	// 1件目は Actions が無効のまま sha_pinning_required だけを宣言し、適用不能になる
	notApplicableFirstSource := "repositories:\n" +
		"  - name: owner/first\n    actions:\n      permissions:\n        sha_pinning_required: true\n" +
		"  - name: owner/second\n    general:\n      allow_auto_merge: true\n"

	t.Run("observation failure of the second repository is reported instead of the not-applicable first", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), okActionsDisabled(), response{status: http.StatusNotFound})
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(notApplicableFirstSource)}}

		err := Run(context.Background(), newConfig(files, &out, baseURL, &calls))

		if !errors.Is(err, observation.ErrNotFound) {
			t.Errorf("Run() error = %v, want %v", err, observation.ErrNotFound)
		}
		if out.Len() != 0 || calls != 0 {
			t.Errorf("Out = %q, approve calls = %d, want neither", out.String(), calls)
		}
		want := []string{"GET /repos/owner/first", "GET /repos/owner/first/actions/permissions", "GET /repos/owner/second"}
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
	})

	t.Run("selected repository without not-applicable changes is not stopped by the unselected one", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(2, true, false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte(notApplicableFirstSource)}}
		cfg := newConfig(files, &out, baseURL, &calls)
		selection := mustReference(t, "owner/second")
		cfg.Selection = &selection

		if err := Run(context.Background(), cfg); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if want := "No changes.\nRepositories checked: 1\n"; out.String() != want {
			t.Errorf("got Out %q, want %q", out.String(), want)
		}
		if want := []string{"GET /repos/owner/second"}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
	})
}

// TestRun_ArchivedAfterApproval は、承認のあとに外部主体がアーカイブしたリポジトリへ、更新要求を送らないことを確かめる。
// 宣言は、アーカイブのあいだも GitHub が受け付ける Topics の変更にする。GitHub の拒否ではなく、更新直前の観測が送らないことを確かめるため。
//
//trace:checks FR-010 INV-004
func TestRun_ArchivedAfterApproval(t *testing.T) {
	const source = "repositories:\n  - name: owner/repo\n    general:\n      topics: [go]\n"
	out, _, server, err := runApproved(t, source, &delayRecorder{},
		[]response{okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Topics: []string{"cli"}})},
		[]response{okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, Topics: []string{"cli"}, Archived: true})})
	if !errors.Is(err, observation.ErrArchivedRepository) {
		t.Fatalf("Run() error = %v, want %v", err, observation.ErrArchivedRepository)
	}
	if want := []string{getRepository, getRepository}; !slices.Equal(server.RequestLines(), want) {
		t.Errorf("requests = %v, want %v without the PUT", server.RequestLines(), want)
	}
	for _, want := range []string{"owner/repo: not attempted", "Precondition: not confirmed (the repository is archived)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Out = %q, want it to contain %q", out.String(), want)
		}
	}
}

// actionsPermissionsConfigSource は、allowed_actions だけを policy で宣言する。
func actionsPermissionsConfigSource(policy string) string {
	return "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n        allowed_actions: " + policy + "\n"
}

// jsonValue は、v を JSON にして読み戻した値を返す。JSON での形を、Go の型によらずに比べるために使う。
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return decoded
}
