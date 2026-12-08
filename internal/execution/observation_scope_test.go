package execution

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestScopeBeforeUpdate は、更新直前の観測の範囲を、更新操作の宛先と基準の管理の単位、期待状態の管理の単位、更新エンドポイントで観測する設定から導き、
// Environment の削除の宛先を削除で失われるものまで読み、存在を予定したブランチを名指す規則を確かめる。
// 管理の単位から範囲を作る規則は observation.ScopeOf のテストが確かめるため、期待値も observation.ScopeOf で作る。
//
//trace:checks INV-004 FR-012
func TestScopeBeforeUpdate(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	productionExistence := setting.EnvironmentUnit(production)
	stagingPolicy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging)
	allowAutoMerge := setting.RepositorySettingUnit(setting.AllowAutoMerge)
	// repositoryEndpointAreas は、リポジトリの更新エンドポイントで観測する設定の領域。
	repositoryEndpointAreas := []setting.Area{setting.AreaGeneral, setting.AreaSecretScanning}
	cases := []struct {
		name   string
		change changeplan.LogicalChange
		want   observation.Scope
	}{
		{
			name:   "repository setting change reads the areas at its endpoint and names no repository resource",
			change: allowAutoMergeChange(),
			want:   observation.ScopeOf([]setting.Unit{allowAutoMerge}).WithAreas(repositoryEndpointAreas...),
		},
		{
			// 変更前提で宣言したブランチの存在を確かめるため、更新直前の観測がそれを読む
			name:   "default branch change names the branch anticipated to exist",
			change: defaultBranchChange("main", "develop"),
			want:   observation.ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.DefaultBranch)}).WithAreas(repositoryEndpointAreas...).WithBranch("develop"),
		},
		{
			// 削除の変更前提が比べる変数と Secret の一覧は、削除で失われるものまで読む Environment にしか読まれない
			name:   "environment deletion reads the destination up to what its deletion loses",
			change: environmentDeletionChange(t, "production", deletableEnvironment(7, "production")),
			want:   observation.ScopeOf([]setting.Unit{productionExistence}).WithEnvironmentDeletionLosses(production),
		},
		{
			// どの変更予定にも生じない組。更新操作の宛先の Environment を、期待状態に頼らずに読むことを確かめる
			name: "environment of an update destination is named without its precondition bases and desired state",
			change: func() changeplan.LogicalChange {
				change := creationChange(t, "production")
				change.Operations[0].PreconditionBases = nil
				change.ManagedSettings = nil
				return change
			}(),
			want: observation.ScopeOf([]setting.Unit{productionExistence}),
		},
		{
			// どの変更予定にも生じない組。関係する現在値の Environment を読まないと、変更前提で個別パターンを比べられないことを確かめる
			name:   "environment of a precondition basis is also named",
			change: singleUpdate(setting.AllowAutoMerge, setting.BoolValue(true), []changeplan.PreconditionBasis{{Unit: stagingPolicy, AnticipatedValue: changeplan.AnticipateValue(modeValue(setting.DeploymentBranchPolicyAll))}}),
			want:   observation.ScopeOf([]setting.Unit{allowAutoMerge, stagingPolicy}).WithAreas(repositoryEndpointAreas...),
		},
		{
			// どの変更予定にも生じない組。期待状態の Environment を読まないと、更新後に個別パターンを比べられないことを確かめる
			name: "environment of a desired setting is also named",
			change: func() changeplan.LogicalChange {
				change := allowAutoMergeChange()
				change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: stagingPolicy, Desired: modeValue(setting.DeploymentBranchPolicyAll)})
				return change
			}(),
			want: observation.ScopeOf([]setting.Unit{allowAutoMerge, stagingPolicy}).WithAreas(repositoryEndpointAreas...),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scopeBeforeUpdate(tc.change); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("scopeBeforeUpdate() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestScopeAfterUpdate は、更新後の観測で、Environment の削除の宛先をリポジトリリソースごとの読み取りの範囲から外し、設定の領域は残し、
// ほかは更新直前の観測と同じ管理の単位から範囲を作ることを確かめる。
// 削除の期待状態は一覧での存在だけで確かめるため、一覧の反映が遅れて残った Environment の中を読み、404 を観測の失敗にしないため。
//
//trace:checks INV-004 FR-012
func TestScopeAfterUpdate(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	productionExistence := setting.EnvironmentUnit(production)
	stagingPolicy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging)
	cases := []struct {
		name   string
		change changeplan.LogicalChange
		want   observation.Scope
	}{
		{
			// Environments の領域を外すと一覧を読まず、削除の期待状態を確かめられない
			name:   "environment deletion keeps the environments area but reads neither the destination nor what its deletion loses",
			change: environmentDeletionChange(t, "production", deletableEnvironment(7, "production")),
			want:   observation.ScopeOf([]setting.Unit{productionExistence}).WithoutResourceReadsOf(production),
		},
		{
			// どの変更予定にも生じない組。削除の宛先と別の Environment は、更新直前と同じく読むことを確かめる
			name: "environment other than the deletion destination is still named",
			change: func() changeplan.LogicalChange {
				change := environmentDeletionChange(t, "production", deletableEnvironment(7, "production"))
				change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: stagingPolicy, Desired: modeValue(setting.DeploymentBranchPolicyAll)})
				return change
			}(),
			want: observation.ScopeOf([]setting.Unit{productionExistence, stagingPolicy}).WithoutResourceReadsOf(production),
		},
		{
			name:   "change other than an environment deletion names the same as before the update",
			change: creationWithPatternsChange(t, "production", selectedPolicy(branchPattern("main"))),
			want:   observation.ScopeOf([]setting.Unit{productionExistence}),
		},
		{
			// 期待状態はデフォルトブランチの設定の値で確かめるため、ブランチの存在は読まない
			name:   "default branch change does not name the branch after the update",
			change: defaultBranchChange("main", "develop"),
			want:   observation.ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.DefaultBranch)}).WithAreas(setting.AreaGeneral, setting.AreaSecretScanning),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scopeAfterUpdate(tc.change); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("scopeAfterUpdate() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestEndpointAreas は、更新操作の更新エンドポイントで観測する設定の領域を返す規則を確かめる。
// 読まないと、比べる変更対象外の設定の観測値が観測結果にない。
func TestEndpointAreas(t *testing.T) {
	cases := []struct {
		name    string
		change  changeplan.LogicalChange
		want    []setting.Area
		notWant []setting.Area
	}{
		{
			// General と Secret scanning は同じ更新エンドポイントの設定である
			name:   "general change returns the general and secret scanning areas",
			change: allowAutoMergeChange(),
			want:   []setting.Area{setting.AreaGeneral, setting.AreaSecretScanning},
		},
		{
			name:   "bundled merge method change returns the general and secret scanning areas",
			change: mergeMethodSwapChange(t),
			want:   []setting.Area{setting.AreaGeneral, setting.AreaSecretScanning},
		},
		{
			name:    "workflow permissions change does not return the secret scanning area",
			change:  defaultWorkflowPermissionsChange(),
			want:    []setting.Area{setting.AreaWorkflowPermissions},
			notWant: []setting.Area{setting.AreaSecretScanning},
		},
		{
			name:   "environment creation returns the environments area",
			change: creationChange(t, "production"),
			want:   []setting.Area{setting.AreaEnvironments},
		},
		{
			// 更新エンドポイントを引かない更新操作は、比べる設定の領域を加えない
			name:    "repository variable change returns no area",
			change:  variableValueChange(t, "REGION", "eu", "us"),
			notWant: setting.Areas(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := endpointAreas(tc.change)
			for _, area := range tc.want {
				if !slices.Contains(got, area) {
					t.Errorf("endpointAreas() = %v, want it to contain %v", got, area)
				}
			}
			for _, area := range tc.notWant {
				if slices.Contains(got, area) {
					t.Errorf("endpointAreas() = %v, want it not to contain %v", got, area)
				}
			}
		})
	}
}
