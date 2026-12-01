package configuration

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/setting"
)

// boolField は、general の真偽値のキーと、読んだ値を書き込む先の組。
type boolField struct {
	key string
	dst **bool
}

// general は general の設定を読む。マージ方式の組み合わせの規則は 3 つの値で決まるため、すべての値の誤りを先に示す。
// 誤りは YAML 設定仕様の General の表の並びで示すため、真偽値の設定を、表で間に挟まるほかの設定の前後に分けて読む。
func (d document) general(n *yaml.Node, path string) (General, error) {
	entries, err := d.mappingEntries(n, path, nil, []string{"delete_branch_on_merge", "allow_auto_merge", "allow_squash_merge", "allow_merge_commit", "allow_rebase_merge", "allow_update_branch", "squash_merge_commit", "merge_commit", "has_issues", "has_projects", "has_wiki", "web_commit_signoff_required", "description", "homepage", "topics", "is_template", "has_pull_requests", "pull_request_creation_policy", "default_branch", "archived"})
	if err != nil {
		return General{}, err
	}
	var general General
	if err := d.boolFields(entries, path, []boolField{
		{"delete_branch_on_merge", &general.DeleteBranchOnMerge},
		{"allow_auto_merge", &general.AllowAutoMerge},
		{"allow_squash_merge", &general.AllowSquashMerge},
		{"allow_merge_commit", &general.AllowMergeCommit},
		{"allow_rebase_merge", &general.AllowRebaseMerge},
		{"allow_update_branch", &general.AllowUpdateBranch},
	}); err != nil {
		return General{}, err
	}
	if value, ok := entries["squash_merge_commit"]; ok {
		v, err := d.squashMergeCommit(value, path+".squash_merge_commit")
		if err != nil {
			return General{}, err
		}
		general.SquashMergeCommit = &v
	}
	if value, ok := entries["merge_commit"]; ok {
		v, err := d.mergeCommit(value, path+".merge_commit")
		if err != nil {
			return General{}, err
		}
		general.MergeCommit = &v
	}
	if err := d.boolFields(entries, path, []boolField{
		{"has_issues", &general.HasIssues},
		{"has_projects", &general.HasProjects},
		{"has_wiki", &general.HasWiki},
		{"web_commit_signoff_required", &general.WebCommitSignoffRequired},
	}); err != nil {
		return General{}, err
	}
	if value, ok := entries["description"]; ok {
		v, err := d.freeFormValue(value, path+".description", validateDescription)
		if err != nil {
			return General{}, err
		}
		general.Description = &v
	}
	if value, ok := entries["homepage"]; ok {
		v, err := d.freeFormValue(value, path+".homepage", validateHomepage)
		if err != nil {
			return General{}, err
		}
		general.Homepage = &v
	}
	if value, ok := entries["topics"]; ok {
		if general.Topics, err = d.topicsValue(value, path+".topics"); err != nil {
			return General{}, err
		}
	}
	if err := d.boolFields(entries, path, []boolField{{"is_template", &general.IsTemplate}, {"has_pull_requests", &general.HasPullRequests}}); err != nil {
		return General{}, err
	}
	if value, ok := entries["pull_request_creation_policy"]; ok {
		v, err := enumValue(d, value, path+".pull_request_creation_policy", setting.ParsePullRequestCreationPolicy, "all or collaborators_only")
		if err != nil {
			return General{}, err
		}
		general.PullRequestCreationPolicy = &v
	}
	if value, ok := entries["default_branch"]; ok {
		v, err := d.defaultBranchValue(value, path+".default_branch")
		if err != nil {
			return General{}, err
		}
		general.DefaultBranch = &v
	}
	if err := d.boolFields(entries, path, []boolField{{"archived", &general.Archived}}); err != nil {
		return General{}, err
	}
	if disablesEveryMergeMethod(general) {
		return General{}, invalid(n, path, "allow_squash_merge, allow_merge_commit, and allow_rebase_merge cannot all be false; GitHub requires at least one merge method")
	}
	return general, nil
}

// boolFields は、entries にある fields のキーを並びの順に真偽値として読み、最初の誤りを返す。
func (d document) boolFields(entries map[string]*yaml.Node, path string, fields []boolField) error {
	for _, field := range fields {
		value, ok := entries[field.key]
		if !ok {
			continue
		}
		v, err := d.boolValue(value, path+"."+field.key)
		if err != nil {
			return err
		}
		*field.dst = &v
	}
	return nil
}

// squashMergeCommit は squash merge のコミットメッセージの設定グループを読む。必須のキーと誤りを示す順は YAML 設定仕様の General が定める。
func (d document) squashMergeCommit(n *yaml.Node, path string) (setting.SquashMergeCommitDefault, error) {
	entries, err := d.mappingEntries(n, path, []string{"title", "message"}, nil)
	if err != nil {
		return setting.SquashMergeCommitDefault{}, err
	}
	title, err := enumValue(d, entries["title"], path+".title", setting.ParseSquashMergeCommitTitle, "PR_TITLE or COMMIT_OR_PR_TITLE")
	if err != nil {
		return setting.SquashMergeCommitDefault{}, err
	}
	message, err := enumValue(d, entries["message"], path+".message", setting.ParseSquashMergeCommitMessage, "PR_BODY, COMMIT_MESSAGES, or BLANK")
	if err != nil {
		return setting.SquashMergeCommitDefault{}, err
	}
	declared := setting.SquashMergeCommitDefault{Title: title, Message: message}
	accepted := setting.AcceptedSquashMergeCommitDefaults()
	if !slices.Contains(accepted, declared) {
		combinations := make([]string, len(accepted))
		for i, a := range accepted {
			combinations[i] = fmt.Sprintf("%s with %s", a.Title, a.Message)
		}
		return setting.SquashMergeCommitDefault{}, invalid(n, path, "title %s cannot be declared with message %s; GitHub accepts %s", title, message, joinAlternatives(combinations))
	}
	return declared, nil
}

// mergeCommit は merge commit のコミットメッセージの設定グループを読む。規則は squashMergeCommit と同じで、値の列挙と受け付ける組み合わせが異なる。
func (d document) mergeCommit(n *yaml.Node, path string) (setting.MergeCommitDefault, error) {
	entries, err := d.mappingEntries(n, path, []string{"title", "message"}, nil)
	if err != nil {
		return setting.MergeCommitDefault{}, err
	}
	title, err := enumValue(d, entries["title"], path+".title", setting.ParseMergeCommitTitle, "PR_TITLE or MERGE_MESSAGE")
	if err != nil {
		return setting.MergeCommitDefault{}, err
	}
	message, err := enumValue(d, entries["message"], path+".message", setting.ParseMergeCommitMessage, "PR_BODY, PR_TITLE, or BLANK")
	if err != nil {
		return setting.MergeCommitDefault{}, err
	}
	declared := setting.MergeCommitDefault{Title: title, Message: message}
	accepted := setting.AcceptedMergeCommitDefaults()
	if !slices.Contains(accepted, declared) {
		combinations := make([]string, len(accepted))
		for i, a := range accepted {
			combinations[i] = fmt.Sprintf("%s with %s", a.Title, a.Message)
		}
		return setting.MergeCommitDefault{}, invalid(n, path, "title %s cannot be declared with message %s; GitHub accepts %s", title, message, joinAlternatives(combinations))
	}
	return declared, nil
}

// joinAlternatives は、3 つ以上の選択肢を「A, B, or C」の形に連ねる。
func joinAlternatives(items []string) string {
	last := len(items) - 1
	return strings.Join(items[:last], ", ") + ", or " + items[last]
}

// disablesEveryMergeMethod は、3 つのマージ方式をすべて宣言し、すべて false としているかを返す。
// GitHub はこの状態を受け付けないため (YAML 設定仕様の General)、観測によらず拒否する。
func disablesEveryMergeMethod(general General) bool {
	desired := DesiredState{General: general}
	for _, key := range setting.MergeMethods() {
		if v, ok := desired.value(key); !ok || v.Bool() {
			return false
		}
	}
	return true
}
