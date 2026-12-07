package show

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
		b.WriteString("    # environments: none\n")
		return
	}
	b.WriteString("    environments:\n")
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
		fmt.Fprintf(b, "        # deployment_branch_policy: %s\n", unknownOrNotReturnedText("deployment_branch_policy", o.UnavailableReason()))
		return
	}
	fmt.Fprintf(b, "        deployment_branch_policy:\n          mode: %s\n", policy.Mode())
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
		fmt.Fprintf(b, "        # reviewers: %s\n", unknownOrNotReturnedText("reviewers", o.UnavailableReason()))
		return
	}
	if reviewers.IsRuleWithoutReviewers() {
		b.WriteString("        # reviewers: no reviewers (a protection rule without reviewers remains)\n")
		return
	}
	list := reviewers.Reviewers()
	if len(list) == 0 {
		b.WriteString("        reviewers: []\n")
		return
	}
	b.WriteString("        reviewers:\n")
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
		fmt.Fprintf(b, "        prevent_self_review: %t\n", preventSelfReview)
	} else {
		requireNotReturned("prevent_self_review", preventSelfReviewObservation.UnavailableReason())
		b.WriteString("        # prevent_self_review: " + notReturnedText + "\n")
	}
	waitTimerObservation := observation.Convert(environment.Setting(setting.EnvironmentWaitTimer), setting.Value.WaitTimer)
	if waitTimer, ok := waitTimerObservation.Value(); ok {
		fmt.Fprintf(b, "        wait_timer: %d # minutes\n", waitTimer)
	} else {
		requireNotReturned("wait_timer", waitTimerObservation.UnavailableReason())
		b.WriteString("        # wait_timer: " + notReturnedText + "\n")
	}
	fmt.Fprintf(b, "        can_admins_bypass: %t\n", requireObserved(setting.EnvironmentAdminBypass, environment.Setting(setting.EnvironmentAdminBypass)).Bool())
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
