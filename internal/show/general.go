package show

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// notReturnedText は、公式の仕様が省略を許す値を GitHub が返さなかった設定の、値の位置に示す文言。
const notReturnedText = "unavailable (GitHub did not return the value)"

// writeGeneral は general を書く。
func writeGeneral(b *strings.Builder, g github.General) {
	fmt.Fprintf(b, "    general:\n      delete_branch_on_merge: %t\n      allow_auto_merge: %t\n"+
		"      allow_squash_merge: %t\n      allow_merge_commit: %t\n      allow_rebase_merge: %t\n      allow_update_branch: %t\n",
		g.DeleteBranchOnMerge, g.AllowAutoMerge, g.AllowSquashMerge, g.AllowMergeCommit, g.AllowRebaseMerge, g.AllowUpdateBranch)
	if d, ok := g.SquashMergeCommitDefault.Value(); ok {
		writeMergeMessage(b, "squash_merge_commit", string(d.Title), string(d.Message))
	} else {
		writeUnknownMergeMessage(b, "squash_merge_commit", g.SquashMergeCommitDefault.UnavailableReason())
	}
	if d, ok := g.MergeCommitDefault.Value(); ok {
		writeMergeMessage(b, "merge_commit", string(d.Title), string(d.Message))
	} else {
		writeUnknownMergeMessage(b, "merge_commit", g.MergeCommitDefault.UnavailableReason())
	}
	fmt.Fprintf(b, "      has_issues: %t\n      has_projects: %t\n      has_wiki: %t\n", g.HasIssues, g.HasProjects, g.HasWiki)
	writeOptionalBool(b, "web_commit_signoff_required", g.WebCommitSignoffRequired)
	// 説明と Homepage は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする
	fmt.Fprintf(b, "      description: %s\n      homepage: %s\n", quote(g.Description), quote(g.Homepage))
	writeTopics(b, g.Topics)
	writeOptionalBool(b, "is_template", g.IsTemplate)
	writeOptionalBool(b, "has_pull_requests", g.HasPullRequests)
	writePullRequestCreationPolicy(b, g.PullRequestCreationPolicy)
	// デフォルトブランチの名前も GitHub が返した reco の検証していない文字列のため、quote で一行にし、/ や # を含む名前もコメントに読まれないようにする
	fmt.Fprintf(b, "      default_branch: %s\n", quote(g.DefaultBranch))
	writeUndeclarableGeneral(b, g)
}

func writeMergeMessage(b *strings.Builder, key, title, message string) {
	fmt.Fprintf(b, "      %s:\n        title: %s\n        message: %s\n", key, title, message)
}

// writeUnknownMergeMessage は、観測不能なマージメッセージを書く。
func writeUnknownMergeMessage(b *strings.Builder, key string, reason github.UnavailableReason) {
	requireUnknownValue(key, reason)
	fmt.Fprintf(b, "      # %s: %s\n", key, unknownValueText)
}

// writeOptionalBool は、公式の仕様が省略を許す真偽値の設定 key を書く。
// 値が返らなかったときの示し方は表示仕様の show が定める。
func writeOptionalBool(b *strings.Builder, key string, o github.SettingObservation[bool]) {
	if v, ok := o.Value(); ok {
		fmt.Fprintf(b, "      %s: %t\n", key, v)
		return
	}
	requireNotReturned(key, o.UnavailableReason())
	b.WriteString("      # " + key + ": " + notReturnedText + "\n")
}

// writeTopics は topics を、GitHub が返した順のまま書く。値が返らなかったときの示し方は表示仕様の show が定める。
// Topic の名前は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする。
func writeTopics(b *strings.Builder, o github.SettingObservation[[]string]) {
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
func writePullRequestCreationPolicy(b *strings.Builder, o github.SettingObservation[setting.PullRequestCreationPolicy]) {
	if policy, ok := o.Value(); ok {
		fmt.Fprintf(b, "      pull_request_creation_policy: %s\n", policy)
		return
	}
	if o.UnavailableReason() == github.UnavailableNotReturned {
		b.WriteString("      # pull_request_creation_policy: " + notReturnedText + "\n")
		return
	}
	requireUnknownValue("pull_request_creation_policy", o.UnavailableReason())
	b.WriteString("      # pull_request_creation_policy: " + unknownValueText + "\n")
}

// writeUndeclarableGeneral は、general のうち設定宣言が受け付けない設定を、表示仕様の show が定める形 (案内の行に続く YAML のコメント) で書く。
func writeUndeclarableGeneral(b *strings.Builder, g github.General) {
	b.WriteString("      # reco does not accept these general settings in the configuration file yet\n")
	fmt.Fprintf(b, "      # archived: %t\n", g.Archived)
}

// requireNotReturned は、観測不能の理由が、省略を許された値が返らなかったことであると確かめる。
// 観測は値の欠落だけをその設定の観測不能にするため、ほかの理由をこの文言で黙って示さないよう止まる。
func requireNotReturned(key string, reason github.UnavailableReason) {
	if reason != github.UnavailableNotReturned {
		invariant.Violated[struct{}]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
}
