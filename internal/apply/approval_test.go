package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks INV-003
func TestObtainApproval_NotAsked(t *testing.T) {
	match := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: changeplan.MatchJudgment()}

	t.Run("no change needed is not requested without an error and shows the change plan", func(t *testing.T) {
		var presentation bytes.Buffer
		calls := 0
		cfg := Config{Configuration: configuration.File{Path: "./reco.yaml"}, Out: failingWriter{}, PresentationOut: &presentation, Approve: countApprovals(&calls)}
		p := newPlan(t, match)

		got, approved, err := obtainApproval(context.Background(), cfg, p)

		if err != nil {
			t.Fatalf("obtainApproval() error = %v", err)
		}
		if got.result != approval.NotRequested || got.err != nil {
			t.Errorf("got approval %+v, want not requested without an error", got)
		}
		if !reflect.DeepEqual(approved, execution.ApprovedChangePlan{}) {
			t.Errorf("got approved change plan %+v, want none", approved)
		}
		if want := changeplanview.Text("./reco.yaml", p); presentation.String() != want {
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

			want := "apply cancelled, no changes made: write change plan: " + errWrite.Error()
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
		p := newPlan(t, shaPinningRequiredNotApplicable())

		_, _, err := obtainApproval(context.Background(), cfg, p)

		_, notApplicable := p.ChangesToApprove()
		want := "apply cancelled, no changes made: write change plan: " + errWrite.Error() + "\nno changes made: " + notApplicable.Error()
		if _, ok := errors.AsType[*PresentationError](err); !ok || !errors.Is(err, errWrite) || !errors.Is(err, changeplan.ErrNotApplicable) || err.Error() != want {
			t.Errorf("obtainApproval() error = %v, want a *PresentationError %q wrapping both %v and %v", err, want, errWrite, changeplan.ErrNotApplicable)
		}
	})

	t.Run("not-applicable change is not requested with the not-applicable error", func(t *testing.T) {
		calls := 0
		cfg := Config{PresentationOut: &bytes.Buffer{}, Approve: countApprovals(&calls)}
		p := newPlan(t, shaPinningRequiredNotApplicable())

		got, approved, err := obtainApproval(context.Background(), cfg, p)

		if err != nil {
			t.Fatalf("obtainApproval() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(approved, execution.ApprovedChangePlan{}) {
			t.Errorf("got approved change plan %+v, want none", approved)
		}
		if got.result != approval.NotRequested {
			t.Errorf("got result %v, want approval.NotRequested", got.result)
		}
		_, notApplicable := p.ChangesToApprove()
		if want := "no changes made: " + notApplicable.Error(); !errors.Is(got.err, changeplan.ErrNotApplicable) || got.err.Error() != want {
			t.Errorf("got approval error %v, want %q wrapping %v", got.err, want, changeplan.ErrNotApplicable)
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
		want    approval.Result
		// wantReason は want が approval.NotApproved のときの形。
		wantReason approval.NotApprovedReason
		// wantErr は承認の結果の error の文言。wantErrIs はそれがたどれるべき原因。
		wantErr   string
		wantErrIs error
		// wantReturnErr は、承認の結果にしない error の文言。
		wantReturnErr string
	}{
		{
			name:    "nil from the approval is approved",
			approve: func(context.Context, context.CancelFunc) error { return nil },
			want:    approval.Approved,
		},
		{
			name: "declined approval is not approved with the declined reason",
			approve: func(context.Context, context.CancelFunc) error {
				return &NotApprovedError{Reason: approval.Declined, Err: errDetail}
			},
			want: approval.NotApproved, wantReason: approval.Declined,
			wantErr: "apply cancelled, no changes made: approval declined", wantErrIs: errDetail,
		},
		{
			name: "wrapped terminal-unavailable approval is not approved with its reason",
			approve: func(context.Context, context.CancelFunc) error {
				return fmt.Errorf("wrapped: %w", &NotApprovedError{Reason: approval.TerminalUnavailable, Err: errDetail})
			},
			want: approval.NotApproved, wantReason: approval.TerminalUnavailable,
			wantErr: "apply cancelled, no changes made: wrapped: approval declined", wantErrIs: errDetail,
		},
		{
			name: "interruption after the approval is not approved as interrupted",
			approve: func(_ context.Context, cancel context.CancelFunc) error {
				cancel()
				return nil
			},
			want: approval.NotApproved, wantReason: approval.Interrupted,
			wantErr: "apply cancelled, no changes made: context canceled", wantErrIs: context.Canceled,
		},
		{
			name: "presentation failure from the approval is returned without an approval result",
			approve: func(context.Context, context.CancelFunc) error {
				return &PresentationError{Err: errPresentation}
			},
			wantReturnErr: "apply cancelled, no changes made: write approval prompt: broken pipe",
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

			got, approved, err := obtainApproval(ctx, cfg, p)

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
				wantApproved, _ := execution.Approve(context.Background(), wantRepositories, func(context.Context) error { return nil })
				if !reflect.DeepEqual(approved, wantApproved) {
					t.Errorf("got approved change plan %+v, want %+v", approved, wantApproved)
				}
				return
			}
			if !reflect.DeepEqual(approved, execution.ApprovedChangePlan{}) {
				t.Errorf("got approved change plan %+v, want none", approved)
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

	if !errors.Is(err, errUnexpected) || err.Error() != "apply cancelled, no changes made: open the terminal: no such device" {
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
