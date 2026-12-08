package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func mustEnvironmentName(t *testing.T, s string) setting.EnvironmentName {
	t.Helper()
	name, err := setting.ParseEnvironmentName(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mustVariableName(t *testing.T, s string) setting.VariableName {
	t.Helper()
	name, err := setting.ParseVariableName(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mustRulesetName(t *testing.T, s string) setting.RulesetName {
	t.Helper()
	name, err := setting.ParseRulesetName(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}
