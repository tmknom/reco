package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// generalIndent は、general の設定のキーの行の先頭に付けるインデント。
const generalIndent = "      "

// writeGeneral は general を書く。
func writeGeneral(b *strings.Builder, observed observation.Result) {
	b.WriteString(mappingLine("    ", setting.GeneralMappingKey))
	for _, key := range []setting.Key{setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch} {
		b.WriteString(boolKeyLine(generalIndent, key, repositoryValue(observed, key).Bool()))
	}
	squashMergeCommit := observation.Convert(repositorySetting(observed, setting.SquashMergeCommit), setting.Value.SquashMergeCommitDefault)
	if d, ok := squashMergeCommit.Value(); ok {
		writeMergeMessage(b, setting.SquashMergeCommit, string(d.Title), string(d.Message))
	} else {
		writeUnknownMergeMessage(b, setting.SquashMergeCommit, squashMergeCommit.UnavailableReason())
	}
	mergeCommit := observation.Convert(repositorySetting(observed, setting.MergeCommit), setting.Value.MergeCommitDefault)
	if d, ok := mergeCommit.Value(); ok {
		writeMergeMessage(b, setting.MergeCommit, string(d.Title), string(d.Message))
	} else {
		writeUnknownMergeMessage(b, setting.MergeCommit, mergeCommit.UnavailableReason())
	}
	for _, key := range []setting.Key{setting.HasIssues, setting.HasProjects, setting.HasWiki} {
		b.WriteString(boolKeyLine(generalIndent, key, repositoryValue(observed, key).Bool()))
	}
	writeOptionalBool(b, setting.WebCommitSignoffRequired, observation.Convert(repositorySetting(observed, setting.WebCommitSignoffRequired), setting.Value.Bool))
	// 説明と Homepage は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする
	b.WriteString(keyLine(generalIndent, setting.Description, quote(repositoryValue(observed, setting.Description).FreeForm())))
	b.WriteString(keyLine(generalIndent, setting.Homepage, quote(repositoryValue(observed, setting.Homepage).FreeForm())))
	writeTopics(b, observation.Convert(repositorySetting(observed, setting.Topics), setting.Value.Topics))
	writeOptionalBool(b, setting.IsTemplate, observation.Convert(repositorySetting(observed, setting.IsTemplate), setting.Value.Bool))
	writeOptionalBool(b, setting.HasPullRequests, observation.Convert(repositorySetting(observed, setting.HasPullRequests), setting.Value.Bool))
	writePullRequestCreationPolicy(b, observation.Convert(repositorySetting(observed, setting.PullRequestCreation), setting.Value.PullRequestCreationPolicy))
	// デフォルトブランチの名前も GitHub が返した reco の検証していない文字列のため、quote で一行にし、/ や # を含む名前もコメントに読まれないようにする
	b.WriteString(keyLine(generalIndent, setting.DefaultBranch, quote(repositoryValue(observed, setting.DefaultBranch).DefaultBranch())))
}

func writeMergeMessage(b *strings.Builder, key setting.Key, title, message string) {
	b.WriteString(mappingLine(generalIndent, key.DeclaredKeyName()))
	fmt.Fprintf(b, "        title: %s\n        message: %s\n", title, message)
}

// writeUnknownMergeMessage は、観測不能なマージメッセージを書く。
func writeUnknownMergeMessage(b *strings.Builder, key setting.Key, reason observation.UnavailableReason) {
	requireUnknownValue(key, reason)
	b.WriteString(commentedKeyLine(generalIndent, key, unknownValueText))
}

// writeOptionalBool は、公式の仕様が省略を許す真偽値の設定 key を書く。
// 値が返らなかったときの示し方は表示仕様の show が定める。
func writeOptionalBool(b *strings.Builder, key setting.Key, o observation.SettingObservation[bool]) {
	if v, ok := o.Value(); ok {
		b.WriteString(boolKeyLine(generalIndent, key, v))
		return
	}
	requireNotReturned(key, o.UnavailableReason())
	b.WriteString(commentedKeyLine(generalIndent, key, notReturnedText))
}

// writeTopics は topics を、GitHub が返した順のまま書く。値が返らなかったときの示し方は表示仕様の show が定める。
// Topic の名前は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする。
func writeTopics(b *strings.Builder, o observation.SettingObservation[[]string]) {
	topics, ok := o.Value()
	switch {
	case !ok:
		requireNotReturned(setting.Topics, o.UnavailableReason())
		b.WriteString(commentedKeyLine(generalIndent, setting.Topics, notReturnedText))
	case len(topics) == 0:
		b.WriteString(keyLine(generalIndent, setting.Topics, "[]"))
	default:
		b.WriteString(mappingLine(generalIndent, setting.Topics.DeclaredKeyName()))
		for _, topic := range topics {
			fmt.Fprintf(b, "        - %s\n", quote(topic))
		}
	}
}

// writePullRequestCreationPolicy は pull_request_creation_policy を書く。値が返らなかったときと知らない値のときの示し方は表示仕様の show が定める。
func writePullRequestCreationPolicy(b *strings.Builder, o observation.SettingObservation[setting.PullRequestCreationPolicy]) {
	if policy, ok := o.Value(); ok {
		b.WriteString(keyLine(generalIndent, setting.PullRequestCreation, string(policy)))
		return
	}
	if o.UnavailableReason() == observation.UnverifiableNotReturned {
		b.WriteString(commentedKeyLine(generalIndent, setting.PullRequestCreation, notReturnedText))
		return
	}
	requireUnknownValue(setting.PullRequestCreation, o.UnavailableReason())
	b.WriteString(commentedKeyLine(generalIndent, setting.PullRequestCreation, unknownValueText))
}
