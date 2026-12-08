package observationview

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestEncodeRule_UndefinedRuleTypePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("encodeRule() did not panic")
		}
	}()
	// setting の外からは、ゼロ値だけが定義にないルール型のルールになる
	encodeRule(setting.RulesetRule{})
}
