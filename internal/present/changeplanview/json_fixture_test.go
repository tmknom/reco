package changeplanview

import (
	"encoding/json"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../../docs/spec/json-output.schema.json"

func strictRepositoryPlan(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	return jsonoutputtest.Strict(t, schemaPath, map[string]any{"$ref": "#/$defs/repository_plan"})
}

// repositoryPlanJSON は、管理設定の計画 settings だけを持つ owner/repo の計画を JSON 表現にし、JSON にして読み戻した値を返す。
// 変更予定の一部を作る関数のテストが、その計画の出力全体をスキーマで読むために使う。
func repositoryPlanJSON(t *testing.T, settings ...changeplan.SettingPlan) any {
	t.Helper()
	p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}}}
	return jsonValue(t, RepositoryPlans(p)[0])
}

// jsonValue は、v を JSON にして読み戻した値を返す。JSON での形 (省くフィールド、[] と省略の違い) を、Go の型によらずに比べるために使う。
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return decodeJSON(t, string(data))
}

func decodeJSON(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("decode %s: %v", s, err)
	}
	return v
}

// applicabilityOfPlan は、変更予定 s の判断が持つ適用可能性を返す。
func applicabilityOfPlan(s changeplan.SettingPlan) changeplan.Applicability {
	a, _ := s.Judgment.Applicability()
	return a
}
