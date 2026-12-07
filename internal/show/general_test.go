package show

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteGeneral(t *testing.T) {
	// generalOf は、真偽値の設定を false、説明と Homepage を "" にし、homepage より後ろに書く設定を観測値にした General に、options を当てる。
	// 後ろの設定の行の書き方は各 write 関数のテストが確かめ、ここでは書く位置だけを確かめる。
	generalOf := func(options ...observationtest.Option) observation.Result {
		unset := []observationtest.Option{
			boolSetting(setting.DeleteBranchOnMerge, false), boolSetting(setting.AllowAutoMerge, false), boolSetting(setting.AllowSquashMerge, false),
			boolSetting(setting.AllowMergeCommit, false), boolSetting(setting.AllowRebaseMerge, false), boolSetting(setting.AllowUpdateBranch, false),
			boolSetting(setting.HasIssues, false), boolSetting(setting.HasProjects, false), boolSetting(setting.HasWiki, false),
			observationtest.Setting(setting.Description, setting.FreeFormValue("")), observationtest.Setting(setting.Homepage, setting.FreeFormValue("")),
			observationtest.Setting(setting.Topics, setting.TopicsValue([]string{})),
			boolSetting(setting.IsTemplate, false),
			boolSetting(setting.HasPullRequests, true),
			observationtest.Setting(setting.PullRequestCreation, setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyAll)),
			observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main")),
		}
		return observationtest.ResultOf(append(unset, options...)...)
	}
	squashMergeCommit := func(title setting.SquashMergeCommitTitle, message setting.SquashMergeCommitMessage) observationtest.Option {
		return observationtest.Setting(setting.SquashMergeCommit, setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: title, Message: message}))
	}
	mergeCommit := func(title setting.MergeCommitTitle, message setting.MergeCommitMessage) observationtest.Option {
		return observationtest.Setting(setting.MergeCommit, setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: title, Message: message}))
	}
	const trailingLines = "      topics: []\n" +
		"      is_template: false\n" +
		"      has_pull_requests: true\n" +
		"      pull_request_creation_policy: all\n" +
		"      default_branch: \"main\"\n"
	cases := []struct {
		name    string
		general []observationtest.Option
		want    string
	}{
		{
			name: "every general setting is shown as a value in the order of the configuration",
			general: []observationtest.Option{
				boolSetting(setting.DeleteBranchOnMerge, true), boolSetting(setting.AllowSquashMerge, true), boolSetting(setting.AllowRebaseMerge, true),
				squashMergeCommit(setting.SquashMergeCommitTitleCommitOrPRTitle, setting.SquashMergeCommitMessageCommitMessages),
				mergeCommit(setting.MergeCommitTitleMergeMessage, setting.MergeCommitMessagePRTitle),
				boolSetting(setting.HasIssues, true), boolSetting(setting.HasWiki, true), boolSetting(setting.WebCommitSignoffRequired, false),
				observationtest.Setting(setting.Description, setting.FreeFormValue("Repository Configurator")),
				observationtest.Setting(setting.Homepage, setting.FreeFormValue("https://example.com/")),
			},
			want: "    general:\n" +
				"      delete_branch_on_merge: true\n" +
				"      allow_auto_merge: false\n" +
				"      allow_squash_merge: true\n" +
				"      allow_merge_commit: false\n" +
				"      allow_rebase_merge: true\n" +
				"      allow_update_branch: false\n" +
				"      squash_merge_commit:\n" +
				"        title: COMMIT_OR_PR_TITLE\n" +
				"        message: COMMIT_MESSAGES\n" +
				"      merge_commit:\n" +
				"        title: MERGE_MESSAGE\n" +
				"        message: PR_TITLE\n" +
				"      has_issues: true\n" +
				"      has_projects: false\n" +
				"      has_wiki: true\n" +
				"      web_commit_signoff_required: false\n" +
				"      description: \"Repository Configurator\"\n" +
				"      homepage: \"https://example.com/\"\n",
		},
		{
			name: "opposite values are shown as observed",
			general: []observationtest.Option{
				boolSetting(setting.AllowAutoMerge, true), boolSetting(setting.AllowMergeCommit, true), boolSetting(setting.AllowUpdateBranch, true),
				squashMergeCommit(setting.SquashMergeCommitTitlePRTitle, setting.SquashMergeCommitMessagePRBody),
				mergeCommit(setting.MergeCommitTitlePRTitle, setting.MergeCommitMessageBlank),
				boolSetting(setting.HasProjects, true), boolSetting(setting.WebCommitSignoffRequired, true),
			},
			want: "    general:\n" +
				"      delete_branch_on_merge: false\n" +
				"      allow_auto_merge: true\n" +
				"      allow_squash_merge: false\n" +
				"      allow_merge_commit: true\n" +
				"      allow_rebase_merge: false\n" +
				"      allow_update_branch: true\n" +
				"      squash_merge_commit:\n" +
				"        title: PR_TITLE\n" +
				"        message: PR_BODY\n" +
				"      merge_commit:\n" +
				"        title: PR_TITLE\n" +
				"        message: BLANK\n" +
				"      has_issues: false\n" +
				"      has_projects: true\n" +
				"      has_wiki: false\n" +
				"      web_commit_signoff_required: true\n" +
				"      description: \"\"\n" +
				"      homepage: \"\"\n",
		},
		{
			name: "unknown squash merge message is shown as unavailable on its own line",
			general: []observationtest.Option{
				boolSetting(setting.AllowSquashMerge, true),
				observationtest.Unavailable(setting.SquashMergeCommit, observation.UnverifiableUnknownValue),
				mergeCommit(setting.MergeCommitTitleMergeMessage, setting.MergeCommitMessagePRTitle),
				boolSetting(setting.HasIssues, true), boolSetting(setting.HasProjects, true), boolSetting(setting.HasWiki, true),
				boolSetting(setting.WebCommitSignoffRequired, true),
			},
			want: "    general:\n" +
				"      delete_branch_on_merge: false\n" +
				"      allow_auto_merge: false\n" +
				"      allow_squash_merge: true\n" +
				"      allow_merge_commit: false\n" +
				"      allow_rebase_merge: false\n" +
				"      allow_update_branch: false\n" +
				"      # squash_merge_commit: unavailable (GitHub returned a value that reco does not know)\n" +
				"      merge_commit:\n" +
				"        title: MERGE_MESSAGE\n" +
				"        message: PR_TITLE\n" +
				"      has_issues: true\n" +
				"      has_projects: true\n" +
				"      has_wiki: true\n" +
				"      web_commit_signoff_required: true\n" +
				"      description: \"\"\n" +
				"      homepage: \"\"\n",
		},
		{
			name: "unknown merge commit message is shown as unavailable",
			general: []observationtest.Option{
				boolSetting(setting.AllowMergeCommit, true),
				squashMergeCommit(setting.SquashMergeCommitTitlePRTitle, setting.SquashMergeCommitMessageBlank),
				observationtest.Unavailable(setting.MergeCommit, observation.UnverifiableUnknownValue),
				boolSetting(setting.WebCommitSignoffRequired, false),
			},
			want: "    general:\n" +
				"      delete_branch_on_merge: false\n" +
				"      allow_auto_merge: false\n" +
				"      allow_squash_merge: false\n" +
				"      allow_merge_commit: true\n" +
				"      allow_rebase_merge: false\n" +
				"      allow_update_branch: false\n" +
				"      squash_merge_commit:\n" +
				"        title: PR_TITLE\n" +
				"        message: BLANK\n" +
				"      # merge_commit: unavailable (GitHub returned a value that reco does not know)\n" +
				"      has_issues: false\n" +
				"      has_projects: false\n" +
				"      has_wiki: false\n" +
				"      web_commit_signoff_required: false\n" +
				"      description: \"\"\n" +
				"      homepage: \"\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeGeneral(&b, generalOf(tc.general...))
			if got, want := b.String(), tc.want+trailingLines; got != want {
				t.Errorf("writeGeneral() =\n%s\nwant\n%s", got, want)
			}
		})
	}

	t.Run("merge message unavailable for a reason other than an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeGeneral() did not panic for a merge message unavailable because the repository is private")
			}
		}()
		writeGeneral(&strings.Builder{}, generalOf(
			observationtest.Unavailable(setting.SquashMergeCommit, observation.RepositoryVisibility(observation.VisibilityPrivate)),
			mergeCommit(setting.MergeCommitTitleMergeMessage, setting.MergeCommitMessagePRTitle),
			boolSetting(setting.WebCommitSignoffRequired, false),
		))
	})

	// 説明は取得条件を持たず、観測不能を示す行がないため、既定値の "" で埋めて示さない。止まった設定が分かるよう、止まる文言が設定を示すことまで確かめる
	t.Run("description unavailable stops naming the setting without filling a value", func(t *testing.T) {
		defer func() {
			if message, ok := recover().(string); !ok || !strings.Contains(message, string(setting.Description)) {
				t.Errorf("writeGeneral() stopped with %v, want an invariant violation naming %s", message, setting.Description)
			}
		}()
		writeGeneral(&strings.Builder{}, generalOf(
			squashMergeCommit(setting.SquashMergeCommitTitlePRTitle, setting.SquashMergeCommitMessageBlank),
			mergeCommit(setting.MergeCommitTitleMergeMessage, setting.MergeCommitMessagePRTitle),
			boolSetting(setting.WebCommitSignoffRequired, false),
			observationtest.Unavailable(setting.Description, observation.UnverifiableNotReturned),
		))
	})
}

//trace:checks FR-004 QR-002
func TestWriteOptionalBool(t *testing.T) {
	cases := []struct {
		name     string
		observed observation.SettingObservation[bool]
		want     string
	}{
		{name: "observed value is shown as a value line", observed: observation.Observed(true), want: "      is_template: true\n"},
		{
			name:     "value not returned is unavailable as a comment",
			observed: observation.Unavailable[bool](observation.UnverifiableNotReturned),
			want:     "      # is_template: unavailable (GitHub did not return the value)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeOptionalBool(&b, "is_template", tc.observed)
			if got := b.String(); got != tc.want {
				t.Errorf("writeOptionalBool() =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}

	// 観測が作らない理由を、別の理由の文言で黙って示さない
	t.Run("value unavailable for a reason other than not returned panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeOptionalBool() did not panic")
			}
		}()
		writeOptionalBool(&strings.Builder{}, "is_template", observation.Unavailable[bool](observation.UnverifiableUnknownValue))
	})
}

//trace:checks FR-004 QR-002
func TestWriteTopics(t *testing.T) {
	cases := []struct {
		name   string
		topics observation.SettingObservation[[]string]
		want   string
	}{
		{
			name:   "topics are shown as a sequence of quoted names in the returned order",
			topics: observation.Observed([]string{"github", "cli"}),
			want:   "      topics:\n        - \"github\"\n        - \"cli\"\n",
		},
		{
			name:   "empty topics are shown as an empty sequence",
			topics: observation.Observed([]string{}),
			want:   "      topics: []\n",
		},
		{
			name:   "topics not returned are unavailable as a comment",
			topics: observation.Unavailable[[]string](observation.UnverifiableNotReturned),
			want:   "      # topics: unavailable (GitHub did not return the value)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeTopics(&b, tc.topics)
			if got := b.String(); got != tc.want {
				t.Errorf("writeTopics() =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}

	// 観測が作らない理由を、別の理由の文言で黙って示さない
	t.Run("topics unavailable as an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeTopics() did not panic")
			}
		}()
		writeTopics(&strings.Builder{}, observation.Unavailable[[]string](observation.UnverifiableUnknownValue))
	})
}

// Topics の名前は、設定宣言の YAML として元の値に読み戻せ、改行を含んでも次の行に見えない。
//
//trace:checks FR-004 QR-002
func TestWriteTopics_TextReadsBack(t *testing.T) {
	// 改行のあとにキーを模した行を続ける
	names := []string{"a\n      is_template: false", "b"}
	var b strings.Builder
	writeTopics(&b, observation.Observed(names))
	if lines := strings.Count(b.String(), "\n"); lines != 3 {
		t.Errorf("writeTopics() wrote %d lines, want 3:\n%s", lines, b.String())
	}
	var got struct {
		Topics     []string `yaml:"topics"`
		IsTemplate *bool    `yaml:"is_template"`
	}
	if err := yaml.Unmarshal([]byte(b.String()), &got); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v\n%s", err, b.String())
	}
	if !reflect.DeepEqual(got.Topics, names) || got.IsTemplate != nil {
		t.Errorf("read back = %+v, want topics %q and no is_template", got, names)
	}
}

//trace:checks FR-004 QR-002
func TestWritePullRequestCreationPolicy(t *testing.T) {
	cases := []struct {
		name     string
		observed observation.SettingObservation[setting.PullRequestCreationPolicy]
		want     string
	}{
		{
			name:     "observed policy is shown as a value line",
			observed: observation.Observed(setting.PullRequestCreationPolicyCollaboratorsOnly),
			want:     "      pull_request_creation_policy: collaborators_only\n",
		},
		{
			name:     "policy not returned is unavailable as a comment",
			observed: observation.Unavailable[setting.PullRequestCreationPolicy](observation.UnverifiableNotReturned),
			want:     "      # pull_request_creation_policy: unavailable (GitHub did not return the value)\n",
		},
		{
			name:     "unknown policy is unavailable as a comment",
			observed: observation.Unavailable[setting.PullRequestCreationPolicy](observation.UnverifiableUnknownValue),
			want:     "      # pull_request_creation_policy: unavailable (GitHub returned a value that reco does not know)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writePullRequestCreationPolicy(&b, tc.observed)
			if got := b.String(); got != tc.want {
				t.Errorf("writePullRequestCreationPolicy() =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}

	// 観測が作らない理由を、別の理由の文言で黙って示さない
	t.Run("policy unavailable for another reason panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writePullRequestCreationPolicy() did not panic")
			}
		}()
		writePullRequestCreationPolicy(&strings.Builder{}, observation.Unavailable[setting.PullRequestCreationPolicy](observation.RepositoryVisibility(observation.VisibilityPrivate)))
	})
}

// 説明、Homepage、デフォルトブランチの値の行は、設定宣言の YAML として元の値に読み戻せ、改行を含んでも次の行に見えず、# を含んでもコメントに読まれない。
//
//trace:checks FR-004 QR-002
func TestWriteGeneral_TextReadsBack(t *testing.T) {
	const (
		// 先頭の空白、引用符、#、:、改行。改行のあとにキーを模した行を続ける
		description = " a \"b\" #c: d\nhas_issues: true"
		// GitHub が Homepage にそのまま保存する U+0000、タブ、改行と、4バイトの文字
		homepage = "h\x00\t\nx\U0001F600"
		// Git がブランチ名に許す / と #。引用しなければ、先頭の # で値の全体がコメントに読まれる
		defaultBranch = "#hotfix/v1.0"
	)
	observed := observationtest.ResultOf(
		boolSetting(setting.HasIssues, false),
		observationtest.Setting(setting.Description, setting.FreeFormValue(description)),
		observationtest.Setting(setting.Homepage, setting.FreeFormValue(homepage)),
		observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue(defaultBranch)),
	)
	var b strings.Builder
	b.WriteString("repositories:\n  - name: owner/repo\n")
	writeGeneral(&b, observed)
	var got struct {
		Repositories []struct {
			General struct {
				HasIssues     bool   `yaml:"has_issues"`
				Description   string `yaml:"description"`
				Homepage      string `yaml:"homepage"`
				DefaultBranch string `yaml:"default_branch"`
			} `yaml:"general"`
		} `yaml:"repositories"`
	}
	if err := yaml.Unmarshal([]byte(b.String()), &got); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v\n%s", err, b.String())
	}
	general := got.Repositories[0].General
	if general.Description != description || general.Homepage != homepage || general.DefaultBranch != defaultBranch || general.HasIssues {
		t.Errorf("read back = %+v, want description %q, homepage %q, default_branch %q, and has_issues false", general, description, homepage, defaultBranch)
	}
}

// boolSetting は、真偽値のリポジトリ設定 key を観測値 value にする。
func boolSetting(key setting.Key, value bool) observationtest.Option {
	return observationtest.Setting(key, setting.BoolValue(value))
}
