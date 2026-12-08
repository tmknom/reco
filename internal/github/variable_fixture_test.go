package github

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func mustVariableName(t *testing.T, s string) setting.VariableName {
	t.Helper()
	name, err := setting.ParseVariableName(s)
	if err != nil {
		t.Fatalf("ParseVariableName(%q) error = %v", s, err)
	}
	return name
}

// repositoryVariable は、名前 name の Repository Variable の管理の単位を返す。
func repositoryVariable(t *testing.T, name string) setting.Unit {
	t.Helper()
	return setting.RepositoryVariableUnit(mustVariableName(t, name))
}

// environmentVariable は、名前 environment の Environment に属する、名前 name の Environment Variable の管理の単位を返す。
func environmentVariable(t *testing.T, environment, name string) setting.Unit {
	t.Helper()
	return setting.EnvironmentVariableUnit(mustEnvironmentName(t, environment), mustVariableName(t, name))
}
