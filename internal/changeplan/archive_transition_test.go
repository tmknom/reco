package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestArchiveTransitionOf は、計画時に観測したアーカイブ状態と archived の宣言から、アーカイブの遷移を一つ決めることを確かめる (General の設計の設定と管理の単位)。
//
//trace:checks FR-006 INV-001
func TestArchiveTransitionOf(t *testing.T) {
	archivedPlan := func(observed, desired bool) SettingPlan {
		return newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	hasIssues := newSettingPlan(setting.Unit{Key: setting.HasIssues}, github.Observed(setting.BoolValue(false)), setting.BoolValue(true))
	cases := []struct {
		name     string
		archived bool
		settings []SettingPlan
		want     ArchiveTransition
	}{
		{name: "repository not archived without archived declared remains unarchived", archived: false, settings: []SettingPlan{hasIssues}, want: ArchiveTransitionRemainsUnarchived},
		{name: "repository not archived with archived false matched remains unarchived", archived: false, settings: []SettingPlan{hasIssues, archivedPlan(false, false)}, want: ArchiveTransitionRemainsUnarchived},
		{name: "repository not archived with archived true declared is archived", archived: false, settings: []SettingPlan{archivedPlan(false, true)}, want: ArchiveTransitionArchive},
		{name: "archived repository without archived declared remains archived", archived: true, settings: []SettingPlan{hasIssues}, want: ArchiveTransitionRemainsArchived},
		{name: "archived repository with archived true matched remains archived", archived: true, settings: []SettingPlan{archivedPlan(true, true)}, want: ArchiveTransitionRemainsArchived},
		{name: "archived repository with archived false declared is unarchived", archived: true, settings: []SettingPlan{hasIssues, archivedPlan(true, false)}, want: ArchiveTransitionUnarchive},
		// 手で組み立てた計画が観測したアーカイブ状態を持たなくても、宣言した計画と食い違う遷移にしない
		{name: "declared archived change decides the transition by its reconciliation result", archived: false, settings: []SettingPlan{archivedPlan(true, false)}, want: ArchiveTransitionUnarchive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := archiveTransitionOf(tc.settings, tc.archived); got != tc.want {
				t.Errorf("archiveTransitionOf() = %d, want %d", got, tc.want)
			}
		})
	}
}
