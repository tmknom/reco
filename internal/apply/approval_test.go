package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks INV-003
func TestObtainApproval_NotAsked(t *testing.T) {
	match := changeplan.SettingPlan{Unit: setting.Unit{Key: setting.DeleteBranchOnMerge}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: changeplan.Match}
	notJudged := allowAutoMergeMismatch()
	notJudged.Applicability = changeplan.Applicability{}

	t.Run("no change needed is not requested without an error and shows the change plan", func(t *testing.T) {
		var presentation bytes.Buffer
		calls := 0
		cfg := Config{Configuration: configuration.File{Path: "./reco.yaml"}, Out: failingWriter{}, PresentationOut: &presentation, Approve: countApprovals(&calls)}
		p := newPlan(t, match)

		got, repositories, err := obtainApproval(context.Background(), cfg, p)

		if err != nil {
			t.Fatalf("obtainApproval() error = %v", err)
		}
		if got.result != approvalNotRequested || got.err != nil {
			t.Errorf("got approval %+v, want not requested without an error", got)
		}
		if repositories != nil {
			t.Errorf("got repositories %v, want nil", repositories)
		}
		if want := changeplandisplay.Text("./reco.yaml", p); presentation.String() != want {
			t.Errorf("got presentation %q, want %q", presentation.String(), want)
		}
		if calls != 0 {
			t.Errorf("approve calls = %d, want none", calls)
		}
	})

	// 変更計画を書くどの箇所で失敗しても、提示の失敗として返り、承認を求めない
	writeFailures := []struct {
		name    string
		changes []changeplan.SettingPlan
	}{
		{name: "change plan write failure of no change needed", changes: []changeplan.SettingPlan{match}},
		{name: "change plan write failure of an applicable change", changes: []changeplan.SettingPlan{allowAutoMergeMismatch()}},
	}
	for _, tc := range writeFailures {
		t.Run(tc.name+" is a presentation failure without an approval result", func(t *testing.T) {
			calls := 0
			cfg := Config{PresentationOut: failingWriter{}, Approve: countApprovals(&calls)}

			got, _, err := obtainApproval(context.Background(), cfg, newPlan(t, tc.changes...))

			want := "apply cancelled: write change plan: " + errWrite.Error() + "; no changes made"
			if _, ok := errors.AsType[*PresentationError](err); !ok || !errors.Is(err, errWrite) || err.Error() != want {
				t.Errorf("obtainApproval() error = %v, want a *PresentationError %q wrapping %v", err, want, errWrite)
			}
			if got != (approvalRecord{}) {
				t.Errorf("got approval %+v, want none", got)
			}
			if calls != 0 {
				t.Errorf("approve calls = %d, want none", calls)
			}
		})
	}

	t.Run("change plan write failure of a not-applicable change also returns the not-applicable error", func(t *testing.T) {
		cfg := Config{PresentationOut: failingWriter{}, Approve: countApprovals(new(int))}

		_, _, err := obtainApproval(context.Background(), cfg, newPlan(t, shaPinningRequiredNotApplicable()))

		if _, ok := errors.AsType[*PresentationError](err); !ok || !errors.Is(err, errWrite) || !errors.Is(err, changeplan.ErrNotApplicable) {
			t.Errorf("obtainApproval() error = %v, want a *PresentationError wrapping both %v and %v", err, errWrite, changeplan.ErrNotApplicable)
		}
	})

	t.Run("not-applicable change is not requested with the not-applicable error", func(t *testing.T) {
		calls := 0
		cfg := Config{PresentationOut: &bytes.Buffer{}, Approve: countApprovals(&calls)}

		got, _, err := obtainApproval(context.Background(), cfg, newPlan(t, shaPinningRequiredNotApplicable()))

		if err != nil {
			t.Fatalf("obtainApproval() error = %v, want nil", err)
		}
		if got.result != approvalNotRequested {
			t.Errorf("got result %v, want approvalNotRequested", got.result)
		}
		if !errors.Is(got.err, changeplan.ErrNotApplicable) || !strings.HasSuffix(got.err.Error(), "; no changes made") {
			t.Errorf("got approval error %v, want %v ending with %q", got.err, changeplan.ErrNotApplicable, "; no changes made")
		}
		if calls != 0 {
			t.Errorf("approve calls = %d, want none", calls)
		}
	})

	t.Run("planned change without an applicability judgment returns an error without an approval result", func(t *testing.T) {
		calls := 0
		var presentation bytes.Buffer
		cfg := Config{PresentationOut: &presentation, Approve: countApprovals(&calls)}
		p := newPlan(t, notJudged)

		got, _, err := obtainApproval(context.Background(), cfg, p)

		if err == nil || errors.Is(err, changeplan.ErrNotApplicable) || !strings.HasSuffix(err.Error(), "; no changes made") {
			t.Errorf("obtainApproval() error = %v, want an error ending with %q not wrapping %v", err, "; no changes made", changeplan.ErrNotApplicable)
		}
		if _, ok := errors.AsType[*PresentationError](err); ok {
			t.Errorf("obtainApproval() error = %v, want an error that is not a presentation failure", err)
		}
		if want := changeplandisplay.Text("", p); presentation.String() != want {
			t.Errorf("got presentation %q, want %q", presentation.String(), want)
		}
		if got != (approvalRecord{}) {
			t.Errorf("got approval %+v, want none", got)
		}
		if calls != 0 {
			t.Errorf("approve calls = %d, want none", calls)
		}
	})
}

//trace:checks INV-003
func TestObtainApproval_Asked(t *testing.T) {
	errDetail := errors.New("approval declined")
	errPresentation := errors.New("write approval prompt: broken pipe")
	cases := []struct {
		name    string
		approve func(ctx context.Context, cancel context.CancelFunc) error
		want    approvalResult
		// wantReason は want が approvalNotApproved のときの形。
		wantReason NotApprovedReason
		// wantErr は承認の結果の error の文言。wantErrIs はそれがたどれるべき原因。
		wantErr   string
		wantErrIs error
		// wantReturnErr は、承認の結果にしない error の文言。
		wantReturnErr string
	}{
		{
			name:    "nil from the approval is approved",
			approve: func(context.Context, context.CancelFunc) error { return nil },
			want:    approvalApproved,
		},
		{
			name: "declined approval is not approved with the declined reason",
			approve: func(context.Context, context.CancelFunc) error {
				return &NotApprovedError{Reason: ApprovalDeclined, Err: errDetail}
			},
			want: approvalNotApproved, wantReason: ApprovalDeclined,
			wantErr: "apply cancelled: approval declined; no changes made", wantErrIs: errDetail,
		},
		{
			name: "wrapped terminal-unavailable approval is not approved with its reason",
			approve: func(context.Context, context.CancelFunc) error {
				return fmt.Errorf("wrapped: %w", &NotApprovedError{Reason: ApprovalTerminalUnavailable, Err: errDetail})
			},
			want: approvalNotApproved, wantReason: ApprovalTerminalUnavailable,
			wantErr: "apply cancelled: wrapped: approval declined; no changes made", wantErrIs: errDetail,
		},
		{
			name: "interruption after the approval is not approved as interrupted",
			approve: func(_ context.Context, cancel context.CancelFunc) error {
				cancel()
				return nil
			},
			want: approvalNotApproved, wantReason: ApprovalInterrupted,
			wantErr: "apply cancelled: context canceled; no changes made", wantErrIs: context.Canceled,
		},
		{
			name: "presentation failure from the approval is returned without an approval result",
			approve: func(context.Context, context.CancelFunc) error {
				return &PresentationError{Err: errPresentation}
			},
			wantReturnErr: "apply cancelled: write approval prompt: broken pipe; no changes made",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			cfg := Config{PresentationOut: &bytes.Buffer{}, Approve: func(ctx context.Context) error {
				calls++
				return tc.approve(ctx, cancel)
			}}
			p := newPlan(t, allowAutoMergeMismatch())

			got, repositories, err := obtainApproval(ctx, cfg, p)

			if calls != 1 {
				t.Errorf("approve calls = %d, want 1", calls)
			}
			if tc.wantReturnErr != "" {
				if _, ok := errors.AsType[*PresentationError](err); !ok || err.Error() != tc.wantReturnErr || !errors.Is(err, errPresentation) {
					t.Errorf("obtainApproval() error = %v, want a *PresentationError %q wrapping %v", err, tc.wantReturnErr, errPresentation)
				}
				if got != (approvalRecord{}) {
					t.Errorf("got approval %+v, want none", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("obtainApproval() error = %v", err)
			}
			if got.result != tc.want || got.reason != tc.wantReason {
				t.Errorf("got result %v reason %v, want %v reason %v", got.result, got.reason, tc.want, tc.wantReason)
			}
			if tc.wantErr == "" {
				if got.err != nil {
					t.Errorf("got approval error %v, want nil", got.err)
				}
				wantRepositories, _ := p.ChangesToApprove()
				if !reflect.DeepEqual(repositories, wantRepositories) {
					t.Errorf("got repositories %+v, want %+v", repositories, wantRepositories)
				}
				return
			}
			if got.err == nil || got.err.Error() != tc.wantErr || !errors.Is(got.err, tc.wantErrIs) {
				t.Errorf("got approval error %v, want %q wrapping %v", got.err, tc.wantErr, tc.wantErrIs)
			}
		})
	}
}

// TestObtainApproval_UnexpectedApprovalError は、承認の手段が承認の不成立とも提示の失敗とも示さない error を返したとき、
// 承認の結果にせず、提示の失敗とも分類しないことを確かめる。消去法で提示の失敗にすると、提示の先に問題がないのに書き込み先を直すよう示すため。
//
//trace:checks INV-003
func TestObtainApproval_UnexpectedApprovalError(t *testing.T) {
	errUnexpected := errors.New("open the terminal: no such device")
	cfg := Config{PresentationOut: &bytes.Buffer{}, Approve: func(context.Context) error { return errUnexpected }}

	got, _, err := obtainApproval(context.Background(), cfg, newPlan(t, allowAutoMergeMismatch()))

	if !errors.Is(err, errUnexpected) || err.Error() != "apply cancelled: open the terminal: no such device; no changes made" {
		t.Errorf("obtainApproval() error = %v, want the unexpected error with no changes made", err)
	}
	if _, ok := errors.AsType[*PresentationError](err); ok {
		t.Errorf("obtainApproval() error = %v, want an error that is not a presentation failure", err)
	}
	if got != (approvalRecord{}) {
		t.Errorf("got approval %+v, want none", got)
	}
}

func TestNotApprovedRecord_UndefinedReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("notApprovedRecord() did not panic")
		}
	}()
	_ = notApprovedRecord(0, errors.New("declined"))
}

// countApprovals は、呼ばれた回数を calls に数え、承認する承認の手段。
func countApprovals(calls *int) func(context.Context) error {
	return func(context.Context) error {
		*calls++
		return nil
	}
}
