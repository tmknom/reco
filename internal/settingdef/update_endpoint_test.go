package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestUpdateEndpoint_Constructors は、リポジトリリソースを宛先とする更新エンドポイントが、種類と宛先のリポジトリリソースを持つことを確かめる。
func TestUpdateEndpoint_Constructors(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	ruleset := mustRulesetName(t, "main")
	repositoryVariable := setting.RepositoryVariableUnit(mustVariableName(t, "TOKEN"))
	environmentVariable := setting.EnvironmentVariableUnit(staging, mustVariableName(t, "TOKEN"))
	cases := []struct {
		name     string
		endpoint UpdateEndpoint
		kind     UpdateEndpointKind
		resource setting.Unit
	}{
		{name: "environment", endpoint: EnvironmentEndpoint(staging), kind: EndpointEnvironment, resource: setting.EnvironmentUnit(staging)},
		{name: "environment deletion", endpoint: EnvironmentDeletionEndpoint(staging), kind: EndpointEnvironmentDeletion, resource: setting.EnvironmentUnit(staging)},
		{name: "deployment pattern addition", endpoint: DeploymentPatternAdditionEndpoint(staging), kind: EndpointDeploymentPatternAddition, resource: setting.EnvironmentUnit(staging)},
		{name: "deployment pattern removal", endpoint: DeploymentPatternRemovalEndpoint(staging), kind: EndpointDeploymentPatternRemoval, resource: setting.EnvironmentUnit(staging)},
		{name: "repository variable creation", endpoint: VariableCreationEndpoint(repositoryVariable), kind: EndpointRepositoryVariableCreation, resource: repositoryVariable},
		{name: "repository variable value update", endpoint: VariableValueUpdateEndpoint(repositoryVariable), kind: EndpointRepositoryVariableValueUpdate, resource: repositoryVariable},
		{name: "repository variable deletion", endpoint: VariableDeletionEndpoint(repositoryVariable), kind: EndpointRepositoryVariableDeletion, resource: repositoryVariable},
		{name: "environment variable creation", endpoint: VariableCreationEndpoint(environmentVariable), kind: EndpointEnvironmentVariableCreation, resource: environmentVariable},
		{name: "environment variable value update", endpoint: VariableValueUpdateEndpoint(environmentVariable), kind: EndpointEnvironmentVariableValueUpdate, resource: environmentVariable},
		{name: "environment variable deletion", endpoint: VariableDeletionEndpoint(environmentVariable), kind: EndpointEnvironmentVariableDeletion, resource: environmentVariable},
		{name: "ruleset creation", endpoint: RulesetCreationEndpoint(ruleset), kind: EndpointRulesetCreation, resource: setting.RulesetUnit(ruleset)},
		{name: "ruleset value update", endpoint: RulesetValueUpdateEndpoint(ruleset), kind: EndpointRulesetValueUpdate, resource: setting.RulesetUnit(ruleset)},
		{name: "ruleset deletion", endpoint: RulesetDeletionEndpoint(ruleset), kind: EndpointRulesetDeletion, resource: setting.RulesetUnit(ruleset)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.endpoint.Kind(); got != tc.kind {
				t.Errorf("Kind() = %d, want %d", got, tc.kind)
			}
			if got, ok := tc.endpoint.Resource(); !ok || got != tc.resource {
				t.Errorf("Resource() = (%v, %t), want (%v, true)", got, ok, tc.resource)
			}
		})
	}
}

// TestVariableEndpoints_NotVariable は、変数でない管理の単位からは変数の更新エンドポイントを作れずに止まることを確かめる。
// 変数の種類は単位の形で決まるため、ほかの形を受けると宛先のない更新エンドポイントになる。
func TestVariableEndpoints_NotVariable(t *testing.T) {
	constructors := map[string]func(setting.Unit) UpdateEndpoint{
		"creation":     VariableCreationEndpoint,
		"value update": VariableValueUpdateEndpoint,
		"deletion":     VariableDeletionEndpoint,
	}
	for name, constructor := range constructors {
		t.Run(name+" panics", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("did not panic for an environment")
				}
			}()
			_ = constructor(setting.EnvironmentUnit(mustEnvironmentName(t, "staging")))
		})
	}
}

// TestUpdateEndpoint_Resource は、リポジトリ設定の更新エンドポイントが宛先のリポジトリリソースを持たないことを確かめる。
func TestUpdateEndpoint_Resource(t *testing.T) {
	if got, ok := (UpdateEndpoint{kind: EndpointRepository}).Resource(); ok {
		t.Errorf("Resource() = (%v, true), want false", got)
	}
}

// TestUpdateEndpoint_Same は、同じ更新エンドポイントかの判定が、種類と、宛先のリポジトリリソースの同一性に従うことを確かめる。
//
//trace:checks INV-001 FR-012
func TestUpdateEndpoint_Same(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	variable := setting.RepositoryVariableUnit(mustVariableName(t, "TOKEN"))
	d := All()
	cases := []struct {
		name string
		a, b UpdateEndpoint
		want bool
	}{
		{name: "environments whose names differ only in case are the same", a: EnvironmentEndpoint(staging), b: EnvironmentEndpoint(mustEnvironmentName(t, "Staging")), want: true},
		{name: "different environments are different", a: EnvironmentEndpoint(staging), b: EnvironmentEndpoint(mustEnvironmentName(t, "production")), want: false},
		{name: "put and pattern addition of the same environment are different", a: EnvironmentEndpoint(staging), b: DeploymentPatternAdditionEndpoint(staging), want: false},
		{name: "repository endpoint looked up from different settings is the same", a: d.UpdateEndpointOf(setting.HasWiki), b: d.UpdateEndpointOf(setting.SecretScanningEnabled), want: true},
		{name: "different repository endpoints are different", a: d.UpdateEndpointOf(setting.HasWiki), b: d.UpdateEndpointOf(setting.Topics), want: false},
		{name: "creation and value update of the same variable are different", a: VariableCreationEndpoint(variable), b: VariableValueUpdateEndpoint(variable), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.Same(tc.b); got != tc.want {
				t.Errorf("Same() = %t, want %t", got, tc.want)
			}
		})
	}
}
