// Package show は、show コマンドの処理の流れと観測結果の表示を持つ。
package show

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Config は Run の入力。
type Config struct {
	Token         string
	Target        repository.Reference
	Out           io.Writer
	GitHubOptions []github.Option
}

// Run は対象リポジトリを観測し、観測結果を Out に書く。
func Run(ctx context.Context, cfg Config) error {
	client := github.New(cfg.Token, cfg.GitHubOptions...)
	// 失敗の文言は対象名を含むため、ここでは包み直さない
	observed, err := client.ObserveRepository(ctx, cfg.Target, setting.AreaActionsPermissions, setting.AreaWorkflowPermissions, setting.AreaActionsAccess, setting.AreaForkPullRequestApproval, setting.AreaPrivateForkPullRequestWorkflows, setting.AreaRetention, setting.AreaOIDCSubject, setting.AreaRepositoryVariables, setting.AreaEnvironments, setting.AreaEnvironmentVariables, setting.AreaDependabot, setting.AreaSecretScanning, setting.AreaPrivateVulnerabilityReporting, setting.AreaCodeScanningDefaultSetup, setting.AreaRulesets)
	if err != nil {
		return err
	}
	return writeObservationResult(cfg.Out, cfg.Target, observed)
}

// writeObservationResult は観測結果を、表示仕様の show の形式で書く。
// observed はすべての設定の領域を読み取った観測の結果に限る。読み取っていなければ nil 参照で止まり、値を補って表示しない。
func writeObservationResult(w io.Writer, target repository.Reference, observed github.ObservationResult) error {
	var b strings.Builder
	fmt.Fprintf(&b, "repositories:\n  - name: %s\n", target)
	writeGeneral(&b, observed.General)
	b.WriteString("    actions:\n")
	writeActionsPermissions(&b, *observed.ActionsPermissions)
	writeWorkflowPermissions(&b, *observed.WorkflowPermissions)
	writeActionsAccess(&b, *observed.ActionsAccess)
	writeForkPullRequestApproval(&b, *observed.ForkPullRequestApproval)
	writePrivateForkPullRequestWorkflows(&b, *observed.PrivateForkPullRequestWorkflows)
	writeRetention(&b, *observed.Retention)
	writeOIDCSubject(&b, *observed.OIDCSubject)
	writeRepositoryVariables(&b, *observed.RepositoryVariables)
	writeEnvironments(&b, *observed.Environments)
	writeSecurity(&b, *observed.Dependabot, *observed.SecretScanning, *observed.PrivateVulnerabilityReporting, *observed.CodeScanningDefaultSetup)
	writeRulesets(&b, *observed.Rulesets)
	// 全文を組み立ててから一度だけ書き、書き込みの失敗の経路を一つにする
	_, err := io.WriteString(w, b.String())
	return err
}
