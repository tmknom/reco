package changeplanview

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// environmentDeletedValueLines は、Environment の削除の変更予定 s が失う値を、Environment の中の設定ごとに管理の単位の並びで1行ずつ返す。
// 値の表記は、同じ設定の変更予定の現在値と同じにする。
// 失われる値を持たない計画は空を返す。
func environmentDeletedValueLines(s changeplan.SettingPlan) string {
	if s.EnvironmentDeletionLoss == nil {
		return ""
	}
	values := environmentDeletedValues(s.EnvironmentDeletionLoss.DeletedValue)
	var b strings.Builder
	for _, key := range setting.EnvironmentSettingUnits() {
		fmt.Fprintf(&b, "    %s: %s\n", key.DeclaredKeyName(), ValueText(key, values.of(key)))
	}
	return b.String()
}

// environmentVariablesText は、削除で一緒に消える変数を、二重引用符で囲んでエスケープした名前と値の並びで返す。
// 名前も値も利用者か GitHub が決める文字列のため、改行や制御文字が変更計画の行を偽装しないようにする。
func environmentVariablesText(variables []observation.Variable) string {
	texts := make([]string, len(variables))
	for i, v := range variables {
		texts[i] = strconv.Quote(v.Name) + ": " + strconv.Quote(v.Value)
	}
	return strings.Join(texts, ", ")
}

// environmentSecretsText は、削除で一緒に消える Secret を、二重引用符で囲んでエスケープした名前の並びで返す。
func environmentSecretsText(secrets []observation.EnvironmentSecret) string {
	texts := make([]string, len(secrets))
	for i, secret := range secrets {
		texts[i] = strconv.Quote(secret.Name)
	}
	return strings.Join(texts, ", ")
}
