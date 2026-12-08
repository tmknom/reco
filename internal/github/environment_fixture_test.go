package github

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// secretUpdatedAt は、environmentSecretsBody が返す updated_at。
const secretUpdatedAt = "2026-01-02T03:04:05Z" //nolint:gosec // G101: Secret の更新日時で、認証情報ではない

// unprotectedEnvironment は、保護ルールのない Environment の保護設定の観測結果。
// 観測は保護ルールがなければ、担当者の集合を空集合、自己承認の禁止を偽、待機時間を 0 の観測値にする。
func unprotectedEnvironment() observation.EnvironmentProtection {
	return observation.EnvironmentProtection{WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false)}
}

// environmentSecretsBody は、Environment Secret の一覧の1ページの応答本文を返す。total は全件数で、このページの要素数とは限らない。
// 要素は GitHub と同じく name、created_at、updated_at を持ち、updated_at は secretUpdatedAt にする。
func environmentSecretsBody(total int, names ...string) string {
	elements := make([]string, len(names))
	for i, name := range names {
		elements[i] = fmt.Sprintf(`{"name": %q, "created_at": "2026-01-01T00:00:00Z", "updated_at": %q}`, name, secretUpdatedAt)
	}
	return fmt.Sprintf(`{"total_count": %d, "secrets": [%s]}`, total, strings.Join(elements, ", "))
}

func mustEnvironmentName(t *testing.T, s string) setting.EnvironmentName {
	t.Helper()
	name, err := setting.ParseEnvironmentName(s)
	if err != nil {
		t.Fatalf("ParseEnvironmentName(%q) error = %v", s, err)
	}
	return name
}

// destination は、更新要求のテストの宛先を名前から作る。宛先を作る規則は TestEnvironmentDestinationOf が確かめる。
func destination(name string) environmentDestination {
	return environmentDestination{name: name}
}

// sendEnvironmentPresent は、名前 name の Environment が存在することを送る値を作る。
func sendEnvironmentPresent(t *testing.T, name string) settingdef.SentValue {
	t.Helper()
	return settingdef.SendValue(setting.EnvironmentUnit(mustEnvironmentName(t, name)), setting.Present())
}

// sendEnvironmentSetting は、名前 name の Environment の中の設定 key を value にする送る値を作る。
func sendEnvironmentSetting(t *testing.T, name string, key setting.Key, value setting.Value) settingdef.SentValue {
	t.Helper()
	return settingdef.SendValue(setting.EnvironmentSettingUnit(key, mustEnvironmentName(t, name)), value)
}

// sendDeploymentPattern は、名前 name の Environment のデプロイ元制限に個別パターン pattern を加えるか取り除く送る値を作る。
func sendDeploymentPattern(t *testing.T, name string, pattern setting.DeploymentPattern) settingdef.SentValue {
	t.Helper()
	return settingdef.SendDeploymentPattern(setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, name)), pattern)
}

// modeValue は、個別パターンを持たない方式 mode のデプロイ元制限の値を作る。
func modeValue(mode setting.DeploymentBranchPolicyMode) setting.Value {
	return setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(mode))
}

// inEnvironmentWithPattern は、名前 name の Environment が、ID が id の個別パターン pattern を持って存在する観測を材料にした宛先を返す。
func inEnvironmentWithPattern(name string, pattern setting.DeploymentPattern, id observation.DeploymentPatternID) UpdateDestination {
	environment := observation.Environment{ID: 7, Name: name, DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected)}.
		WithDeploymentPatterns(observation.Observed(observation.DeploymentPatterns{
			Existing: []setting.DeploymentPattern{pattern},
			IDs:      map[setting.DeploymentPattern]observation.DeploymentPatternID{pattern: id},
		}))
	return UpdateDestination{}.InEnvironments(observation.Environments{Existing: []observation.Environment{environment}})
}
