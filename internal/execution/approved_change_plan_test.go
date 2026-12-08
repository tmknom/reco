package execution

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
)

// TestApprove は、承認が成立したときだけ承認された変更計画を返し、成立しなかったときと、成立する前に中断を求められていたときに作らないことを確かめる。
//
//trace:checks INV-003
func TestApprove(t *testing.T) {
	repositories := []changeplan.RepositoryChanges{
		{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: []changeplan.LogicalChange{allowAutoMergeChange()}},
		{Plan: newRepositoryPlanOf(t, "owner/second", 2), Changes: []changeplan.LogicalChange{deleteBranchOnMergeChange()}},
	}

	t.Run("established approval returns the plan of the repositories", func(t *testing.T) {
		got, err := Approve(context.Background(), repositories, func(context.Context) error { return nil })
		if err != nil {
			t.Fatalf("Approve() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got.repositories, repositories) {
			t.Errorf("Approve() repositories = %v, want %v", got.repositories, repositories)
		}
	})

	t.Run("approval not obtained returns its error and no plan", func(t *testing.T) {
		declined := errors.New("declined")
		got, err := Approve(context.Background(), repositories, func(context.Context) error { return declined })
		if !errors.Is(err, declined) {
			t.Errorf("Approve() error = %v, want it to wrap %v", err, declined)
		}
		if got.repositories != nil {
			t.Errorf("Approve() repositories = %v, want none", got.repositories)
		}
	})

	t.Run("interruption before the approval was established returns the interruption and no plan", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		got, err := Approve(ctx, repositories, func(context.Context) error {
			cancel()
			return nil
		})
		if !errors.Is(err, ErrInterruptedBeforeApproval) || !errors.Is(err, context.Canceled) {
			t.Errorf("Approve() error = %v, want it to wrap %v and %v", err, ErrInterruptedBeforeApproval, context.Canceled)
		}
		if got.repositories != nil {
			t.Errorf("Approve() repositories = %v, want none", got.repositories)
		}
	})
}
