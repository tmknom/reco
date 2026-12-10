package configuration

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// boolField は、general の真偽値の設定と、読んだ値を書き込む先の組。
type boolField struct {
	key setting.Key
	dst **bool
}

// general は general の設定を読む。組み合わせの制約は複数の値で決まるため、すべての値の誤りを先に示す。
// 誤りは YAML 設定仕様の General の表の並びで示すため、真偽値の設定を、表で間に挟まるほかの設定の前後に分けて読む。
func (d document) general(n *yaml.Node, path string) (General, error) {
	squashMergeCommitKey := setting.SquashMergeCommit.DeclaredKeyName()
	mergeCommitKey := setting.MergeCommit.DeclaredKeyName()
	descriptionKey := setting.Description.DeclaredKeyName()
	homepageKey := setting.Homepage.DeclaredKeyName()
	topicsKey := setting.Topics.DeclaredKeyName()
	pullRequestCreationKey := setting.PullRequestCreation.DeclaredKeyName()
	defaultBranchKey := setting.DefaultBranch.DeclaredKeyName()
	entries, err := d.mappingEntries(n, path, nil, declaredKeyNames(
		setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch,
		setting.SquashMergeCommit, setting.MergeCommit, setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired,
		setting.Description, setting.Homepage, setting.Topics, setting.IsTemplate, setting.HasPullRequests, setting.PullRequestCreation, setting.DefaultBranch))
	if err != nil {
		return General{}, err
	}
	var general General
	if err := d.boolFields(entries, path, []boolField{
		{setting.DeleteBranchOnMerge, &general.DeleteBranchOnMerge},
		{setting.AllowAutoMerge, &general.AllowAutoMerge},
		{setting.AllowSquashMerge, &general.AllowSquashMerge},
		{setting.AllowMergeCommit, &general.AllowMergeCommit},
		{setting.AllowRebaseMerge, &general.AllowRebaseMerge},
		{setting.AllowUpdateBranch, &general.AllowUpdateBranch},
	}); err != nil {
		return General{}, err
	}
	if value, ok := entries[squashMergeCommitKey]; ok {
		v, err := d.squashMergeCommit(value, path+"."+squashMergeCommitKey)
		if err != nil {
			return General{}, err
		}
		general.SquashMergeCommit = &v
	}
	if value, ok := entries[mergeCommitKey]; ok {
		v, err := d.mergeCommit(value, path+"."+mergeCommitKey)
		if err != nil {
			return General{}, err
		}
		general.MergeCommit = &v
	}
	if err := d.boolFields(entries, path, []boolField{
		{setting.HasIssues, &general.HasIssues},
		{setting.HasProjects, &general.HasProjects},
		{setting.HasWiki, &general.HasWiki},
		{setting.WebCommitSignoffRequired, &general.WebCommitSignoffRequired},
	}); err != nil {
		return General{}, err
	}
	if value, ok := entries[descriptionKey]; ok {
		v, err := d.freeFormValue(value, path+"."+descriptionKey, validateDescription)
		if err != nil {
			return General{}, err
		}
		general.Description = &v
	}
	if value, ok := entries[homepageKey]; ok {
		v, err := d.freeFormValue(value, path+"."+homepageKey, validateHomepage)
		if err != nil {
			return General{}, err
		}
		general.Homepage = &v
	}
	if value, ok := entries[topicsKey]; ok {
		if general.Topics, err = d.topicsValue(value, path+"."+topicsKey); err != nil {
			return General{}, err
		}
	}
	if err := d.boolFields(entries, path, []boolField{{setting.IsTemplate, &general.IsTemplate}, {setting.HasPullRequests, &general.HasPullRequests}}); err != nil {
		return General{}, err
	}
	if value, ok := entries[pullRequestCreationKey]; ok {
		v, err := enumValue(d, value, path+"."+pullRequestCreationKey, setting.ParsePullRequestCreationPolicy, "all or collaborators_only")
		if err != nil {
			return General{}, err
		}
		general.PullRequestCreationPolicy = &v
	}
	if value, ok := entries[defaultBranchKey]; ok {
		v, err := d.defaultBranchValue(value, path+"."+defaultBranchKey)
		if err != nil {
			return General{}, err
		}
		general.DefaultBranch = &v
	}
	for _, c := range settingdef.All().CombinationConstraints {
		if disablesEveryMember(general, c) {
			return General{}, invalid(n, path, "%s", everyMemberDisabledReason(c))
		}
	}
	return general, nil
}

// boolFields は、entries にある fields のキーを並びの順に真偽値として読み、最初の誤りを返す。
func (d document) boolFields(entries map[string]*yaml.Node, path string, fields []boolField) error {
	for _, field := range fields {
		name := field.key.DeclaredKeyName()
		value, ok := entries[name]
		if !ok {
			continue
		}
		v, err := d.boolValue(value, path+"."+name)
		if err != nil {
			return err
		}
		*field.dst = &v
	}
	return nil
}

// squashMergeCommit は squash merge のマージメッセージの設定グループを読む。
func (d document) squashMergeCommit(n *yaml.Node, path string) (setting.SquashMergeCommitDefault, error) {
	return mergeMessage(d, n, path,
		setting.ParseSquashMergeCommitTitle, "PR_TITLE or COMMIT_OR_PR_TITLE",
		setting.ParseSquashMergeCommitMessage, "PR_BODY, COMMIT_MESSAGES, or BLANK",
		setting.AcceptedSquashMergeCommitDefaults())
}

// mergeCommit は merge commit のマージメッセージの設定グループを読む。
func (d document) mergeCommit(n *yaml.Node, path string) (setting.MergeCommitDefault, error) {
	return mergeMessage(d, n, path,
		setting.ParseMergeCommitTitle, "PR_TITLE or MERGE_MESSAGE",
		setting.ParseMergeCommitMessage, "PR_BODY, PR_TITLE, or BLANK",
		setting.AcceptedMergeCommitDefaults())
}

// mergeMessage は、マージメッセージの設定グループを読む。必須のキーと誤りを示す順は YAML 設定仕様の General が定める。
func mergeMessage[T, M ~string](d document, n *yaml.Node, path string,
	parseTitle func(string) (T, bool), titles string,
	parseMessage func(string) (M, bool), messages string,
	accepted []setting.MergeMessage[T, M]) (setting.MergeMessage[T, M], error) {
	entries, err := d.mappingEntries(n, path, []string{"title", "message"}, nil)
	if err != nil {
		return setting.MergeMessage[T, M]{}, err
	}
	title, err := enumValue(d, entries["title"], path+".title", parseTitle, titles)
	if err != nil {
		return setting.MergeMessage[T, M]{}, err
	}
	message, err := enumValue(d, entries["message"], path+".message", parseMessage, messages)
	if err != nil {
		return setting.MergeMessage[T, M]{}, err
	}
	declared := setting.MergeMessage[T, M]{Title: title, Message: message}
	if !slices.Contains(accepted, declared) {
		combinations := make([]string, len(accepted))
		for i, a := range accepted {
			combinations[i] = fmt.Sprintf("%s with %s", a.Title, a.Message)
		}
		return setting.MergeMessage[T, M]{}, invalid(n, path, "title %s cannot be declared with message %s; GitHub accepts %s", title, message, joinAlternatives(combinations))
	}
	return declared, nil
}

// joinAlternatives は、3 つ以上の選択肢を「A, B, or C」の形に連ねる。
func joinAlternatives(items []string) string {
	last := len(items) - 1
	return strings.Join(items[:last], ", ") + ", or " + items[last]
}

// disablesEveryMember は、組み合わせの制約 c のメンバーをすべて宣言し、すべて false としているかを返す。
// GitHub はこの組み合わせを受け付けず、期待値だけで決まるため (YAML 設定仕様の General)、観測によらず拒否する。
// 宣言していないメンバーは観測によって有効でありうるため、ここでは拒否せず適用可能性が判断する。
func disablesEveryMember(general General, c settingdef.CombinationConstraint) bool {
	desired := DesiredState{General: general}
	for _, key := range c.Members {
		if v, ok := desired.value(key); !ok || v.Bool() {
			return false
		}
	}
	return true
}

// everyMemberDisabledReason は、組み合わせの制約 c のメンバーをすべて false とする宣言を拒否する理由を、制約ごとの文で返す。
func everyMemberDisabledReason(c settingdef.CombinationConstraint) string {
	if slices.Equal(c.Members, settingdef.MergeMethodsConstraint().Members) {
		return joinAll(declaredKeyNames(c.Members...)) + " cannot all be false; GitHub requires at least one merge method"
	}
	return invariant.Violated[string]("configuration: no reason for declaring every member of the combination constraint %v false", c.Members)
}

// joinAll は、3 つ以上の項目を「A, B, and C」の形に連ねる。
func joinAll(items []string) string {
	last := len(items) - 1
	return strings.Join(items[:last], ", ") + ", and " + items[last]
}
