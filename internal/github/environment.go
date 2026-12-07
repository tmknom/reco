package github

import (
	"context"
	"fmt"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
)

// observeEnvironments は Environment の一覧の全ページを読み、scope にある方式が selected の Environment にだけ、一覧の並びで個別パターンを読む。
// 個別パターンの要求を送る前にすべての要素を変換し、契約外の要素があれば要求を送らずに失敗する。
func (c *Client) observeEnvironments(ctx context.Context, reference repository.Reference, scope observation.Scope) (observation.Environments, error) {
	items, err := c.listAll(ctx, c.environmentsURL(reference), listPaging{itemsField: "environments", perPage: listPerPage, maxPageBytes: maxResponseBytes, maxPages: maxListPages})
	if err != nil {
		return observation.Environments{}, err
	}
	existing := make([]observation.Environment, len(items))
	seen := make(map[string]struct{}, len(items))
	for i, item := range items {
		existing[i], err = decodeEnvironment(item)
		if err != nil {
			return observation.Environments{}, err
		}
		// GitHub は大文字小文字だけが違う名前を同じ Environment とみなすため、二つ並ぶと照合と更新の相手が決まらない。
		// strings.EqualFold が同じとみなす名前は GitHub も同じとみなす（GitHub の同一判定はより広い）ため、別の Environment を重複と誤らない。
		key := simpleFoldKey(existing[i].Name)
		if _, duplicate := seen[key]; duplicate {
			return observation.Environments{}, fmt.Errorf("environments: %w: duplicate environment name %q", observation.ErrUnexpectedResponse, existing[i].Name)
		}
		seen[key] = struct{}{}
	}
	for i := range existing {
		e := &existing[i]
		if !e.SelectsDeploymentPatterns() || !scope.IncludesEnvironment(e.Name) {
			continue
		}
		patterns, err := c.observeDeploymentPatterns(ctx, reference, e.Name)
		if err != nil {
			return observation.Environments{}, err
		}
		*e = e.WithDeploymentPatterns(patterns)
	}
	return observation.Environments{Existing: existing}, nil
}

// observeEnvironmentDeletionLosses は、environments の並びで、削除で失われるものまで読む scope の範囲にある Environment ごとに、
// 変数をまだ読んでいなければ変数の一覧を、続けて Secret の一覧を読み、その Environment に入れる。
// environments は同じ観測で一覧から読んだ Environment に限る。範囲にあっても一覧にない名前には要求を送らない。
func (c *Client) observeEnvironmentDeletionLosses(ctx context.Context, reference repository.Reference, environments []observation.Environment, scope observation.Scope) error {
	for i := range environments {
		e := &environments[i]
		if !scope.IncludesEnvironmentDeletionLoss(e.Name) {
			continue
		}
		if !readsEnvironmentVariables(scope, e.Name) {
			variables, err := c.observeVariablesOfEnvironment(ctx, reference, e.Name)
			if err != nil {
				return err
			}
			*e = e.WithVariables(variables)
		}
		secrets, err := c.observeEnvironmentSecrets(ctx, reference, e.Name)
		if err != nil {
			return err
		}
		*e = e.WithSecrets(secrets)
	}
	return nil
}

// observeDeploymentPatterns は、方式が selected の Environment の個別パターンを一覧の並びのまま読む。
// selected と観測したあとの失敗は、二つの要求のあいだに方式が変わった可能性があっても、404 を含めて観測不能にせず error として返す。
// パスに組み込めない名前の Environment は、要求を送らずに失敗する。
// 失敗の文言に Environment の名前を入れるのは、どの Environment で失敗したかを示す対象の識別子で、秘密情報ではないため。%q で制御文字をエスケープする。
func (c *Client) observeDeploymentPatterns(ctx context.Context, reference repository.Reference, name string) (observation.SettingObservation[observation.DeploymentPatterns], error) {
	environment, ok := c.environmentURL(reference, name)
	if !ok {
		return observation.SettingObservation[observation.DeploymentPatterns]{}, fmt.Errorf("deployment branch policies of environment %q: %w: the name cannot be sent as a path element", name, observation.ErrUnexpectedResponse)
	}
	items, err := c.listAll(ctx, deploymentBranchPoliciesURL(environment), listPaging{itemsField: "branch_policies", perPage: listPerPage, maxPageBytes: maxResponseBytes, maxPages: maxListPages})
	if err != nil {
		return observation.SettingObservation[observation.DeploymentPatterns]{}, fmt.Errorf("deployment branch policies of environment %q: %w", name, err)
	}
	patterns, err := decodeDeploymentPatterns(items)
	if err != nil {
		return observation.SettingObservation[observation.DeploymentPatterns]{}, fmt.Errorf("deployment branch policies of environment %q: %w", name, err)
	}
	return patterns, nil
}
