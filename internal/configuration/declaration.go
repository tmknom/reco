package configuration

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/repository"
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
	entries, err := d.mappingEntries(n, path, []string{"name"}, []string{"general", "actions", "environments", "security", "rulesets"})
	if err != nil {
		return RepositoryDeclaration{}, err
	}
	generalNode, hasGeneral := entries["general"]
	actionsNode, hasActions := entries["actions"]
	environmentsNode, hasEnvironments := entries["environments"]
	securityNode, hasSecurity := entries["security"]
	rulesetsNode, hasRulesets := entries["rulesets"]
	if !hasGeneral && !hasActions && !hasEnvironments && !hasSecurity && !hasRulesets {
		return RepositoryDeclaration{}, invalid(n, path, "must have at least one of general, actions, environments, security, rulesets")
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
		if desired.General, err = d.general(generalNode, path+".general"); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasActions {
		if err = d.actions(actionsNode, path+".actions", &desired); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasEnvironments {
		if desired.Environments, err = d.environments(environmentsNode, path+".environments"); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasSecurity {
		if err = d.security(securityNode, path+".security", &desired); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	if hasRulesets {
		if desired.Rulesets, err = d.rulesets(rulesetsNode, path+".rulesets"); err != nil {
			return RepositoryDeclaration{}, err
		}
	}
	return RepositoryDeclaration{Reference: reference, DesiredState: desired}, nil
}
