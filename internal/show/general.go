package show

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// writeGeneral は general を書く。
func writeGeneral(b *strings.Builder, observed observation.Result) {
	fmt.Fprintf(b, "    general:\n      delete_branch_on_merge: %t\n      allow_auto_merge: %t\n"+
		"      allow_squash_merge: %t\n      allow_merge_commit: %t\n      allow_rebase_merge: %t\n      allow_update_branch: %t\n",
		repositoryValue(observed, setting.DeleteBranchOnMerge).Bool(), repositoryValue(observed, setting.AllowAutoMerge).Bool(),
		repositoryValue(observed, setting.AllowSquashMerge).Bool(), repositoryValue(observed, setting.AllowMergeCommit).Bool(),
		repositoryValue(observed, setting.AllowRebaseMerge).Bool(), repositoryValue(observed, setting.AllowUpdateBranch).Bool())
	squashMergeCommit := observation.Convert(repositorySetting(observed, setting.SquashMergeCommit), setting.Value.SquashMergeCommitDefault)
	if d, ok := squashMergeCommit.Value(); ok {
		writeMergeMessage(b, "squash_merge_commit", string(d.Title), string(d.Message))
	} else {
		writeUnknownMergeMessage(b, "squash_merge_commit", squashMergeCommit.UnavailableReason())
	}
	mergeCommit := observation.Convert(repositorySetting(observed, setting.MergeCommit), setting.Value.MergeCommitDefault)
	if d, ok := mergeCommit.Value(); ok {
		writeMergeMessage(b, "merge_commit", string(d.Title), string(d.Message))
	} else {
		writeUnknownMergeMessage(b, "merge_commit", mergeCommit.UnavailableReason())
	}
	fmt.Fprintf(b, "      has_issues: %t\n      has_projects: %t\n      has_wiki: %t\n",
		repositoryValue(observed, setting.HasIssues).Bool(), repositoryValue(observed, setting.HasProjects).Bool(), repositoryValue(observed, setting.HasWiki).Bool())
	writeOptionalBool(b, "web_commit_signoff_required", observation.Convert(repositorySetting(observed, setting.WebCommitSignoffRequired), setting.Value.Bool))
	// 説明と Homepage は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする
	fmt.Fprintf(b, "      description: %s\n      homepage: %s\n",
		quote(repositoryValue(observed, setting.Description).FreeForm()), quote(repositoryValue(observed, setting.Homepage).FreeForm()))
	writeTopics(b, observation.Convert(repositorySetting(observed, setting.Topics), setting.Value.Topics))
	writeOptionalBool(b, "is_template", observation.Convert(repositorySetting(observed, setting.IsTemplate), setting.Value.Bool))
	writeOptionalBool(b, "has_pull_requests", observation.Convert(repositorySetting(observed, setting.HasPullRequests), setting.Value.Bool))
	writePullRequestCreationPolicy(b, observation.Convert(repositorySetting(observed, setting.PullRequestCreation), setting.Value.PullRequestCreationPolicy))
	// デフォルトブランチの名前も GitHub が返した reco の検証していない文字列のため、quote で一行にし、/ や # を含む名前もコメントに読まれないようにする
	fmt.Fprintf(b, "      default_branch: %s\n", quote(repositoryValue(observed, setting.DefaultBranch).DefaultBranch()))
}

func writeMergeMessage(b *strings.Builder, key, title, message string) {
	fmt.Fprintf(b, "      %s:\n        title: %s\n        message: %s\n", key, title, message)
}

// writeUnknownMergeMessage は、観測不能なマージメッセージを書く。
func writeUnknownMergeMessage(b *strings.Builder, key string, reason observation.UnavailableReason) {
	requireUnknownValue(key, reason)
	fmt.Fprintf(b, "      # %s: %s\n", key, unknownValueText)
}

// writeOptionalBool は、公式の仕様が省略を許す真偽値の設定 key を書く。
// 値が返らなかったときの示し方は表示仕様の show が定める。
func writeOptionalBool(b *strings.Builder, key string, o observation.SettingObservation[bool]) {
	if v, ok := o.Value(); ok {
		fmt.Fprintf(b, "      %s: %t\n", key, v)
		return
	}
	requireNotReturned(key, o.UnavailableReason())
	b.WriteString("      # " + key + ": " + notReturnedText + "\n")
}

// writeTopics は topics を、GitHub が返した順のまま書く。値が返らなかったときの示し方は表示仕様の show が定める。
// Topic の名前は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする。
func writeTopics(b *strings.Builder, o observation.SettingObservation[[]string]) {
	topics, ok := o.Value()
	switch {
	case !ok:
		requireNotReturned("topics", o.UnavailableReason())
		b.WriteString("      # topics: " + notReturnedText + "\n")
	case len(topics) == 0:
		b.WriteString("      topics: []\n")
	default:
		b.WriteString("      topics:\n")
		for _, topic := range topics {
			fmt.Fprintf(b, "        - %s\n", quote(topic))
		}
	}
}

// writePullRequestCreationPolicy は pull_request_creation_policy を書く。値が返らなかったときと知らない値のときの示し方は表示仕様の show が定める。
func writePullRequestCreationPolicy(b *strings.Builder, o observation.SettingObservation[setting.PullRequestCreationPolicy]) {
	if policy, ok := o.Value(); ok {
		fmt.Fprintf(b, "      pull_request_creation_policy: %s\n", policy)
		return
	}
	if o.UnavailableReason() == observation.UnverifiableNotReturned {
		b.WriteString("      # pull_request_creation_policy: " + notReturnedText + "\n")
		return
	}
	requireUnknownValue("pull_request_creation_policy", o.UnavailableReason())
	b.WriteString("      # pull_request_creation_policy: " + unknownValueText + "\n")
}
