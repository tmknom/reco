package changeplan

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-007
func TestResumedSettings(t *testing.T) {
	enabled := func(observed, desired bool, result ReconciliationResult) SettingPlan {
		return SettingPlan{Unit: setting.Unit{Key: setting.ActionsEnabled}, Observed: github.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Result: result}
	}
	disabled := github.Unavailable[setting.Value](github.UnavailableActionsDisabled)
	shaPinningRequired := SettingPlan{Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: disabled, Desired: setting.BoolValue(true), Result: NotComparable}
	localOnly := setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)
	enablingPolicy := SettingPlan{Unit: setting.Unit{Key: setting.AllowedActions}, Observed: disabled, Desired: localOnly, Result: NotComparable}
	policyMismatch := SettingPlan{
		Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Desired: localOnly, Result: Mismatch,
	}
	cases := []struct {
		name     string
		plan     SettingPlan
		settings []SettingPlan
		want     []setting.Key
	}{
		{
			name: "reenabling actions alone resumes with the policy, the criteria, and sha_pinning_required",
			plan: enabled(false, true, Mismatch), settings: []SettingPlan{enabled(false, true, Mismatch)},
			want: []setting.Key{setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired},
		},
		{
			name: "reenabling actions with sha_pinning_required declared does not list it",
			plan: enabled(false, true, Mismatch), settings: []SettingPlan{enabled(false, true, Mismatch), shaPinningRequired},
			want: []setting.Key{setting.AllowedActions, setting.SelectedActions},
		},
		{
			name: "policy enabling actions resumes with sha_pinning_required only",
			plan: enablingPolicy, settings: []SettingPlan{enablingPolicy},
			want: []setting.Key{setting.SHAPinningRequired},
		},
		{
			name: "policy enabling actions with sha_pinning_required declared has no resumed settings",
			plan: enablingPolicy, settings: []SettingPlan{enablingPolicy, shaPinningRequired},
		},
		{name: "policy change on enabled actions has no resumed settings", plan: policyMismatch, settings: []SettingPlan{policyMismatch}},
		{name: "disabling actions has no resumed settings", plan: enabled(true, false, Mismatch), settings: []SettingPlan{enabled(true, false, Mismatch)}},
		{name: "enabled already true has no resumed settings", plan: enabled(true, true, Match), settings: []SettingPlan{enabled(true, true, Match)}},
		{
			name: "another setting from false to true has no resumed settings",
			plan: SettingPlan{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resumedSettings(tc.plan, github.ObservationResult{}, tc.settings, ArchiveTransitionRemainsUnarchived); !slices.Equal(got, tc.want) {
				t.Errorf("resumedSettings() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestResumedSettings_Unarchive は、アーカイブの遷移が解除するとき、アーカイブ状態の変更予定に、アーカイブのあいだ止まる設定のうち、計画時にアーカイブのために観測できず、
// 宣言していないものを、表の並びで再開する設定として添えることを確かめる (General の設計の適用可能性と副作用)。
//
//trace:checks FR-007
func TestResumedSettings_Unarchive(t *testing.T) {
	archivedReason := github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableArchivedRepository)
	observation := func(pushProtection github.SettingObservation[bool]) github.ObservationResult {
		return github.ObservationResult{
			Dependabot:     &github.Dependabot{Alerts: github.Unavailable[bool](github.UnavailableArchivedRepository), SecurityUpdates: archivedReason},
			SecretScanning: &github.SecretScanning{Enabled: github.Observed(true), PushProtection: pushProtection},
		}
	}
	unarchive := newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(true)), setting.BoolValue(false))
	archive := newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(false)), setting.BoolValue(true))
	declaredAlerts := newSettingPlan(setting.Unit{Key: setting.DependabotAlerts}, github.Unavailable[setting.Value](github.UnavailableArchivedRepository), setting.BoolValue(true))
	hasIssues := newSettingPlan(setting.Unit{Key: setting.HasIssues}, github.Observed(setting.BoolValue(false)), setting.BoolValue(true))
	cases := []struct {
		name       string
		plan       SettingPlan
		transition ArchiveTransition
		observed   github.ObservationResult
		settings   []SettingPlan
		want       []setting.Key
	}{
		{
			name: "unarchiving a public repository resumes the three settings stopped while archived", transition: ArchiveTransitionUnarchive,
			plan: unarchive, observed: observation(github.Unavailable[bool](github.UnavailableArchivedRepository)), settings: []SettingPlan{unarchive},
			want: []setting.Key{setting.DependabotAlerts, setting.DependabotSecurityUpdates, setting.RepositoryPushProtection},
		},
		{
			name: "unarchiving a private repository does not resume push protection unavailable because the repository is private", transition: ArchiveTransitionUnarchive,
			plan: unarchive, observed: observation(github.Unavailable[bool](github.UnavailablePrivateRepository)), settings: []SettingPlan{unarchive},
			want: []setting.Key{setting.DependabotAlerts, setting.DependabotSecurityUpdates},
		},
		{
			name: "unarchiving without reading secret scanning resumes the three settings", transition: ArchiveTransitionUnarchive,
			plan: unarchive, observed: github.ObservationResult{General: github.General{Archived: true}}, settings: []SettingPlan{unarchive},
			want: []setting.Key{setting.DependabotAlerts, setting.DependabotSecurityUpdates, setting.RepositoryPushProtection},
		},
		{
			name: "unarchiving with dependabot_alerts declared does not list it", transition: ArchiveTransitionUnarchive,
			plan: unarchive, observed: observation(github.Unavailable[bool](github.UnavailableArchivedRepository)), settings: []SettingPlan{unarchive, declaredAlerts},
			want: []setting.Key{setting.DependabotSecurityUpdates, setting.RepositoryPushProtection},
		},
		{
			name: "another change while unarchiving has no resumed settings", transition: ArchiveTransitionUnarchive,
			plan: hasIssues, observed: observation(github.Unavailable[bool](github.UnavailableArchivedRepository)), settings: []SettingPlan{hasIssues, unarchive},
		},
		{
			name: "matched archived false has no resumed settings", transition: ArchiveTransitionRemainsUnarchived,
			plan:     newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(false)), setting.BoolValue(false)),
			observed: github.ObservationResult{SecretScanning: &github.SecretScanning{Enabled: github.Observed(true), PushProtection: github.Observed(true)}},
		},
		{
			name: "archiving has no resumed settings", transition: ArchiveTransitionArchive,
			plan: archive, observed: github.ObservationResult{}, settings: []SettingPlan{archive},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resumedSettings(tc.plan, tc.observed, tc.settings, tc.transition); !slices.Equal(got, tc.want) {
				t.Errorf("resumedSettings() = %v, want %v", got, tc.want)
			}
		})
	}
}
