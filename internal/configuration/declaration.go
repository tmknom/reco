package configuration

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

func (d document) declaration() (Declaration, error) {
	entries, err := d.mappingEntries(d.root, "root", []string{"repositories"}, nil)
	if err != nil {
		return Declaration{}, err
	}
	items, err := d.sequenceItems(entries["repositories"], "repositories")
	if err != nil {
		return Declaration{}, err
	}
	repositories := make([]RepositoryDeclaration, 0, len(items))
	for i, item := range items {
		path := fmt.Sprintf("repositories[%d]", i)
		r, err := d.repositoryDeclaration(item, path)
		if err != nil {
			return Declaration{}, err
		}
		if j := slices.IndexFunc(repositories, func(seen RepositoryDeclaration) bool { return seen.Reference.EqualFold(r.Reference) }); j >= 0 {
			return Declaration{}, invalid(item, path, "duplicate name %q; same as repositories[%d] (compared ignoring letter case)", r.Reference.String(), j)
		}
		repositories = append(repositories, r)
	}
	return Declaration{Repositories: repositories}, nil
}

func (d document) repositoryDeclaration(n *yaml.Node, path string) (RepositoryDeclaration, error) {
	generalKey := setting.GeneralMappingKey
	actionsKey := setting.ActionsMappingKey
	environmentsKey := setting.EnvironmentResource.DeclaredKeyName()
	securityKey := setting.SecurityMappingKey
	rulesetsKey := setting.RulesetResource.DeclaredKeyName()
	sectionKeys := []string{generalKey, actionsKey, environmentsKey, securityKey, rulesetsKey}
	entries, err := d.mappingEntries(n, path, []string{"name"}, sectionKeys)
	if err != nil {
		return RepositoryDeclaration{}, err
	}
	generalNode, hasGeneral := entries[generalKey]
	actionsNode, hasActions := entries[actionsKey]
	environmentsNode, hasEnvironments := entries[environmentsKey]
	securityNode, hasSecurity := entries[securityKey]
	rulesetsNode, hasRulesets := entries[rulesetsKey]
	if !hasGeneral && !hasActions && !hasEnvironments && !hasSecurity && !hasRulesets {
		return RepositoryDeclaration{}, invalid(n, path, "must have at least one of %s", strings.Join(sectionKeys, ", "))
	}
	namePath := path + ".name"
	name, err := d.stringValue(entries["name"], namePath)
	if err != nil {
		return RepositoryDeclaration{}, err
	}
	reference, err := repository.ParseReference(name)
	if err != nil {
		return RepositoryDeclaration{}, invalid(entries["name"], namePath, "%v; got %q", err, name)
	}
	var desired DesiredState
	if hasGeneral {
		if desired.General, err = d.general(generalNode, path+"."+generalKey); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasActions {
		if err = d.actions(actionsNode, path+"."+actionsKey, &desired); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasEnvironments {
		if desired.Environments, err = d.environments(environmentsNode, path+"."+environmentsKey); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasSecurity {
		if err = d.security(securityNode, path+"."+securityKey, &desired); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasRulesets {
		if desired.Rulesets, err = d.rulesets(rulesetsNode, path+"."+rulesetsKey); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	// セクションをまたぐ組み合わせの規則は、どのセクションの誤りよりも後に、すべてのセクションを読んでから確かめる。
	// Default setup を宣言したときだけ当たるため、security はある
	if declaresConfiguredDefaultSetupUnderDisabledActions(desired) {
		return RepositoryDeclaration{}, invalid(securityNode, path+"."+securityKey,
			"%s cannot be declared with %s configured, %s, %s, or %s while %s.%s.%s is false",
			setting.DefaultSetupMappingKey, setting.DefaultSetupState.DeclaredKeyName(), setting.DefaultSetupLanguages.DeclaredKeyName(),
			setting.DefaultSetupQuerySuite.DeclaredKeyName(), setting.DefaultSetupThreatModel.DeclaredKeyName(),
			actionsKey, setting.ActionsPermissionsMappingKey, setting.ActionsEnabled.DeclaredKeyName())
	}
	return RepositoryDeclaration{Reference: reference, DesiredState: desired}, nil
}

// declaresConfiguredDefaultSetupUnderDisabledActions は、Actions を無効と宣言し、Default setup を構成済みにする宣言か、構成済みを前提とする宣言をしているかを返す。
// GitHub は Actions が無効のあいだ Default setup を構成済みにしないため (YAML 設定仕様の Security) 拒否する。
func declaresConfiguredDefaultSetupUnderDisabledActions(desired DesiredState) bool {
	enabled := desired.ActionsPermissions.Enabled
	if enabled == nil || *enabled {
		return false
	}
	return desired.configuresDefaultSetup() || desired.presumesConfiguredDefaultSetup()
}
