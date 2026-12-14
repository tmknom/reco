package settingdef

import (
	"net/http"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestRejectionCause_Applies(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	reviewers := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, staging)
	someone := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))
	nobody := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	preventSelfReview := SendValue(setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, staging), setting.BoolValue(true))
	languages := SendValue(setting.RepositorySettingUnit(setting.DefaultSetupLanguages), setting.BoolValue(true))
	state := SendValue(setting.RepositorySettingUnit(setting.DefaultSetupState), setting.BoolValue(true))
	anyResponse := RejectedBecause(EndpointCodeScanningDefaultSetup, http.StatusUnprocessableEntity, CauseDefaultSetupNeedsActions)
	sendingLanguages := RejectedBecause(EndpointCodeScanningDefaultSetup, http.StatusUnprocessableEntity, CauseDefaultSetupLanguageNotAccepted).
		OnlyWhenSending(setting.DefaultSetupLanguages)
	sendingReviewers := RejectedBecause(EndpointEnvironment, http.StatusUnprocessableEntity, CauseNoEligibleReviewer).
		OnlyWhenSendingState(setting.EnvironmentReviewerSet, RequiresReviewers())
	pattern := SendDeploymentPattern(setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging), setting.DeploymentPattern{})
	sendingPolicyState := RejectedBecause(EndpointDeploymentPatternAddition, http.StatusUnprocessableEntity, CauseNoEligibleReviewer).
		OnlyWhenSendingState(setting.EnvironmentDeploymentBranchPolicy, RequiresReviewers())
	cases := []struct {
		name   string
		cause  RejectionCause
		status int
		sent   []SentValue
		want   bool
	}{
		{name: "a cause without a condition applies to its status", cause: anyResponse, status: http.StatusUnprocessableEntity, sent: []SentValue{state}, want: true},
		{name: "a cause does not apply to another status", cause: anyResponse, status: http.StatusConflict, sent: []SentValue{state}, want: false},
		{name: "a cause for a sent setting applies when the request sends it", cause: sendingLanguages, status: http.StatusUnprocessableEntity, sent: []SentValue{state, languages}, want: true},
		{name: "a cause for a sent setting does not apply when the request does not send it", cause: sendingLanguages, status: http.StatusUnprocessableEntity, sent: []SentValue{state}, want: false},
		{name: "a cause for a sent state applies when the sent value is in the state", cause: sendingReviewers, status: http.StatusUnprocessableEntity, sent: []SentValue{SendValue(reviewers, someone)}, want: true},
		{name: "a cause for a sent state does not apply when the sent value is not in the state", cause: sendingReviewers, status: http.StatusUnprocessableEntity, sent: []SentValue{SendValue(reviewers, nobody), preventSelfReview}, want: false},
		{name: "a cause for a sent state does not apply when the request does not send the setting", cause: sendingReviewers, status: http.StatusUnprocessableEntity, sent: []SentValue{preventSelfReview}, want: false},
		{name: "a cause for a sent state does not apply to a deployment pattern, which has no value", cause: sendingPolicyState, status: http.StatusUnprocessableEntity, sent: []SentValue{pattern}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cause.Applies(tc.status, tc.sent); got != tc.want {
				t.Errorf("Applies(%d, %+v) = %v, want %v", tc.status, tc.sent, got, tc.want)
			}
		})
	}
}
