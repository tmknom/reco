package configuration

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDocumentGeneral は、general の各設定がそれぞれ独立に宣言できることと、3つのマージ方式をすべて無効にする宣言の拒否、判定の順序を確かめる。
//
//trace:checks FR-001 FR-002
func TestDocumentGeneral(t *testing.T) {
	const allDisabled = "allow_squash_merge, allow_merge_commit, and allow_rebase_merge cannot all be false; GitHub requires at least one merge method"
	cases := []struct {
		name string
		src  string
		want General
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合する。
		wantPath   string
		wantReason string
	}{
		{name: "delete_branch_on_merge is read into its own field", src: "delete_branch_on_merge: true\n", want: General{DeleteBranchOnMerge: new(true)}},
		{name: "allow_auto_merge is read into its own field", src: "allow_auto_merge: false\n", want: General{AllowAutoMerge: new(false)}},
		{name: "allow_squash_merge is read into its own field", src: "allow_squash_merge: true\n", want: General{AllowSquashMerge: new(true)}},
		{name: "allow_merge_commit is read into its own field", src: "allow_merge_commit: false\n", want: General{AllowMergeCommit: new(false)}},
		{name: "allow_rebase_merge is read into its own field", src: "allow_rebase_merge: true\n", want: General{AllowRebaseMerge: new(true)}},
		{name: "allow_update_branch is read into its own field", src: "allow_update_branch: false\n", want: General{AllowUpdateBranch: new(false)}},
		{name: "has_issues is read into its own field", src: "has_issues: true\n", want: General{HasIssues: new(true)}},
		{name: "has_projects is read into its own field", src: "has_projects: false\n", want: General{HasProjects: new(false)}},
		{name: "has_wiki is read into its own field", src: "has_wiki: true\n", want: General{HasWiki: new(true)}},
		{name: "web_commit_signoff_required is read into its own field", src: "web_commit_signoff_required: false\n", want: General{WebCommitSignoffRequired: new(false)}},
		{name: "description is read into its own field", src: "description: Repository Configurator\n", want: General{Description: new("Repository Configurator")}},
		{name: "description declared empty is read as unset, not as an omission", src: "description: \"\"\n", want: General{Description: new("")}},
		{name: "homepage is read into its own field", src: "homepage: https://example.com\n", want: General{Homepage: new("https://example.com")}},
		{name: "homepage declared empty is read as unset, not as an omission", src: "homepage: ''\n", want: General{Homepage: new("")}},
		{
			name:       "null description is rejected with the empty string as the fix",
			src:        "description: ~\n",
			wantPath:   "P.description",
			wantReason: `must not be null or empty; write "" to leave it unset`,
		},
		{
			name:       "homepage without a value is rejected with the empty string as the fix",
			src:        "homepage:\n",
			wantPath:   "P.homepage",
			wantReason: `must not be null or empty; write "" to leave it unset`,
		},
		{
			name:       "explicitly tagged null description is rejected for its tag without the fix",
			src:        "description: !!null ~\n",
			wantPath:   "P.description",
			wantReason: "explicit tags are not allowed",
		},
		{
			name:       "unquoted number homepage is rejected with the quoted form as the fix",
			src:        "homepage: 2026\n",
			wantPath:   "P.homepage",
			wantReason: `must be a string; got 2026; write "2026" in quotes`,
		},
		{
			name:       "description ending with the newline of a block scalar is rejected as a control character",
			src:        "description: |\n  reco\n",
			wantPath:   "P.description",
			wantReason: "must not contain control characters; found U+000A",
		},
		{
			name:       "whitespace-only description is rejected",
			src:        "description: \" \"\n",
			wantPath:   "P.description",
			wantReason: "must not consist only of whitespace",
		},
		{
			name:       "homepage with an emoji is rejected",
			src:        "homepage: \"https://example.com/\\U0001F600\"\n",
			wantPath:   "P.homepage",
			wantReason: "must not contain characters that take 4 bytes in UTF-8",
		},
		{
			name:       "web_commit_signoff_required error is reported before description error",
			src:        "description: \" \"\nweb_commit_signoff_required: yes\n",
			wantPath:   "P.web_commit_signoff_required",
			wantReason: "must be true or false",
		},
		{
			name:       "description error is reported before homepage error",
			src:        "homepage: 1\ndescription: 1\n",
			wantPath:   "P.description",
			wantReason: "must be a string",
		},
		{name: "topics are read into their own field", src: "topics: [go, cli]\n", want: General{Topics: []string{"go", "cli"}}},
		{
			name:       "homepage error is reported before topics error",
			src:        "topics: [Go]\nhomepage: 1\n",
			wantPath:   "P.homepage",
			wantReason: "must be a string",
		},
		{name: "is_template is read into its own field", src: "is_template: true\n", want: General{IsTemplate: new(true)}},
		{
			name:       "topics error is reported before is_template error",
			src:        "is_template: yes\ntopics: [Go]\n",
			wantPath:   "P.topics[0]",
			wantReason: `write "go"`,
		},
		{
			name:       "is_template error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nis_template: yes\n",
			wantPath:   "P.is_template",
			wantReason: "must be true or false",
		},
		{
			name: "has_pull_requests and pull_request_creation_policy are read into their own fields",
			src:  "has_pull_requests: false\npull_request_creation_policy: collaborators_only\n",
			want: General{HasPullRequests: new(false), PullRequestCreationPolicy: new(setting.PullRequestCreationPolicyCollaboratorsOnly)},
		},
		{
			name:       "undefined pull_request_creation_policy is rejected naming the accepted values",
			src:        "pull_request_creation_policy: members_only\n",
			wantPath:   "P.pull_request_creation_policy",
			wantReason: `must be all or collaborators_only; got "members_only"`,
		},
		{
			name:       "is_template error is reported before has_pull_requests error",
			src:        "has_pull_requests: yes\nis_template: yes\n",
			wantPath:   "P.is_template",
			wantReason: "must be true or false",
		},
		{
			name:       "has_pull_requests error is reported before pull_request_creation_policy error",
			src:        "pull_request_creation_policy: x\nhas_pull_requests: yes\n",
			wantPath:   "P.has_pull_requests",
			wantReason: "must be true or false",
		},
		{
			name: "default_branch is read into its own field",
			src:  "default_branch: release/v1\n",
			want: General{DefaultBranch: new("release/v1")},
		},
		{
			name:       "unquoted number default_branch is rejected with the quoted form as the fix",
			src:        "default_branch: 2026\n",
			wantPath:   "P.default_branch",
			wantReason: `must be a string; got 2026; write "2026" in quotes`,
		},
		{
			name:       "invalid default_branch is rejected with the validation reason",
			src:        "default_branch: refs/heads/main\n",
			wantPath:   "P.default_branch",
			wantReason: `must not start with refs/heads/; write "main"`,
		},
		{name: "archived true is read into its own field", src: "archived: true\n", want: General{Archived: new(true)}},
		{name: "archived false is read as unarchiving, not as an omission", src: "archived: false\n", want: General{Archived: new(false)}},
		{
			name:       "default_branch error is reported before archived error",
			src:        "archived: yes\ndefault_branch: ''\n",
			wantPath:   "P.default_branch",
			wantReason: "must not be empty",
		},
		{
			name:       "archived error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\narchived: yes\n",
			wantPath:   "P.archived",
			wantReason: "must be true or false",
		},
		{
			name:       "pull_request_creation_policy error is reported before default_branch error",
			src:        "default_branch: ''\npull_request_creation_policy: x\n",
			wantPath:   "P.pull_request_creation_policy",
			wantReason: `must be all or collaborators_only; got "x"`,
		},
		{
			name:       "default_branch error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\ndefault_branch: ''\n",
			wantPath:   "P.default_branch",
			wantReason: "must not be empty",
		},
		{
			name:       "pull_request_creation_policy error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\npull_request_creation_policy: x\n",
			wantPath:   "P.pull_request_creation_policy",
			wantReason: `must be all or collaborators_only; got "x"`,
		},
		{
			name:       "topics error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\ntopics: [Go]\n",
			wantPath:   "P.topics[0]",
			wantReason: `write "go"`,
		},
		{
			name:       "homepage error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nhomepage: 1\n",
			wantPath:   "P.homepage",
			wantReason: "must be a string",
		},
		{
			name: "every repository feature declared false is read",
			src:  "has_issues: false\nhas_projects: false\nhas_wiki: false\n",
			want: General{HasIssues: new(false), HasProjects: new(false), HasWiki: new(false)},
		},
		{
			name:       "a setting group error is reported before a repository feature error",
			src:        "has_issues: yes\nsquash_merge_commit:\n  title: X\n  message: PR_BODY\n",
			wantPath:   "P.squash_merge_commit.title",
			wantReason: `got "X"`,
		},
		{
			name:       "has_wiki error is reported before web_commit_signoff_required error",
			src:        "web_commit_signoff_required: yes\nhas_wiki: yes\n",
			wantPath:   "P.has_wiki",
			wantReason: "must be true or false",
		},
		{
			name:       "a repository feature error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nhas_issues: \"true\"\n",
			wantPath:   "P.has_issues",
			wantReason: "must be true or false",
		},
		{
			name:       "every merge method declared false is rejected at general",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\n",
			wantPath:   "P",
			wantReason: allDisabled,
		},
		{
			name:       "allow_update_branch true does not count as a merge method left enabled",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nallow_update_branch: true\n",
			wantPath:   "P",
			wantReason: allDisabled,
		},
		{
			name: "two merge methods false with the third true is read",
			src:  "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: true\n",
			want: General{AllowSquashMerge: new(false), AllowMergeCommit: new(false), AllowRebaseMerge: new(true)},
		},
		{
			name: "two merge methods false with the third omitted is read, leaving the decision to the applicability",
			src:  "allow_squash_merge: false\nallow_rebase_merge: false\n",
			want: General{AllowSquashMerge: new(false), AllowRebaseMerge: new(false)},
		},
		{
			name: "allow_update_branch false does not count as the third merge method",
			src:  "allow_squash_merge: false\nallow_merge_commit: false\nallow_update_branch: false\n",
			want: General{AllowSquashMerge: new(false), AllowMergeCommit: new(false), AllowUpdateBranch: new(false)},
		},
		{
			name:       "quoted merge method is rejected at the value before the combination",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: \"false\"\n",
			wantPath:   "P.allow_rebase_merge",
			wantReason: "must be true or false",
		},
		{
			name: "both setting groups are read into their own fields",
			src:  "squash_merge_commit:\n  title: PR_TITLE\n  message: BLANK\nmerge_commit:\n  title: MERGE_MESSAGE\n  message: PR_TITLE\n",
			want: General{
				SquashMergeCommit: &setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank},
				MergeCommit:       &setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle},
			},
		},
		{
			name: "a setting group alone is a valid general",
			src:  "merge_commit:\n  title: PR_TITLE\n  message: PR_BODY\n",
			want: General{MergeCommit: &setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}},
		},
		{
			name: "allow_squash_merge false with squash_merge_commit is read, leaving the decision to the applicability",
			src:  "allow_squash_merge: false\nsquash_merge_commit:\n  title: PR_TITLE\n  message: PR_BODY\n",
			want: General{
				AllowSquashMerge:  new(false),
				SquashMergeCommit: &setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody},
			},
		},
		{
			name:       "a bool error is reported before a setting group error",
			src:        "squash_merge_commit:\n  title: X\n  message: PR_BODY\nallow_auto_merge: yes\n",
			wantPath:   "P.allow_auto_merge",
			wantReason: "must be true or false",
		},
		{
			name:       "a setting group error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nmerge_commit:\n  title: X\n  message: PR_BODY\n",
			wantPath:   "P.merge_commit.title",
			wantReason: "must be PR_TITLE or MERGE_MESSAGE",
		},
		{
			name:       "squash_merge_commit error is reported before merge_commit error",
			src:        "merge_commit:\n  title: X\n  message: PR_BODY\nsquash_merge_commit:\n  title: Y\n  message: PR_BODY\n",
			wantPath:   "P.squash_merge_commit.title",
			wantReason: `got "Y"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.general(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("general() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("general() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("general() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("general() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("general() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentSquashMergeCommit は、title と message の両方が必須であること、値が定義された文字列に完全一致すること、
// 更新で受け付ける組み合わせだけを受理することと、判定の順序を確かめる。
// 引用符のない PR_TITLE などが YAML で文字列に解決されることも、ここで確かめる。
//
//trace:checks FR-001
func TestDocumentSquashMergeCommit(t *testing.T) {
	const accepts = "GitHub accepts PR_TITLE with PR_BODY, PR_TITLE with BLANK, PR_TITLE with COMMIT_MESSAGES, or COMMIT_OR_PR_TITLE with COMMIT_MESSAGES"
	cases := []struct {
		name       string
		src        string
		want       setting.SquashMergeCommitDefault
		wantPath   string
		wantReason string
	}{
		{name: "PR_TITLE with PR_BODY is read", src: "title: PR_TITLE\nmessage: PR_BODY\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}},
		{name: "PR_TITLE with BLANK is read", src: "title: PR_TITLE\nmessage: BLANK\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}},
		{name: "PR_TITLE with COMMIT_MESSAGES is read", src: "title: PR_TITLE\nmessage: COMMIT_MESSAGES\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}},
		{name: "COMMIT_OR_PR_TITLE with COMMIT_MESSAGES is read", src: "title: COMMIT_OR_PR_TITLE\nmessage: COMMIT_MESSAGES\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}},
		{name: "title alone is rejected naming message", src: "title: PR_TITLE\n", wantPath: "P", wantReason: `missing key "message"`},
		{name: "message alone is rejected naming title", src: "message: PR_BODY\n", wantPath: "P", wantReason: `missing key "title"`},
		{name: "unknown key is rejected showing the accepted keys", src: "title: PR_TITLE\nmessage: PR_BODY\nbody: PR_BODY\n", wantPath: "P", wantReason: `unknown key "body"; expected title, message`},
		{name: "non-string title is rejected at title", src: "title: true\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: "must be a string"},
		{name: "non-string message is rejected at message", src: "title: PR_TITLE\nmessage: 1\n", wantPath: "P.message", wantReason: "must be a string"},
		{name: "undefined title is rejected at title showing the accepted values", src: "title: MERGE_MESSAGE\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: `must be PR_TITLE or COMMIT_OR_PR_TITLE; got "MERGE_MESSAGE"`},
		{name: "undefined message is rejected at message showing the accepted values", src: "title: PR_TITLE\nmessage: PR_TITLE\n", wantPath: "P.message", wantReason: `must be PR_BODY, COMMIT_MESSAGES, or BLANK; got "PR_TITLE"`},
		{
			name:       "COMMIT_OR_PR_TITLE with PR_BODY is rejected at the group listing the accepted combinations",
			src:        "title: COMMIT_OR_PR_TITLE\nmessage: PR_BODY\n",
			wantPath:   "P",
			wantReason: "title COMMIT_OR_PR_TITLE cannot be declared with message PR_BODY; " + accepts,
		},
		{name: "COMMIT_OR_PR_TITLE with BLANK is rejected at the group", src: "title: COMMIT_OR_PR_TITLE\nmessage: BLANK\n", wantPath: "P", wantReason: "title COMMIT_OR_PR_TITLE cannot be declared with message BLANK; " + accepts},
		{name: "undefined title with an unaccepted combination reports the title", src: "title: X\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: `got "X"`},
		{name: "undefined title and undefined message report the title", src: "title: X\nmessage: Y\n", wantPath: "P.title", wantReason: `got "X"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.squashMergeCommit(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("squashMergeCommit() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("squashMergeCommit() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("squashMergeCommit() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("squashMergeCommit() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("squashMergeCommit() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentMergeCommit は、merge commit の値の列挙と受け付ける組み合わせが squash merge のものと別であることを確かめる。
//
//trace:checks FR-001
func TestDocumentMergeCommit(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		want       setting.MergeCommitDefault
		wantPath   string
		wantReason string
	}{
		{name: "PR_TITLE with PR_BODY is read", src: "title: PR_TITLE\nmessage: PR_BODY\n", want: setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}},
		{name: "PR_TITLE with BLANK is read", src: "title: PR_TITLE\nmessage: BLANK\n", want: setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessageBlank}},
		{name: "MERGE_MESSAGE with PR_TITLE is read", src: "title: MERGE_MESSAGE\nmessage: PR_TITLE\n", want: setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}},
		{
			name:       "MERGE_MESSAGE with PR_BODY is rejected at the group listing the three accepted combinations",
			src:        "title: MERGE_MESSAGE\nmessage: PR_BODY\n",
			wantPath:   "P",
			wantReason: "title MERGE_MESSAGE cannot be declared with message PR_BODY; GitHub accepts PR_TITLE with PR_BODY, PR_TITLE with BLANK, or MERGE_MESSAGE with PR_TITLE",
		},
		{name: "title alone is rejected naming message", src: "title: PR_TITLE\n", wantPath: "P", wantReason: `missing key "message"`},
		{name: "non-string title is rejected at title", src: "title: true\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: "must be a string"},
		{name: "non-string message is rejected at message", src: "title: PR_TITLE\nmessage: 1\n", wantPath: "P.message", wantReason: "must be a string"},
		{name: "undefined title is rejected at title showing the merge commit values", src: "title: COMMIT_OR_PR_TITLE\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: `must be PR_TITLE or MERGE_MESSAGE; got "COMMIT_OR_PR_TITLE"`},
		{name: "undefined message is rejected at message showing the merge commit values", src: "title: PR_TITLE\nmessage: COMMIT_MESSAGES\n", wantPath: "P.message", wantReason: `must be PR_BODY, PR_TITLE, or BLANK; got "COMMIT_MESSAGES"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.mergeCommit(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("mergeCommit() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("mergeCommit() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("mergeCommit() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("mergeCommit() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("mergeCommit() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
