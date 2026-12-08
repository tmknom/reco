package plan

import (
	"errors"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../docs/spec/json-output.schema.json"

var errWrite = errors.New("write failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

// shaPinningUnresolved は、Actions が無効で sha_pinning_required を変えられないことによる適用不能の判断を、設定の定義の取得条件から返す。
func shaPinningUnresolved() changeplan.Applicability {
	c, _ := settingdef.All().UpperStateRetrievalOf(setting.SHAPinningRequired)
	return changeplan.NotApplicableUnresolvedCondition(c)
}

func mustReference(t *testing.T, name string) repository.Reference {
	t.Helper()
	reference, err := repository.ParseReference(name)
	if err != nil {
		t.Fatalf("ParseReference(%q) error = %v", name, err)
	}
	return reference
}
