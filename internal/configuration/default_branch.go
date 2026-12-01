package configuration

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// branchRefPrefix は、GitHub が default_branch の更新で拒否する、ブランチの完全な ref の接頭辞。
const branchRefPrefix = "refs/heads/"

// defaultBranchValue は、デフォルトブランチの宣言を読み、validateDefaultBranch で確かめる。
func (d document) defaultBranchValue(n *yaml.Node, path string) (string, error) {
	name, err := d.quotableStringValue(n, path)
	if err != nil {
		return "", err
	}
	if err := validateDefaultBranch(name); err != nil {
		return "", invalid(n, path, "%v", err)
	}
	return name, nil
}

// validateDefaultBranch は、YAML 設定仕様の General が入力で拒否すると定めた名前を拒否する。
func validateDefaultBranch(name string) error {
	switch {
	case name == "":
		return errors.New("must not be empty")
	case strings.HasPrefix(name, branchRefPrefix):
		if bare := strings.TrimPrefix(name, branchRefPrefix); bare != "" {
			return fmt.Errorf("must not start with %s; write %q", branchRefPrefix, bare)
		}
		return fmt.Errorf("must not start with %s; write the branch name itself", branchRefPrefix)
	case name == "." || name == "..":
		return errors.New("must not be . or .., which cannot be read as a branch in a URL path")
	}
	return nil
}
