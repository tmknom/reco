package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Observe は、reference のリポジトリを観測の範囲 scope で観測する。General は範囲によらず常に読み取る。
// 読み取り要求は範囲を組み立てた順によらず、設計で定めた固定の順に送る。
// 範囲の外の Environment は、存在と一覧の要素の値だけを持ち、個別パターンと変数を読んでいない状態になる。
// 削除で失われるものまで読む範囲の Environment には、Environment の一覧を読む観測なら、変数と Secret の一覧も読む。
// 範囲の外の Ruleset は、存在と ID と名前だけを持ち、値を読んでいない状態になる。
// どの種類の一覧も、リポジトリリソースの範囲によらず、その設定の領域が範囲にあれば読む。
// 範囲がブランチを名指せば、それが観測したデフォルトブランチと違うときに限り、リポジトリの取得の直後にその存在を読む。
// 失敗は、すべて *observation.Failure で返す。
func (c *Client) Observe(ctx context.Context, reference repository.Reference, scope observation.Scope) (observation.Result, error) {
	o, err := c.observe(ctx, reference, scope)
	if err != nil {
		return observation.Result{}, &observation.Failure{Repository: reference, Err: err}
	}
	return o, nil
}

func (c *Client) observe(ctx context.Context, reference repository.Reference, scope observation.Scope) (_ observation.Result, err error) {
	decoded, attributes, err := c.observeRepository(ctx, reference)
	if err != nil {
		return observation.Result{}, fmt.Errorf("fetch repository %s: %w", reference, withNotFoundNextStep(err, repositoryNotFoundNextStep))
	}
	// リポジトリを読めたあとの読み取りの 404 には、綴りでなく権限の案内を添える (GitHub API 通信の設計の失敗のエラーが示す次にすること)
	defer func() { err = withNotFoundNextStep(err, permissionNextStep) }()
	// 取得は成功しているため fetch の失敗としては示さない
	if attributes.archived {
		return observation.Result{}, fmt.Errorf("repository %s: %w", reference, observation.ErrArchivedRepository)
	}
	b := observation.NewResultBuilder(decoded.RepositoryID, scope)
	decoded.General.recordSettings(b)
	if scope.Branch() != "" && scope.Branch() != decoded.General.DefaultBranch {
		exists, err := c.observeNamedBranch(ctx, reference, scope.Branch())
		if err != nil {
			return observation.Result{}, err
		}
		b.SetNamedBranch(scope.Branch(), exists)
	}
	// Secret scanning はリポジトリの応答から読むため、ほかの要求より先に判定し、失敗は同じ取得の失敗として包む
	if scope.IncludesArea(setting.AreaSecretScanning) {
		ss, err := decodeSecretScanning(attributes.private, attributes.securityAndAnalysis)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch repository %s: %w", reference, err)
		}
		ss.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaActionsPermissions) {
		ap, err := c.observeActionsPermissions(ctx, reference)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch actions permissions %s: %w", reference, err)
		}
		ap.SelectedActions, err = c.observeSelectedActions(ctx, reference, ap.AllowedActions)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch selected actions %s: %w", reference, err)
		}
		ap.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaWorkflowPermissions) {
		wp, err := c.observeWorkflowPermissions(ctx, reference)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch workflow permissions %s: %w", reference, err)
		}
		wp.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaActionsAccess) {
		aa, err := c.observeActionsAccess(ctx, reference, attributes.private)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch actions access %s: %w", reference, err)
		}
		aa.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaForkPullRequestApproval) {
		approval, err := c.observeForkPullRequestApproval(ctx, reference, attributes.private)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch fork pull request approval %s: %w", reference, err)
		}
		approval.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaPrivateForkPullRequestWorkflows) {
		workflows, err := c.observePrivateForkPullRequestWorkflows(ctx, reference, attributes.private)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch private fork pull request workflows %s: %w", reference, err)
		}
		workflows.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaRetention) {
		rt, err := c.observeRetention(ctx, reference)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch retention %s: %w", reference, err)
		}
		rt.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaOIDCSubject) {
		subject, err := c.observeOIDCSubject(ctx, reference)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch oidc subject %s: %w", reference, err)
		}
		subject.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaRepositoryVariables) {
		variables, err := c.observeRepositoryVariables(ctx, reference)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch repository variables %s: %w", reference, err)
		}
		b.SetRepositoryVariables(variables)
	}
	if scope.IncludesEnvironmentList() {
		environments, err := c.observeEnvironments(ctx, reference, scope)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch environments %s: %w", reference, err)
		}
		if scope.IncludesArea(setting.AreaEnvironmentVariables) {
			if err := c.observeEnvironmentVariables(ctx, reference, environments.Existing, scope); err != nil {
				return observation.Result{}, fmt.Errorf("fetch environment variables %s: %w", reference, err)
			}
		}
		if err := c.observeEnvironmentDeletionLosses(ctx, reference, environments.Existing, scope); err != nil {
			return observation.Result{}, fmt.Errorf("fetch environments %s: %w", reference, err)
		}
		b.SetEnvironments(environments)
	}
	if scope.IncludesArea(setting.AreaDependabot) {
		db, err := c.observeDependabot(ctx, reference, attributes.admin)
		if err != nil {
			return observation.Result{}, err
		}
		db.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaPrivateVulnerabilityReporting) {
		pvr, err := c.observePrivateVulnerabilityReporting(ctx, reference, attributes.private)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch private vulnerability reporting %s: %w", reference, err)
		}
		pvr.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaCodeScanningDefaultSetup) {
		defaultSetup, err := c.observeCodeScanningDefaultSetup(ctx, reference, attributes.private)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch code scanning default setup %s: %w", reference, err)
		}
		defaultSetup.recordSettings(b)
	}
	if scope.IncludesArea(setting.AreaRulesets) {
		rulesets, err := c.observeRulesets(ctx, reference, attributes.private, scope)
		if err != nil {
			return observation.Result{}, fmt.Errorf("fetch rulesets %s: %w", reference, err)
		}
		b.SetRulesets(rulesets)
	}
	return b.Build(), nil
}

// observeRepository はリポジトリを読み取り、Repository ID と General の値と、観測結果に写さない値を返す。
func (c *Client) observeRepository(ctx context.Context, reference repository.Reference) (decodedRepository, repositoryAttributes, error) {
	body, err := c.get(ctx, c.repositoryURL(reference), http.StatusOK)
	if err != nil {
		return decodedRepository{}, repositoryAttributes{}, err
	}
	return decodeRepository(body)
}
