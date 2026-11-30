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
	writeWebCommitSignoffRequired(b, g.WebCommitSignoffRequired)
	// 説明と Homepage は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値が次の行に見えないようにする
	fmt.Fprintf(b, "      description: %s\n      homepage: %s\n", quote(g.Description), quote(g.Homepage))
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

// writeWebCommitSignoffRequired は web_commit_signoff_required を書く。
// 値が返らなかったときの示し方は表示仕様の show が定める。
func writeWebCommitSignoffRequired(b *strings.Builder, o github.SettingObservation[bool]) {
	if required, ok := o.Value(); ok {
		fmt.Fprintf(b, "      web_commit_signoff_required: %t\n", required)
		return
	}
	requireNotReturned("web_commit_signoff_required", o.UnavailableReason())
	b.WriteString("      # web_commit_signoff_required: " + notReturnedText + "\n")
}

// writeUndeclarableGeneral は、general のうち設定宣言がまだ受け付けない設定を、未知のキーとして読ませないよう、案内の行に続けて YAML のコメントで書く。
// Topic の名前は GitHub が返した reco の検証していない文字列のため、quote で一行にし、改行を含む値がコメントの外に出ないようにする。
func writeUndeclarableGeneral(b *strings.Builder, g github.General) {
	b.WriteString("      # reco does not accept these general settings in the configuration file yet\n")
	writeUndeclarableTopics(b, g.Topics)
	b.WriteString(undeclarableBoolLine("is_template", g.IsTemplate))
	b.WriteString(undeclarableBoolLine("has_pull_requests", g.HasPullRequests))
	writeUndeclarablePullRequestCreationPolicy(b, g.PullRequestCreationPolicy)
}

// writeUndeclarableTopics は、コメントにした topics を書く。
func writeUndeclarableTopics(b *strings.Builder, o github.SettingObservation[[]string]) {
	topics, ok := o.Value()
	switch {
	case !ok:
		requireNotReturned("topics", o.UnavailableReason())
		b.WriteString("      # topics: " + notReturnedText + "\n")
	case len(topics) == 0:
		b.WriteString("      # topics: []\n")
	default:
		b.WriteString("      # topics:\n")
		for _, topic := range topics {
			fmt.Fprintf(b, "      #   - %s\n", quote(topic))
		}
	}
}

// undeclarableBoolLine は、コメントにした真偽値の設定 key の行を返す。
func undeclarableBoolLine(key string, o github.SettingObservation[bool]) string {
	if v, ok := o.Value(); ok {
		return fmt.Sprintf("      # %s: %t\n", key, v)
	}
	requireNotReturned(key, o.UnavailableReason())
	return "      # " + key + ": " + notReturnedText + "\n"
}

// writeUndeclarablePullRequestCreationPolicy は、コメントにした pull_request_creation_policy を書く。
func writeUndeclarablePullRequestCreationPolicy(b *strings.Builder, o github.SettingObservation[setting.PullRequestCreationPolicy]) {
	if policy, ok := o.Value(); ok {
		fmt.Fprintf(b, "      # pull_request_creation_policy: %s\n", policy)
		return
	}
	if o.UnavailableReason() == github.UnavailableNotReturned {
		b.WriteString("      # pull_request_creation_policy: " + notReturnedText + "\n")
		return
	}
	requireUnknownValue("pull_request_creation_policy", o.UnavailableReason())
	b.WriteString("      # pull_request_creation_policy: " + unknownValueText + "\n")
}

// requireNotReturned は、観測不能の理由が、省略を許された値が返らなかったことであると確かめる。
// 観測は値の欠落だけをその設定の観測不能にするため、ほかの理由をこの文言で黙って示さないよう止まる。
func requireNotReturned(key string, reason github.UnavailableReason) {
	if reason != github.UnavailableNotReturned {
		invariant.Violated[struct{}]("show: undefined unavailable reason %d for %s", int(reason), key)
	}
}
