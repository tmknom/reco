package execution

import (
	"slices"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestDecideReobservation は、確認の試みのあとに観測し直すか、打ち切るならその理由を、変更の実行の設計の判断で決めることを確かめる。
// 観測し直すのは、反映の遅れで説明できる結果で待ち時間が残るときだけである。
//
//trace:checks FR-010 FR-012
func TestDecideReobservation(t *testing.T) {
	delays := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	cases := []struct {
		name    string
		result  attemptResult
		attempt int
		delays  []time.Duration
		want    reobservation
	}{
		{name: "a result the delay may explain on the first attempt is observed again", result: attemptDelayMayExplain, attempt: 1, delays: delays, want: reobserveAfterDelay},
		{name: "a result the delay may explain on the attempt using the last delay is observed again", result: attemptDelayMayExplain, attempt: 5, delays: delays, want: reobserveAfterDelay},
		{name: "a result the delay may explain after every delay stops at the limit", result: attemptDelayMayExplain, attempt: 6, delays: delays, want: stopLimitReached},
		{name: "a result the delay may explain without planned delays stops as a single observation", result: attemptDelayMayExplain, attempt: 1, delays: nil, want: stopSingleObservation},
		{name: "a confirmed result stops as confirmed", result: attemptConfirmed, attempt: 1, delays: delays, want: stopConfirmed},
		{name: "a result the delay does not explain stops", result: attemptNotExplainedByDelay, attempt: 1, delays: delays, want: stopNotExplainedByDelay},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := decideReobservation(tc.result, tc.attempt, tc.delays); got != tc.want {
				t.Errorf("decideReobservation() = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("undefined attempt result panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("decideReobservation() did not panic")
			}
		}()
		decideReobservation(attemptResult(0), 1, delays)
	})
}

// TestObservationLimit は、観測の回数の上限が、観測し直しを上限で打ち切る試みの番号と一致することを確かめる。
// 進行の知らせが示す上限と、観測し直しの判断が食い違わないためである。
func TestObservationLimit(t *testing.T) {
	for _, delays := range [][]time.Duration{reobservationDelays[:], extendedReobservationDelays[:]} {
		limit := observationLimit(delays)
		if got := decideReobservation(attemptDelayMayExplain, limit, delays); got != stopLimitReached {
			t.Errorf("decideReobservation() at attempt %d of %d delays = %v, want %v", limit, len(delays), got, stopLimitReached)
		}
		if got := decideReobservation(attemptDelayMayExplain, limit-1, delays); got != reobserveAfterDelay {
			t.Errorf("decideReobservation() at attempt %d of %d delays = %v, want %v", limit-1, len(delays), got, reobserveAfterDelay)
		}
	}
}

// TestPreconditionAttempt は、更新直前の試みで、成立しなかった変更前提のうち、先行する更新操作の直前の状態のままのものだけを、反映の遅れで説明できる結果とすることを確かめる (変更の実行の設計)。
//
//trace:checks FR-010
func TestPreconditionAttempt(t *testing.T) {
	cases := []struct {
		name                  string
		check                 PreconditionCheck
		precedingNotReflected bool
		want                  attemptResult
	}{
		{name: "held is confirmed", check: HeldPrecondition(), want: attemptConfirmed},
		{name: "a change while the preceding update is not reflected may be explained by the delay", check: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)), precedingNotReflected: true, want: attemptDelayMayExplain},
		{name: "a change after the preceding update is reflected is not explained by the delay", check: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)), want: attemptNotExplainedByDelay},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := preconditionAttempt(tc.check, tc.precedingNotReflected); got != tc.want {
				t.Errorf("preconditionAttempt() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestConfirmationAttempt は、更新後の試みで、一致しない観測値と反映の遅れで解消し得る観測不能だけを、反映の遅れで説明できる結果とすることを確かめる (変更の実行の設計)。
// 観測不能の理由ごとの分け方は TestReflectionMayResolve が確かめる。
//
//trace:checks FR-012
func TestConfirmationAttempt(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.AllowAutoMerge)
	cases := []struct {
		name         string
		confirmation DesiredStateConfirmation
		want         attemptResult
	}{
		{name: "matched is confirmed", confirmation: ConfirmationMatched(), want: attemptConfirmed},
		{name: "mismatched may be explained by the delay", confirmation: ConfirmationMismatched([]MismatchedSetting{{Unit: unit, Observed: setting.BoolValue(false)}}), want: attemptDelayMayExplain},
		{name: "unavailable for a reason the delay may resolve may be explained by the delay", confirmation: ConfirmationUnavailable(unit, observation.UpperSettingState(setting.ActionsEnabled), setting.BoolValue(true)), want: attemptDelayMayExplain},
		{name: "unavailable for a reason the delay does not resolve is not explained by the delay", confirmation: ConfirmationUnavailable(unit, observation.UnverifiableUnknownValue, setting.BoolValue(true)), want: attemptNotExplainedByDelay},
		{name: "identity mismatch is not explained by the delay", confirmation: ConfirmationIdentityMismatch(), want: attemptNotExplainedByDelay},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := confirmationAttempt(tc.confirmation); got != tc.want {
				t.Errorf("confirmationAttempt() = %v, want %v", got, tc.want)
			}
		})
	}

	unobserved := []struct {
		name         string
		confirmation DesiredStateConfirmation
	}{
		{name: "not checked panics", confirmation: DesiredStateConfirmation{}},
		{name: "observation failure panics", confirmation: ConfirmationObservationFailed(OperationFailure{err: observation.ErrUnexpectedResponse})},
		{name: "undefined outcome panics", confirmation: DesiredStateConfirmation{outcome: ConfirmationOutcome(-1)}},
	}
	for _, tc := range unobserved {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("confirmationAttempt() did not panic")
				}
			}()
			confirmationAttempt(tc.confirmation)
		})
	}
}

// TestReobservationDelaysAfterUpdate は、受け付けたあとの処理が終わるまで反映しない更新操作を含む論理的な設定変更だけ、
// 更新後の観測し直しの待ち時間を延ばした並びにすることを確かめる (変更の実行の設計)。
//
//trace:checks FR-012
func TestReobservationDelaysAfterUpdate(t *testing.T) {
	stateOnly := []configuration.ManagedSetting{{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)}}
	withQuerySuite := append(slices.Clone(stateOnly), configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Desired: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended)})
	defaultSetupChange := func(settings []configuration.ManagedSetting) changeplan.LogicalChange {
		var sent []settingdef.SentValue
		for _, s := range settings {
			sent = append(sent, settingdef.SendValue(s.Unit, s.Desired))
		}
		return changeplan.LogicalChange{ManagedSettings: settings, Operations: []changeplan.UpdateOperation{{Endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultSetupState), SentValues: sent}}}
	}
	cases := []struct {
		name   string
		change changeplan.LogicalChange
		want   []time.Duration
	}{
		{name: "a change awaiting the processing waits up to 128 seconds", change: defaultSetupChange(withQuerySuite), want: extendedReobservationDelays[:]},
		{name: "the default setup state alone keeps the usual delays", change: defaultSetupChange(stateOnly), want: reobservationDelays[:]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reobservationDelaysAfterUpdate(tc.change); !slices.Equal(got, tc.want) {
				t.Errorf("reobservationDelaysAfterUpdate() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestReflectionMayResolve は、観測不能の理由ごとに、GitHub の反映の遅れで解消し得るかを確かめる (変更の実行の設計)。
//
//trace:checks FR-012
func TestReflectionMayResolve(t *testing.T) {
	cases := []struct {
		name   string
		reason observation.UnavailableReason
		want   bool
	}{
		{name: "actions disabled may resolve after enabling actions", reason: observation.UpperSettingState(setting.ActionsEnabled), want: true},
		{name: "not in use may resolve after selecting the policy", reason: observation.UpperSettingState(setting.AllowedActions), want: true},
		{name: "absent environment may resolve after creating it", reason: observation.ParentExistence(setting.EnvironmentResource), want: true},
		{name: "default setup not configured may resolve after configuring it", reason: observation.UpperSettingState(setting.DefaultSetupState), want: true},
		{name: "existence unknown may resolve once the created resource is listed", reason: observation.UnverifiableExistenceUnknown, want: true},
		{name: "public repository does not resolve", reason: observation.RepositoryVisibility(repository.VisibilityPublic), want: false},
		{name: "private repository does not resolve", reason: observation.RepositoryVisibility(repository.VisibilityPrivate), want: false},
		{name: "uninterpreted parts do not resolve", reason: observation.UnverifiableUninterpretedParts, want: false},
		{name: "unknown value does not resolve", reason: observation.UnverifiableUnknownValue, want: false},
		{name: "value not returned does not resolve", reason: observation.UnverifiableNotReturned, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reflectionMayResolve(tc.reason); got != tc.want {
				t.Errorf("reflectionMayResolve(%v) = %v, want %v", tc.reason, got, tc.want)
			}
		})
	}

	undefined := []struct {
		name   string
		reason observation.UnavailableReason
	}{
		{name: "no reason panics", reason: nil},
		{name: "undefined unverifiable reason panics", reason: observation.UnverifiableReason(0)},
	}
	for _, tc := range undefined {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("reflectionMayResolve() did not panic")
				}
			}()
			reflectionMayResolve(tc.reason)
		})
	}
}
