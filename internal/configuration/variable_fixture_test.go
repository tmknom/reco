package configuration

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func mustVariableName(t *testing.T, name string) setting.VariableName {
	t.Helper()
	variableName, err := setting.ParseVariableName(name)
	if err != nil {
		t.Fatalf("ParseVariableName(%q) error = %v", name, err)
	}
	return variableName
}
