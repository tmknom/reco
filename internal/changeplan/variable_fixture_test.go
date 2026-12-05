package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func mustVariableName(t *testing.T, name string) setting.VariableName {
	t.Helper()
	variable, err := setting.ParseVariableName(name)
	if err != nil {
		t.Fatalf("ParseVariableName(%q) error = %v", name, err)
	}
	return variable
}

func variableUnit(t *testing.T, name string) setting.Unit {
	t.Helper()
	return setting.RepositoryVariableUnit(mustVariableName(t, name))
}

func environmentVariableUnit(environment setting.EnvironmentName, name setting.VariableName) setting.Unit {
	return setting.EnvironmentVariableUnit(environment, name)
}
