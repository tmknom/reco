package show

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteGeneral(t *testing.T) {
	// withUndeclarable は、宣言を受け付けない4設定を観測値にする。4設定の行の書き方は TestWriteUndeclarableGeneral が確かめ、ここでは書く位置だけを確かめる。
	withUndeclarable := func(g github.General) github.General {
		g.Topics = github.Observed([]string{})
		g.IsTemplate = github.Observed(false)
		g.HasPullRequests = github.Observed(true)
		g.PullRequestCreationPolicy = github.Observed(setting.PullRequestCreationPolicyAll)
		return g
	}
	const undeclarableLines = "      # reco does not accept these general settings in the configuration file yet\n" +
		"      # topics: []\n" +
		"      # is_template: false\n" +
		"      # has_pull_requests: true\n" +
		"      # pull_request_creation_policy: all\n"
	cases := []struct {
		name    string
		general github.General
		want    string
	}{
		{
			name: "every general setting is shown as a value in the order of the configuration",
			general: github.General{
				DeleteBranchOnMerge: true, AllowAutoMerge: false, AllowSquashMerge: true, AllowMergeCommit: false, AllowRebaseMerge: true, AllowUpdateBranch: false,
				SquashMergeCommitDefault: github.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
				MergeCommitDefault:       github.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
				HasIssues:                true, HasProjects: false, HasWiki: true, WebCommitSignoffRequired: github.Observed(false),
				Description: "Repository Configurator", Homepage: "https://example.com/",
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
			general: github.General{
				DeleteBranchOnMerge: false, AllowAutoMerge: true, AllowSquashMerge: false, AllowMergeCommit: true, AllowRebaseMerge: false, AllowUpdateBranch: true,
				SquashMergeCommitDefault: github.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}),
				MergeCommitDefault:       github.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessageBlank}),
				HasIssues:                false, HasProjects: true, HasWiki: false, WebCommitSignoffRequired: github.Observed(true),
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
			name: "unknown squash merge message and missing signoff are shown as unavailable on their own lines",
			general: github.General{
				AllowSquashMerge:         true,
				SquashMergeCommitDefault: github.Unavailable[setting.SquashMergeCommitDefault](github.UnavailableUnknownValue),
				MergeCommitDefault:       github.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
				HasIssues:                true, HasProjects: true, HasWiki: true,
				WebCommitSignoffRequired: github.Unavailable[bool](github.UnavailableNotReturned),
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
				"      # web_commit_signoff_required: unavailable (GitHub did not return the value)\n" +
				"      description: \"\"\n" +
				"      homepage: \"\"\n",
		},
		{
			name: "unknown merge commit message is shown as unavailable",
			general: github.General{
				AllowMergeCommit:         true,
				SquashMergeCommitDefault: github.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}),
				MergeCommitDefault:       github.Unavailable[setting.MergeCommitDefault](github.UnavailableUnknownValue),
				WebCommitSignoffRequired: github.Observed(false),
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
			writeGeneral(&b, withUndeclarable(tc.general))
			if got, want := b.String(), tc.want+undeclarableLines; got != want {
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
		writeGeneral(&strings.Builder{}, withUndeclarable(github.General{
			SquashMergeCommitDefault: github.Unavailable[setting.SquashMergeCommitDefault](github.UnavailablePrivateRepository),
			MergeCommitDefault:       github.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
			WebCommitSignoffRequired: github.Observed(false),
		}))
	})

	t.Run("signoff unavailable for a reason other than not returned panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeGeneral() did not panic for the signoff unavailable because of an unknown value")
			}
		}()
		writeGeneral(&strings.Builder{}, withUndeclarable(github.General{
			SquashMergeCommitDefault: github.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}),
			MergeCommitDefault:       github.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
			WebCommitSignoffRequired: github.Unavailable[bool](github.UnavailableUnknownValue),
		}))
	})
}

//trace:checks FR-004 QR-002
func TestWriteUndeclarableGeneral(t *testing.T) {
	const guide = "      # reco does not accept these general settings in the configuration file yet\n"
	observed := github.General{
		Topics:     github.Observed([]string{"github", "cli"}),
		IsTemplate: github.Observed(true), HasPullRequests: github.Observed(false),
		PullRequestCreationPolicy: github.Observed(setting.PullRequestCreationPolicyCollaboratorsOnly),
	}
	cases := []struct {
		name string
		// makeCase は、observed のうちケースの対象の設定だけを書き換える。
		makeCase func(*github.General)
		want     string
	}{
		{
			name:     "every setting is a comment after the guide line, with topics in the returned order",
			makeCase: func(*github.General) {},
			want: guide +
				"      # topics:\n" +
				"      #   - \"github\"\n" +
				"      #   - \"cli\"\n" +
				"      # is_template: true\n" +
				"      # has_pull_requests: false\n" +
				"      # pull_request_creation_policy: collaborators_only\n",
		},
		{
			name: "empty topics are shown as an empty sequence",
			makeCase: func(g *github.General) {
				g.Topics = github.Observed([]string{})
			},
			want: guide +
				"      # topics: []\n" +
				"      # is_template: true\n" +
				"      # has_pull_requests: false\n" +
				"      # pull_request_creation_policy: collaborators_only\n",
		},
		{
			name:     "topics not returned is unavailable on its own line",
			makeCase: func(g *github.General) { g.Topics = github.Unavailable[[]string](github.UnavailableNotReturned) },
			want: guide +
				"      # topics: unavailable (GitHub did not return the value)\n" +
				"      # is_template: true\n" +
				"      # has_pull_requests: false\n" +
				"      # pull_request_creation_policy: collaborators_only\n",
		},
		{
			name:     "is_template not returned is unavailable on its own line",
			makeCase: func(g *github.General) { g.IsTemplate = github.Unavailable[bool](github.UnavailableNotReturned) },
			want: guide +
				"      # topics:\n" +
				"      #   - \"github\"\n" +
				"      #   - \"cli\"\n" +
				"      # is_template: unavailable (GitHub did not return the value)\n" +
				"      # has_pull_requests: false\n" +
				"      # pull_request_creation_policy: collaborators_only\n",
		},
		{
			name: "pull_request_creation_policy not returned is unavailable as not returned",
			makeCase: func(g *github.General) {
				g.PullRequestCreationPolicy = github.Unavailable[setting.PullRequestCreationPolicy](github.UnavailableNotReturned)
			},
			want: guide +
				"      # topics:\n" +
				"      #   - \"github\"\n" +
				"      #   - \"cli\"\n" +
				"      # is_template: true\n" +
				"      # has_pull_requests: false\n" +
				"      # pull_request_creation_policy: unavailable (GitHub did not return the value)\n",
		},
		{
			name: "unknown pull_request_creation_policy is unavailable as an unknown value",
			makeCase: func(g *github.General) {
				g.PullRequestCreationPolicy = github.Unavailable[setting.PullRequestCreationPolicy](github.UnavailableUnknownValue)
			},
			want: guide +
				"      # topics:\n" +
				"      #   - \"github\"\n" +
				"      #   - \"cli\"\n" +
				"      # is_template: true\n" +
				"      # has_pull_requests: false\n" +
				"      # pull_request_creation_policy: unavailable (GitHub returned a value that reco does not know)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := observed
			tc.makeCase(&g)
			var b strings.Builder
			writeUndeclarableGeneral(&b, g)
			if got := b.String(); got != tc.want {
				t.Errorf("writeUndeclarableGeneral() =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}

	// 観測が作らない理由を、別の理由の文言で黙って示さない
	panics := []struct {
		name     string
		makeCase func(*github.General)
	}{
		{name: "topics unavailable as an unknown value panics", makeCase: func(g *github.General) { g.Topics = github.Unavailable[[]string](github.UnavailableUnknownValue) }},
		{name: "is_template unavailable as an unknown value panics", makeCase: func(g *github.General) { g.IsTemplate = github.Unavailable[bool](github.UnavailableUnknownValue) }},
		{
			name: "pull_request_creation_policy unavailable because the repository is private panics",
			makeCase: func(g *github.General) {
				g.PullRequestCreationPolicy = github.Unavailable[setting.PullRequestCreationPolicy](github.UnavailablePrivateRepository)
			},
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("writeUndeclarableGeneral() did not panic")
				}
			}()
			g := observed
			tc.makeCase(&g)
			writeUndeclarableGeneral(&strings.Builder{}, g)
		})
	}
}

// uncomment は、宣言を受け付けない設定の行から案内の行を除き、各行の "# " を外して YAML の文書にする。
func uncomment(text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		if strings.Contains(line, "reco does not accept") {
			continue
		}
		lines = append(lines, strings.Replace(line, "# ", "", 1))
	}
	return strings.Join(lines, "")
}

// 文字列の値は、"# " を外せば設定宣言の YAML として元の値に読み戻せ、改行を含んでも次の行に見えない。
//
//trace:checks FR-004
func TestWriteUndeclarableGeneral_TextReadsBack(t *testing.T) {
	g := github.General{
		// 改行のあとにキーを模した行を続ける
		Topics:                    github.Observed([]string{"a\n      # is_template: false"}),
		IsTemplate:                github.Observed(true),
		HasPullRequests:           github.Observed(true),
		PullRequestCreationPolicy: github.Observed(setting.PullRequestCreationPolicyAll),
	}
	var b strings.Builder
	writeUndeclarableGeneral(&b, g)
	if lines := strings.Count(b.String(), "\n"); lines != 6 {
		t.Errorf("writeUndeclarableGeneral() wrote %d lines, want 6:\n%s", lines, b.String())
	}
	var got struct {
		Topics     []string `yaml:"topics"`
		IsTemplate bool     `yaml:"is_template"`
	}
	if err := yaml.Unmarshal([]byte(uncomment(b.String())), &got); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v\n%s", err, uncomment(b.String()))
	}
	if !reflect.DeepEqual(got.Topics, []string{"a\n      # is_template: false"}) || !got.IsTemplate {
		t.Errorf("read back = %+v, want topics %q and is_template true", got, []string{"a\n      # is_template: false"})
	}
}

// 説明と Homepage の値の行は、設定宣言の YAML として元の値に読み戻せ、改行を含んでも次の行に見えない。
//
//trace:checks FR-004 QR-002
func TestWriteGeneral_TextReadsBack(t *testing.T) {
	g := github.General{
		SquashMergeCommitDefault: github.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}),
		MergeCommitDefault:       github.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
		WebCommitSignoffRequired: github.Observed(false),
		// 先頭の空白、引用符、#、:、改行。改行のあとにキーを模した行を続ける
		Description: " a \"b\" #c: d\nhas_issues: true",
		// GitHub が Homepage にそのまま保存する U+0000、タブ、改行と、4バイトの文字
		Homepage:                  "h\x00\t\nx\U0001F600",
		Topics:                    github.Observed([]string{}),
		IsTemplate:                github.Observed(false),
		HasPullRequests:           github.Observed(true),
		PullRequestCreationPolicy: github.Observed(setting.PullRequestCreationPolicyAll),
	}
	var b strings.Builder
	b.WriteString("repositories:\n  - name: owner/repo\n")
	writeGeneral(&b, g)
	var got struct {
		Repositories []struct {
			General struct {
				HasIssues   bool   `yaml:"has_issues"`
				Description string `yaml:"description"`
				Homepage    string `yaml:"homepage"`
			} `yaml:"general"`
		} `yaml:"repositories"`
	}
	if err := yaml.Unmarshal([]byte(b.String()), &got); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v\n%s", err, b.String())
	}
	general := got.Repositories[0].General
	if general.Description != g.Description || general.Homepage != g.Homepage || general.HasIssues {
		t.Errorf("read back = %+v, want description %q, homepage %q, and has_issues false", general, g.Description, g.Homepage)
	}
}
