// Package apply は、apply コマンドの処理の流れ (計画、承認の要求、実行の呼び出し、結果の出力) を持つ。
package apply

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/planobservation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/present/executionview"
	"github.com/tmknom/reco/internal/present/jsonresult"
	"github.com/tmknom/reco/internal/present/progressview"
	"github.com/tmknom/reco/internal/repository"
)

// Config は Run の入力。
type Config struct {
	// Token は、GitHub API へのアクセスに使うトークンを返す。外部プロセスを起動し得るため、入力の検証を終えてから一度だけ呼ぶ。
	Token func(ctx context.Context) (string, error)
	// Configuration は設定宣言を読み込む設定ファイル。
	Configuration configuration.File
	// Selection は利用者が明示したリポジトリ指定。明示しなければ nil。
	Selection *repository.Reference
	// Out は、Run では変更結果を、RunJSON では機械可読な結果を書く先。
	Out io.Writer
	// PresentationOut は、承認の前に人が読む変更計画を提示する先。
	PresentationOut io.Writer
	// ApprovalMethod は、利用者が選んだ承認方法。結果に示すだけで、判断には使わない。
	ApprovalMethod approval.Method
	// Approve は、変更計画を提示したあとに、利用者が選んだ承認方法で承認を得る。承認が成立したときだけ nil を返す。
	// 承認が得られなかったときは、その形を伝えるため *NotApprovedError を包んだ error を返す。
	// 承認プロンプトか自動承認の通知を書けなかったときは、承認を求める前の提示の失敗として *PresentationError を包んだ error を返す。
	Approve func(ctx context.Context) error
	// After は、時間の経過を知らせる。更新要求の間隔と、更新が反映されるのを待つために使う。
	After         func(d time.Duration) <-chan time.Time
	GitHubOptions []github.Option
	// Log は、承認のあとの実行の過程の診断ログを出す先。nil なら出さず、ほかは変わらない。
	Log *slog.Logger
	// Progress は、進行ログの書き手。ゼロ値なら出さず、ほかは変わらない。
	Progress progressview.Writer
}

// Run は変更計画を生成して PresentationOut に提示し、承認されたときだけ GitHub の設定を更新して、変更結果を Out に書く。
func Run(ctx context.Context, cfg Config) error {
	client, p, err := generate(ctx, cfg)
	if err != nil {
		return err
	}
	return applyPlan(ctx, cfg, client, p)
}

// RunJSON は、Run と同じ変更計画、承認、更新を行い、結果を JSON 表示仕様の apply の結果として Out に一度だけ書く。
// 承認が成立する前に結果を作れなければ、Out に何も書かずに error を返す。
// 承認方法の語は GitHub への最初の要求より前に導く。導けない不具合で、更新のあとに結果を示せずに止まらないため。
func RunJSON(ctx context.Context, cfg Config) error {
	method := executionview.ApprovalMethodWord(cfg.ApprovalMethod)
	client, p, err := generate(ctx, cfg)
	if err != nil {
		return err
	}
	return applyPlanJSON(ctx, cfg, method, client, p)
}

// generate は、選んだ全対象を計画時に観測してから変更計画を生成し、変更計画と、それを実行するクライアントを返す。
// 出力形式が設定宣言の読み込み、対象の選択、観測の範囲と要求の並びを変えないよう、Run と RunJSON が共有する。
func generate(ctx context.Context, cfg Config) (*github.Client, changeplan.Plan, error) {
	targets, err := changeplan.LoadTargets(cfg.Configuration, cfg.Selection)
	if err != nil {
		return nil, changeplan.Plan{}, err
	}
	token, err := cfg.Token(ctx)
	if err != nil {
		return nil, changeplan.Plan{}, err
	}
	client := github.New(token, cfg.GitHubOptions...)
	observed, err := planobservation.ObserveTargets(ctx, client, targets, cfg.Progress.PlanObservationStarting)
	if err != nil {
		return client, changeplan.Plan{}, err
	}
	return client, changeplan.Generate(observed), nil
}

// applyPlan は、選択したすべての対象リポジトリの論理的な設定変更を確定してから、変更計画の全体に承認を一度だけ求め、承認が成立したときだけ宣言順に実行する。
func applyPlan(ctx context.Context, cfg Config, client *github.Client, p changeplan.Plan) error {
	outcome, approved, err := obtainApproval(ctx, cfg, p)
	if err != nil {
		return err
	}
	if outcome.result != approval.Approved {
		return outcome.err
	}
	if _, err := io.WriteString(cfg.Out, "Applying changes...\n"); err != nil {
		return resultWriteError(err, execution.NoUpdateStarted)
	}
	records := execution.Execute(ctx, client, approved, cfg.After, cfg.Log, cfg.Progress)
	var writeErr error
	if err := executionview.WriteReport(cfg.Out, records); err != nil {
		writeErr = resultWriteError(err, execution.StartedUpdatesOf(records))
	}
	return errors.Join(executionview.RepositoriesError(records), writeErr)
}

// applyPlanJSON は、applyPlan と同じ順で、変更計画を cfg.PresentationOut に提示して承認を求め、承認が成立したときだけ実行して、結果を cfg.Out に書く。
// 承認方法の語 method と変更計画の JSON 表現は、実行より前に作る。承認のあとは早期に返らず、中断でも不具合でも必ず結果の書き込みまで進む。
// 返す error は applyPlan と同じ規則で作り、書き込みに失敗したときだけ、更新操作を開始したかを添えた書き込みの失敗を足す。
func applyPlanJSON(ctx context.Context, cfg Config, method string, client *github.Client, p changeplan.Plan) error {
	plans := changeplanview.RepositoryPlans(p)
	outcome, approved, err := obtainApproval(ctx, cfg, p)
	if err != nil {
		return err
	}
	if outcome.result != approval.Approved {
		result := executionview.ResultBeforeExecution(method, outcome.result, outcome.reason, p.HasNotApplicableChanges(), plans)
		return writeApplyResult(cfg.Out, result, outcome.err, execution.NoUpdateStarted)
	}
	approvalJSON := executionview.ApprovalOf(method, outcome.result, outcome.reason)
	records := execution.Execute(ctx, client, approved, cfg.After, cfg.Log, cfg.Progress)
	result, runErr := executionview.ResultAfterExecution(approvalJSON, plans, records)
	return writeApplyResult(cfg.Out, result, runErr, execution.StartedUpdatesOf(records))
}

// writeApplyResult は、result を w に書き、実行の error runErr を返す。書けなければ、開始した更新操作の区分 started を添えた書き込みの失敗を足す。
// jsonresult.Write の error を書き込みの失敗として扱うのは、出力用の型が文字列、整数、真偽値とその構造体とスライスだけで、
// encoding/json が符号化に失敗する型 (浮動小数点数、chan、func、MarshalJSON を持つ型) を持たないため。
func writeApplyResult(w io.Writer, result executionview.ApplyResult, runErr error, started execution.StartedUpdates) error {
	if err := jsonresult.Write(w, result); err != nil {
		return errors.Join(runErr, resultWriteError(err, started))
	}
	return runErr
}
