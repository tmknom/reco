package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/present/progressview"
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

	// 行の形は変更の実行が確かめるため、Config の Log が実行に渡ることだけを確かめる
	t.Run("logger in the config receives the execution log", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		var log bytes.Buffer

		err := applyPlan(context.Background(), Config{Out: &bytes.Buffer{}, PresentationOut: &bytes.Buffer{}, Approve: approve(new(int)), After: elapsedAtOnce, Log: newDebugLogger(&log)}, newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if err != nil {
			t.Fatalf("applyPlan() error = %v", err)
		}
		if log.Len() == 0 {
			t.Error("got no execution log, want the log written to Config.Log")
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
const schemaPath = "../../schema/json-output.schema.json"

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

	// 出力形式によって要求が変わらないことは、特性テストの表示と JSON の一致の照合がすべての場面で確かめる
	t.Run("approved change is shown before the approval and writes only the result to Out", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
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
		got := decodeResult(t, &out)
		repositories, _ := got["repositories"].([]any)
		if got["status"] != "succeeded" || len(repositories) != 1 || repositories[0].(map[string]any)["result"] != "completed" {
			t.Errorf("got status %v repositories %v, want succeeded with the repository completed", got["status"], got["repositories"])
		}
	})

	t.Run("logger in the config receives the execution log", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false))
		var log bytes.Buffer

		err := applyPlanJSON(context.Background(), Config{Out: &bytes.Buffer{}, PresentationOut: &bytes.Buffer{}, Approve: countApprovals(new(int)), After: elapsedAtOnce, Log: newDebugLogger(&log)}, "automatic", newClient(baseURL), newPlan(t, allowAutoMergeMismatch()))

		if err != nil {
			t.Fatalf("applyPlanJSON() error = %v", err)
		}
		if log.Len() == 0 {
			t.Error("got no execution log, want the log written to Config.Log")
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

// TestRun は、計画の生成から承認、実行、結果の出力までのつなぎ目と、承認の前に止まる入力、トークン、観測の失敗を確かめる。
// 計画が作った論理的な設定変更を実行が受け取って完了することは、形 (単一の更新、一つの要求にまとめた更新、順に送るまとめた更新、
// 作成と従属する更新、削除) ごとに一件だけ通す。異常の場合と更新要求の間隔は、変更の実行のテストが確かめる。
//
//trace:checks INV-001 INV-002 INV-004 INV-005 FR-008 FR-010 FR-011 FR-012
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

	const (
		getRepository               = "GET /repos/owner/repo"
		getActionsPermissions       = "GET /repos/owner/repo/actions/permissions"
		getSelectedActions          = "GET /repos/owner/repo/actions/permissions/selected-actions"
		putActionsPermissions       = "PUT /repos/owner/repo/actions/permissions"
		getCodeScanningDefaultSetup = "GET /repos/owner/repo/code-scanning/default-setup"
	)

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

	// 計画がマージ方式の二つの変更予定を一つの要求にまとめた論理的な設定変更を、実行が一つの PATCH で送って完了する
	t.Run("merge methods swapped in one request are applied by a single PATCH after a single approval", func(t *testing.T) {
		baseURL, server := newSequenceServer(t,
			mergeMethods(false, true, false),
			mergeMethods(false, true, false), mergeMethods(true, false, false), mergeMethods(true, false, false))
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    general:\n      allow_squash_merge: true\n      allow_merge_commit: false\n")}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if want := []string{getRepository, getRepository, "PATCH /repos/owner/repo", getRepository}; !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") {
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

	// 計画が作った Environment の削除の論理的な設定変更を、実行が更新直前に削除で失われるものまで読んで DELETE を一度送り、完了する
	t.Run("environment declared absent is deleted by a single DELETE after a single approval", func(t *testing.T) {
		production := githubtest.EnvironmentBody{ID: 7, Name: "production"}
		staging := githubtest.EnvironmentBody{ID: 8, Name: "staging"}
		region := githubtest.VariableBody{Name: "REGION", Value: "ap-northeast-1"}
		const (
			getEnvironments = "GET /repos/owner/repo/environments"
			getVariables    = "GET /repos/owner/repo/environments/production/variables"
			getSecrets      = "GET /repos/owner/repo/environments/production/secrets" //nolint:gosec // G101: 要求のメソッドとパスで、認証情報ではない
		)
		read := []response{okRepository(1, false, false), okEnvironments(production, staging), okVariables(region), okNoEnvironmentSecrets()}
		readRequests := []string{getRepository, getEnvironments, getVariables, getSecrets}
		baseURL, server := newSequenceServer(t, slices.Concat(read, read, []response{noContent(), okRepository(1, false, false), okEnvironments(staging)})...)
		var out bytes.Buffer
		calls := 0
		files := fstest.MapFS{"reco.yaml": {Data: []byte("repositories:\n  - name: owner/repo\n    environments:\n      - name: production\n        state: absent\n      - name: staging\n")}}

		if err := Run(context.Background(), newConfig(files, &out, baseURL, &calls)); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		want := slices.Concat(readRequests, readRequests, []string{"DELETE /repos/owner/repo/environments/production", getRepository, getEnvironments})
		if !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if calls != 1 || !strings.Contains(out.String(), "owner/repo: completed") {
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

// TestRun_ProgressLog は、計画時の観測の開始、論理的な設定変更の開始、観測し直しの待機が Progress に1行ずつ書かれ、
// 進行ログが出力、error、送る要求を変えないことを確かめる。Run と RunJSON は同じ行を書く。
// 進行ログには、トークン、Variable の値 (宣言した値と GitHub が返した値)、応答の Location が現れない。
//
//trace:checks QR-001
func TestRun_ProgressLog(t *testing.T) {
	// 秘密情報の目印は、ほかに現れない文字列にし、進行ログに現れたら漏れとして検出する
	const (
		authorizationMarker = "marker-token-5f2c"
		locationMarker      = "marker-location-9a1e"
		requestValueMarker  = "marker-request-value-8c4f"
		responseValueMarker = "marker-response-value-1b6d"
	)
	source := "repositories:\n" +
		"  - name: owner/first\n    actions:\n      variables:\n        - name: NEW_VARIABLE\n          value: " + requestValueMarker + "\n" +
		"  - name: owner/second\n    general:\n      allow_auto_merge: true\n"
	undeclared := githubtest.VariableBody{Name: "UNDECLARED", Value: responseValueMarker}
	// newHandler は、owner/first に Variable を作る実行の応答を返す。作成のあとの最初の一覧は作成前のままにし、観測し直しを一度起こす。
	newHandler := func() http.Handler {
		var mu sync.Mutex
		created, listsAfterCreation := false, 0
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			w.Header().Set("Location", "https://api.github.com/repositories/1?"+locationMarker)
			switch r.Method + " " + r.URL.Path {
			case "GET /repos/owner/first":
				_, _ = w.Write([]byte(githubtest.RepositoryBody{ID: 1, Admin: true}.JSON()))
			case "GET /repos/owner/second":
				_, _ = w.Write([]byte(githubtest.RepositoryBody{ID: 2, AllowAutoMerge: true, Admin: true}.JSON()))
			case "GET /repos/owner/first/actions/variables":
				variables := []githubtest.VariableBody{undeclared}
				if created {
					listsAfterCreation++
				}
				if listsAfterCreation > 1 {
					variables = append(variables, githubtest.VariableBody{Name: "NEW_VARIABLE", Value: requestValueMarker})
				}
				_, _ = w.Write([]byte(githubtest.VariablesBody{TotalCount: len(variables), Variables: variables}.JSON()))
			case "POST /repos/owner/first/actions/variables":
				created = true
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("{}"))
			default:
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
	}
	type result struct {
		out      string
		err      error
		requests []string
	}
	run := func(t *testing.T, entry func(context.Context, Config) error, token func(context.Context) (string, error), progress progressview.Writer) result {
		t.Helper()
		server := githubtest.NewServer(t, newHandler())
		var out bytes.Buffer
		err := entry(context.Background(), Config{
			Token:           token,
			Configuration:   configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(source)}}, Name: "reco.yaml", Path: "./reco.yaml"},
			Out:             &out,
			PresentationOut: &out,
			ApprovalMethod:  approval.Interactive,
			Approve:         func(context.Context) error { return nil },
			After:           elapsedAtOnce,
			GitHubOptions:   []github.Option{github.WithBaseURL(server.URL())},
			Progress:        progress,
		})
		return result{out: out.String(), err: err, requests: server.RequestLines()}
	}

	t.Run("Run writes the observations, the start of the change, and the wait in order without secrets or values", func(t *testing.T) {
		var progress bytes.Buffer

		got := run(t, Run, staticToken(authorizationMarker), progressview.New(&progress))

		if got.err != nil {
			t.Fatalf("Run() error = %v", got.err)
		}
		const variable = "actions.variables.NEW_VARIABLE"
		lines := strings.SplitAfter(progress.String(), "\n")
		if len(lines) != 5 || !strings.Contains(lines[0], "owner/first") || !strings.Contains(lines[1], "owner/second") ||
			!strings.Contains(lines[2], "owner/first") || !strings.Contains(lines[2], variable) ||
			!strings.Contains(lines[3], "owner/first") || !strings.Contains(lines[3], variable) || lines[4] != "" {
			t.Errorf("got progress log %q, want the observations of owner/first and owner/second, then the start and one wait of %s", progress.String(), variable)
		}
		for _, mark := range []string{authorizationMarker, locationMarker, requestValueMarker, responseValueMarker} {
			if strings.Contains(progress.String(), mark) {
				t.Errorf("got progress log containing %q, want none", mark)
			}
		}
	})

	t.Run("RunJSON writes the same progress log as Run", func(t *testing.T) {
		var want, progress bytes.Buffer
		run(t, Run, staticToken(authorizationMarker), progressview.New(&want))

		got := run(t, RunJSON, staticToken(authorizationMarker), progressview.New(&progress))

		if got.err != nil || progress.String() != want.String() || !strings.Contains(want.String(), "NEW_VARIABLE") {
			t.Errorf("RunJSON() error = %v, progress log = %q, want no error and the same as Run %q with the start of the change", got.err, progress.String(), want.String())
		}
	})

	t.Run("progress log does not change the output, the error, or the requests", func(t *testing.T) {
		written := run(t, Run, staticToken(authorizationMarker), progressview.New(&bytes.Buffer{}))
		for name, progress := range map[string]progressview.Writer{"zero value": {}, "failing writer": progressview.New(failingWriter{})} {
			got := run(t, Run, staticToken(authorizationMarker), progress)
			if got.out != written.out || got.err != nil || written.err != nil || !slices.Equal(got.requests, written.requests) {
				t.Errorf("%s: got Out %q, error %v, requests %v, want the same as with a progress log: Out %q, error %v, requests %v",
					name, got.out, got.err, got.requests, written.out, written.err, written.requests)
			}
		}
		if !slices.Contains(written.requests, "POST /repos/owner/first/actions/variables") {
			t.Errorf("got requests %v, want the run to reach the update", written.requests)
		}
	})

	t.Run("token failure writes no progress log", func(t *testing.T) {
		var progress bytes.Buffer

		got := run(t, Run, func(context.Context) (string, error) { return "", errToken }, progressview.New(&progress))

		if !errors.Is(got.err, errToken) || progress.Len() != 0 {
			t.Errorf("Run() error = %v, progress log = %q, want %v and no progress log", got.err, progress.String(), errToken)
		}
	})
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

// mergeMethods は、3つのマージ方式の値だけを指定した、ほかの設定が無効のリポジトリの取得と更新の正常応答。
// githubtest.RepositoryBody のゼロ値は GitHub が取り得ない全無効の組み合わせのため、3方式を必ず指定する。
func mergeMethods(squash, mergeCommit, rebase bool) response {
	return okRepositoryBody(githubtest.RepositoryBody{ID: 1, AllowSquashMerge: squash, AllowMergeCommit: mergeCommit, AllowRebaseMerge: rebase})
}

func staticToken(token string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return token, nil }
}

// newDebugLogger は、out に debug の JSON で書くロガーを作る。
func newDebugLogger(out *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
