package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// writeEnvironments は environments を書く。
func writeEnvironments(b *strings.Builder, observed observation.Result) {
	environments := observed.Environments().Existing
	if len(environments) == 0 {
		b.WriteString(commentedKeyLine("    ", setting.EnvironmentResource, "none"))
		return
	}
	b.WriteString(mappingLine("    ", setting.EnvironmentResource.DeclaredKeyName()))
	for _, environment := range environments {
		// 名前は任意の文字を含み得るため、制御文字をエスケープして一行に収める
		fmt.Fprintf(b, "      - name: %s\n", quote(environment.Name))
		writeDeploymentBranchPolicy(b, observation.Convert(environment.Setting(setting.EnvironmentDeploymentBranchPolicy), setting.Value.DeploymentBranchPolicy))
		writeReviewerSet(b, observation.Convert(environment.Setting(setting.EnvironmentReviewerSet), setting.Value.ReviewerSet))
		writePreventSelfReviewWaitTimerAndAdminBypass(b, environment)
		writeEnvironmentVariables(b, environment.Variables())
	}
}

// writeDeploymentBranchPolicy はデプロイ元制限を書く。
// 知らない値か返らなかったときは、方式だけを示すと個別パターンのない宣言として読めるため、mode と patterns を示さず、キーの行をコメントにする。
func writeDeploymentBranchPolicy(b *strings.Builder, o observation.SettingObservation[setting.DeploymentBranchPolicy]) {
	policy, ok := o.Value()
	if !ok {
		b.WriteString(commentedKeyLine("        ", setting.EnvironmentDeploymentBranchPolicy, unknownOrNotReturnedText(setting.EnvironmentDeploymentBranchPolicy, o.UnavailableReason())))
		return
	}
	b.WriteString(mappingLine("        ", setting.EnvironmentDeploymentBranchPolicy.DeclaredKeyName()))
	fmt.Fprintf(b, "          mode: %s\n", policy.Mode())
	if policy.Mode() == setting.DeploymentBranchPolicySelected {
		writeDeploymentPatterns(b, policy.Patterns())
	}
}

// writeReviewerSet は担当者の集合を書く。担当者がいなければ [] で書く。
// 担当者のいない保護ルールは、設定宣言として読むと [] と一致しないため、コメントで示す。
// 知らない値か返らなかったときは、その行だけをコメントにする。
func writeReviewerSet(b *strings.Builder, o observation.SettingObservation[setting.ReviewerSet]) {
	reviewers, ok := o.Value()
	if !ok {
		b.WriteString(commentedKeyLine("        ", setting.EnvironmentReviewerSet, unknownOrNotReturnedText(setting.EnvironmentReviewerSet, o.UnavailableReason())))
		return
	}
	if reviewers.IsRuleWithoutReviewers() {
		b.WriteString(commentedKeyLine("        ", setting.EnvironmentReviewerSet, "no reviewers (a protection rule without reviewers remains)"))
		return
	}
	list := reviewers.Reviewers()
	if len(list) == 0 {
		b.WriteString(keyLine("        ", setting.EnvironmentReviewerSet, "[]"))
		return
	}
	b.WriteString(mappingLine("        ", setting.EnvironmentReviewerSet.DeclaredKeyName()))
	for _, reviewer := range list {
		fmt.Fprintf(b, "          - type: %s\n            id: %d", reviewer.Type, reviewer.ID)
		if login, ok := reviewers.Login(reviewer); ok {
			fmt.Fprintf(b, " # %s", login)
		}
		b.WriteString("\n")
	}
}

// writePreventSelfReviewWaitTimerAndAdminBypass は自己承認の禁止、デプロイの待機時間、管理者による迂回を書く。
// 待機時間の単位は設定宣言に書けず、値の位置に書くと整数として読めないため、行末のコメントで示す。
// 自己承認の禁止と待機時間は、値が返らなかったときにその行だけをコメントにする。
func writePreventSelfReviewWaitTimerAndAdminBypass(b *strings.Builder, environment observation.Environment) {
	preventSelfReviewObservation := observation.Convert(environment.Setting(setting.EnvironmentPreventSelfReview), setting.Value.Bool)
	if preventSelfReview, ok := preventSelfReviewObservation.Value(); ok {
		b.WriteString(boolKeyLine("        ", setting.EnvironmentPreventSelfReview, preventSelfReview))
	} else {
		requireNotReturned(setting.EnvironmentPreventSelfReview, preventSelfReviewObservation.UnavailableReason())
		b.WriteString(commentedKeyLine("        ", setting.EnvironmentPreventSelfReview, notReturnedText))
	}
	waitTimerObservation := observation.Convert(environment.Setting(setting.EnvironmentWaitTimer), setting.Value.WaitTimer)
	if waitTimer, ok := waitTimerObservation.Value(); ok {
		b.WriteString(keyLine("        ", setting.EnvironmentWaitTimer, fmt.Sprintf("%d # minutes", waitTimer)))
	} else {
		requireNotReturned(setting.EnvironmentWaitTimer, waitTimerObservation.UnavailableReason())
		b.WriteString(commentedKeyLine("        ", setting.EnvironmentWaitTimer, notReturnedText))
	}
	b.WriteString(boolKeyLine("        ", setting.EnvironmentAdminBypass, requireObserved(setting.EnvironmentAdminBypass, environment.Setting(setting.EnvironmentAdminBypass)).Bool()))
}

// writeDeploymentPatterns は個別パターンを、空なら [] で、そうでなければ type と name の要素で書く。
func writeDeploymentPatterns(b *strings.Builder, patterns []setting.DeploymentPattern) {
	if len(patterns) == 0 {
		b.WriteString("          patterns: []\n")
		return
	}
	b.WriteString("          patterns:\n")
	for _, pattern := range patterns {
		fmt.Fprintf(b, "            - type: %s\n              name: %s\n", pattern.Type, quote(pattern.Name))
	}
}
