package changeplan

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-007
func TestResumedSettings(t *testing.T) {
	enabled := func(observed, desired bool, result ReconciliationResult) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: github.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Result: result}
	}
	disabled := github.Unavailable[setting.Value](github.UnavailableActionsDisabled)
	shaPinningRequired := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: disabled, Desired: setting.BoolValue(true), Result: NotComparable}
	localOnly := setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)
	enablingPolicy := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: localOnly, Result: NotComparable}
	policyMismatch := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Desired: localOnly, Result: Mismatch,
	}
	cases := []struct {
		name       string
		reconciled reconciledSetting
		settings   []reconciledSetting
		want       []setting.Key
	}{
		{
			name:       "reenabling actions alone resumes with the policy, the criteria, and sha_pinning_required",
			reconciled: enabled(false, true, Mismatch), settings: []reconciledSetting{enabled(false, true, Mismatch)},
			want: []setting.Key{setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired},
		},
		{
			name:       "reenabling actions with sha_pinning_required declared does not list it",
			reconciled: enabled(false, true, Mismatch), settings: []reconciledSetting{enabled(false, true, Mismatch), shaPinningRequired},
			want: []setting.Key{setting.AllowedActions, setting.SelectedActions},
		},
		{
			name:       "policy enabling actions resumes with sha_pinning_required only",
			reconciled: enablingPolicy, settings: []reconciledSetting{enablingPolicy},
			want: []setting.Key{setting.SHAPinningRequired},
		},
		{
			name:       "policy enabling actions with sha_pinning_required declared has no resumed settings",
			reconciled: enablingPolicy, settings: []reconciledSetting{enablingPolicy, shaPinningRequired},
		},
		{name: "policy change on enabled actions has no resumed settings", reconciled: policyMismatch, settings: []reconciledSetting{policyMismatch}},
		{name: "disabling actions has no resumed settings", reconciled: enabled(true, false, Mismatch), settings: []reconciledSetting{enabled(true, false, Mismatch)}},
		{name: "enabled already true has no resumed settings", reconciled: enabled(true, true, Match), settings: []reconciledSetting{enabled(true, true, Match)}},
		{
			name:       "another setting from false to true has no resumed settings",
			reconciled: reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resumedSettings(tc.reconciled, tc.settings); !slices.Equal(got, tc.want) {
				t.Errorf("resumedSettings() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestResumesDefaultSetup は、Actions を有効にする変更予定のうち、公開リポジトリで Default setup の状態を宣言していないものだけが、
// 無効にする前に構成済みだった Default setup の再開を添えることを確かめる (Actions の設計の適用可能性と副作用)。
//
//trace:checks FR-007
func TestResumesDefaultSetup(t *testing.T) {
	observedState := func(state github.SettingObservation[setting.CodeScanningDefaultSetupState]) github.ObservationResult {
		return github.ObservationResult{CodeScanningDefaultSetup: &github.CodeScanningDefaultSetup{State: state}}
	}
	public := observedState(github.Observed(setting.CodeScanningDefaultSetupNotConfigured))
	private := observedState(github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailablePrivateRepository))
	enabled := func(observed, desired bool, result ReconciliationResult) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: github.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Result: result}
	}
	enablingPolicy := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled),
		Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), Result: NotComparable,
	}
	declaredState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: github.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)),
		Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured), Result: Match,
	}
	cases := []struct {
		name       string
		reconciled reconciledSetting
		declared   []reconciledSetting
		observed   github.ObservationResult
		want       bool
	}{
		{name: "reenabling actions on a public repository resumes the default setup", reconciled: enabled(false, true, Mismatch), observed: public, want: true},
		{name: "policy enabling actions on a public repository resumes the default setup", reconciled: enablingPolicy, observed: public, want: true},
		{name: "reenabling actions on a private repository does not resume the default setup", reconciled: enabled(false, true, Mismatch), observed: private},
		{name: "reenabling actions with the default setup state declared does not resume it", reconciled: enabled(false, true, Mismatch), declared: []reconciledSetting{declaredState}, observed: public},
		{name: "disabling actions does not resume the default setup", reconciled: enabled(true, false, Mismatch), observed: public},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resumesDefaultSetup(tc.reconciled, append([]reconciledSetting{tc.reconciled}, tc.declared...), tc.observed); got != tc.want {
				t.Errorf("resumesDefaultSetup() = %t, want %t", got, tc.want)
			}
		})
	}
}
