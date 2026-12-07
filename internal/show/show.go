// Package show は、show コマンドの処理の流れと観測結果の表示を持つ。
package show

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Config は Run と RunJSON の入力。
type Config struct {
	Token         string
	Target        repository.Reference
	Out           io.Writer
	GitHubOptions []github.Option
}

// Run は対象リポジトリを観測し、観測結果を Out に書く。
func Run(ctx context.Context, cfg Config) error {
	observed, err := observe(ctx, cfg)
	if err != nil {
		return err
	}
	return writeObservationResult(cfg.Out, cfg.Target, observed)
}

// RunJSON は対象リポジトリを観測し、観測結果を機械可読な結果として Out に書く。観測に失敗したら Out に何も書かない。
func RunJSON(ctx context.Context, cfg Config) error {
	observed, err := observe(ctx, cfg)
	if err != nil {
		return err
	}
	return writeJSON(cfg.Out, observed)
}

// observe は、対象リポジトリのすべての設定の領域を観測する。出力形式が観測の範囲と要求の並びを変えないよう、Run と RunJSON が共有する。
func observe(ctx context.Context, cfg Config) (observation.Result, error) {
	client := github.New(cfg.Token, cfg.GitHubOptions...)
	// 失敗の文言は対象名を含むため、ここでは包み直さない
	return client.Observe(ctx, cfg.Target, observation.EntireScope())
}

// writeObservationResult は観測結果を、表示仕様の show の形式で書く。
// observed はすべての設定の領域を読み取った観測の結果に限る。読み取っていなければ nil 参照で止まり、値を補って表示しない。
func writeObservationResult(w io.Writer, target repository.Reference, observed observation.Result) error {
	var b strings.Builder
	fmt.Fprintf(&b, "repositories:\n  - name: %s\n", target)
	// 表示仕様の show の並び (YAML 設定仕様の章と表の並び) は setting.Areas() の並びと同じため、領域の順に書けば表示の並びになる
	for _, area := range setting.Areas() {
		switch area {
		case setting.AreaGeneral:
			writeGeneral(&b, observed.General)
		case setting.AreaActionsPermissions:
			b.WriteString("    actions:\n")
			writeActionsPermissions(&b, *observed.ActionsPermissions)
		case setting.AreaWorkflowPermissions:
			writeWorkflowPermissions(&b, *observed.WorkflowPermissions)
		case setting.AreaActionsAccess:
			writeActionsAccess(&b, *observed.ActionsAccess)
		case setting.AreaForkPullRequestApproval:
			writeForkPullRequestApproval(&b, *observed.ForkPullRequestApproval)
		case setting.AreaPrivateForkPullRequestWorkflows:
			writePrivateForkPullRequestWorkflows(&b, *observed.PrivateForkPullRequestWorkflows)
		case setting.AreaRetention:
			writeRetention(&b, *observed.Retention)
		case setting.AreaOIDCSubject:
			writeOIDCSubject(&b, *observed.OIDCSubject)
		case setting.AreaRepositoryVariables:
			writeRepositoryVariables(&b, *observed.RepositoryVariables)
		case setting.AreaEnvironments:
			writeEnvironments(&b, *observed.Environments)
		case setting.AreaEnvironmentVariables:
			// Environment Variables は Environment の下に書くため、AreaEnvironments の writeEnvironments が Environment ごとに書く
		case setting.AreaDependabot:
			b.WriteString("    security:\n")
			writeDependabot(&b, *observed.Dependabot)
		case setting.AreaSecretScanning:
			writeSecretScanning(&b, *observed.SecretScanning)
		case setting.AreaPrivateVulnerabilityReporting:
			writePrivateVulnerabilityReporting(&b, *observed.PrivateVulnerabilityReporting)
		case setting.AreaCodeScanningDefaultSetup:
			writeCodeScanningDefaultSetup(&b, *observed.CodeScanningDefaultSetup)
		case setting.AreaRulesets:
			writeRulesets(&b, *observed.Rulesets)
		}
	}
	// 全文を組み立ててから一度だけ書き、書き込みの失敗の経路を一つにする
	_, err := io.WriteString(w, b.String())
	return err
}
