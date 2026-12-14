package settingdef

import (
	"net/http"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestUpdatePrerequisite_Constructors(t *testing.T) {
	enabled := setting.BoolValue(true)
	cases := []struct {
		name            string
		in              UpdatePrerequisite
		wantResponse    UnsatisfiedResponse
		wantAnticipated bool
	}{
		{name: "rejected has no anticipated prerequisite", in: RejectedWithout(setting.HasWiki, setting.HasIssues, RequiresValue(enabled), http.StatusUnprocessableEntity), wantResponse: ResponseRejected},
		{name: "unchanged anticipates the prerequisite value", in: UnchangedWithout(setting.HasWiki, setting.HasIssues, enabled), wantResponse: ResponseAcceptedUnchanged, wantAnticipated: true},
		{name: "prerequisite changed anticipates the prerequisite value", in: PrerequisiteChangedWithout(setting.HasWiki, setting.HasIssues, enabled), wantResponse: ResponseAcceptedChangingPrerequisite, wantAnticipated: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.Response(); got != tc.wantResponse {
				t.Errorf("Response() = %d, want %d", got, tc.wantResponse)
			}
			got, ok := tc.in.AnticipatedPrerequisite()
			if ok != tc.wantAnticipated || (ok && !got.Equal(enabled)) {
				t.Errorf("AnticipatedPrerequisite() = (%v, %v), want (%v, %v)", got, ok, enabled, tc.wantAnticipated)
			}
		})
	}
}

func TestUpdatePrerequisite_AppliesTo(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	both := RejectedWithout(setting.HasWiki, setting.HasIssues, RequiresValue(enabled), http.StatusUnprocessableEntity)
	onlyEnabling := UnchangedWithout(setting.HasWiki, setting.HasIssues, enabled).OnlyWhenDesired(enabled)
	cases := []struct {
		name    string
		in      UpdatePrerequisite
		desired setting.Value
		want    bool
	}{
		{name: "both directions applies to true", in: both, desired: enabled, want: true},
		{name: "both directions applies to false", in: both, desired: disabled, want: true},
		{name: "only when desired true applies to true", in: onlyEnabling, desired: enabled, want: true},
		{name: "only when desired true does not apply to false", in: onlyEnabling, desired: disabled, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.AppliesTo(tc.desired); got != tc.want {
				t.Errorf("AppliesTo(%v) = %v, want %v", tc.desired, got, tc.want)
			}
		})
	}
}

// TestUpdatePrerequisite_RejectsWith は、拒否で応える更新の前提を、その前提の事実が持つ拒否の応答のステータスにだけ当てることを確かめる。
func TestUpdatePrerequisite_RejectsWith(t *testing.T) {
	enabled := setting.BoolValue(true)
	rejected := RejectedWithout(setting.HasWiki, setting.HasIssues, RequiresValue(enabled), http.StatusUnprocessableEntity)
	cases := []struct {
		name   string
		in     UpdatePrerequisite
		status int
		want   bool
	}{
		{name: "rejected prerequisite rejects with its status", in: rejected, status: http.StatusUnprocessableEntity, want: true},
		// 409 を返す別の拒否 (構成の検証の実行中など) を、この前提で説明しない
		{name: "rejected prerequisite does not explain another rejection status", in: rejected, status: http.StatusConflict, want: false},
		// 拒否でない前提は拒否のステータスを持たないため、持たないことを表す 0 にも当てない
		{name: "unchanged prerequisite does not reject with no status", in: UnchangedWithout(setting.HasWiki, setting.HasIssues, enabled), status: 0, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.RejectsWith(tc.status); got != tc.want {
				t.Errorf("RejectsWith(%d) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

func TestRequiredState_SatisfiedBy(t *testing.T) {
	someone := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))
	nobody := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	selected := setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)
	cases := []struct {
		name     string
		required RequiredState
		value    setting.Value
		want     bool
	}{
		{name: "reviewers are satisfied by one reviewer", required: RequiresReviewers(), value: someone, want: true},
		{name: "reviewers are not satisfied by no reviewers", required: RequiresReviewers(), value: nobody, want: false},
		{name: "a value is satisfied by the same value", required: RequiresValue(selected), value: selected, want: true},
		{name: "a value is not satisfied by another value", required: RequiresValue(selected), value: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.required.SatisfiedBy(tc.value); got != tc.want {
				t.Errorf("SatisfiedBy() = %v, want %v", got, tc.want)
			}
		})
	}
}
