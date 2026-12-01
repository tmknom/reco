package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// privateRepositoryBody は repositoryBody の非公開のリポジトリである。
const privateRepositoryBody = `{
	"id": 1296269,
	"name": "repo",
	"full_name": "owner/repo",
	"owner": {"login": "owner"},
	"private": true,
	"html_url": "https://github.com/owner/repo",
	"allow_auto_merge": true,
	"delete_branch_on_merge": false,
	"allow_squash_merge": true,
	"allow_merge_commit": false,
	"allow_rebase_merge": true,
	"allow_update_branch": false,
	"squash_merge_commit_title": "COMMIT_OR_PR_TITLE",
	"squash_merge_commit_message": "COMMIT_MESSAGES",
	"merge_commit_title": "MERGE_MESSAGE",
	"merge_commit_message": "PR_TITLE",
	"has_issues": true,
	"has_projects": false,
	"has_wiki": true,
	"web_commit_signoff_required": false,
	"description": "Repository Configurator",
	"homepage": "",
	"topics": ["cli", "github"],
	"is_template": false,
	"has_pull_requests": true,
	"pull_request_creation_policy": "all",
	"default_branch": "main",
	"archived": false,
	"permissions": {"admin": true, "push": true, "pull": true}
}`

//trace:checks FR-004
func TestDecodeRepository(t *testing.T) {
	const general = `"id": 1296269, "allow_auto_merge": true, "delete_branch_on_merge": false, "allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": true, "allow_update_branch": false, ` +
		`"squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES", "merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE", ` +
		`"has_issues": true, "has_projects": false, "has_wiki": true, "web_commit_signoff_required": false, ` +
		`"description": null, "homepage": "https://example.com/", "topics": [], "is_template": true, "has_pull_requests": false, "pull_request_creation_policy": "collaborators_only", "default_branch": "release/v1", "archived": true, "private": false`
	publicGeneral := General{
		AllowAutoMerge: true, DeleteBranchOnMerge: false, AllowSquashMerge: true, AllowMergeCommit: false, AllowRebaseMerge: true, AllowUpdateBranch: false,
		SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
		MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
		HasIssues:                true, HasProjects: false, HasWiki: true, WebCommitSignoffRequired: Observed(false),
		Description: "Repository Configurator", Homepage: "", Topics: Observed([]string{"cli", "github"}),
		IsTemplate: Observed(false), HasPullRequests: Observed(true), PullRequestCreationPolicy: Observed(setting.PullRequestCreationPolicyAll),
		DefaultBranch: "main",
	}
	// generalBodyGeneral は general の本文の観測値で、説明、Homepage、Topics、テンプレートリポジトリ、Pull Request の2設定、デフォルトブランチを publicGeneral と違う値にし、フィールドの取り違えを検出する。
	generalBodyGeneral := publicGeneral
	generalBodyGeneral.Description = ""
	generalBodyGeneral.Homepage = "https://example.com/"
	generalBodyGeneral.Topics = Observed([]string{})
	generalBodyGeneral.IsTemplate = Observed(true)
	generalBodyGeneral.HasPullRequests = Observed(false)
	generalBodyGeneral.PullRequestCreationPolicy = Observed(setting.PullRequestCreationPolicyCollaboratorsOnly)
	generalBodyGeneral.DefaultBranch = "release/v1"
	successes := []struct {
		name        string
		body        string
		wantGeneral General
		want        repositoryAttributes
	}{
		{
			name:        "public repository is read with all fields",
			body:        repositoryBody,
			wantGeneral: publicGeneral,
			want:        repositoryAttributes{admin: true, securityAndAnalysis: json.RawMessage(repositorySecurityAndAnalysis)},
		},
		{name: "private repository is read with all fields", body: privateRepositoryBody, wantGeneral: publicGeneral, want: repositoryAttributes{private: true, admin: true}},
		// general の本文はアーカイブ済みのため、どのケースもアーカイブ状態を観測結果に変換しない値として持つ
		{name: "false permissions.admin is no admin access", body: `{` + general + `, "permissions": {"admin": false, "pull": true}}`, wantGeneral: generalBodyGeneral, want: repositoryAttributes{archived: true}},
		{name: "missing permissions is no admin access", body: `{` + general + `}`, wantGeneral: generalBodyGeneral, want: repositoryAttributes{archived: true}},
		{name: "permissions without admin is no admin access", body: `{` + general + `, "permissions": {"pull": true}}`, wantGeneral: generalBodyGeneral, want: repositoryAttributes{archived: true}},
		{
			name:        "non-object security_and_analysis is carried undecoded",
			body:        `{` + general + `, "security_and_analysis": "text"}`,
			wantGeneral: generalBodyGeneral,
			want:        repositoryAttributes{archived: true, securityAndAnalysis: json.RawMessage(`"text"`)},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, attributes, err := decodeRepository([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeRepository() error = %v", err)
			}
			want := ObservationResult{RepositoryID: 1296269, General: tc.wantGeneral}
			if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(attributes, tc.want) {
				t.Errorf("decodeRepository() = (%+v, %+v), want (%+v, %+v)", got, attributes, want, tc.want)
			}
		})
	}

	// 受理される本文から、対象のフィールド1つだけを欠かすか null にする。ほかのフィールドの欠落で先に失敗しないようにするため。
	const accepted = `"id": 1, "full_name": "o/r", "allow_auto_merge": true, "delete_branch_on_merge": true, ` +
		`"allow_squash_merge": true, "allow_merge_commit": true, "allow_rebase_merge": true, "allow_update_branch": true, ` +
		`"squash_merge_commit_title": "PR_TITLE", "squash_merge_commit_message": "PR_BODY", "merge_commit_title": "PR_TITLE", "merge_commit_message": "PR_BODY", ` +
		`"has_issues": true, "has_projects": true, "has_wiki": true, "web_commit_signoff_required": true, ` +
		`"description": "d", "homepage": "h", "topics": ["a"], "is_template": true, "has_pull_requests": true, "pull_request_creation_policy": "all", "default_branch": "main", "archived": true, "private": false`
	without := func(field string) string {
		return `{` + strings.Replace(accepted, fmt.Sprintf(`"%s": `, field), fmt.Sprintf(`"unrelated_%s": `, field), 1) + `}`
	}
	withNull := func(field string) string {
		return `{` + strings.Replace(accepted, fmt.Sprintf(`"%s": true`, field), fmt.Sprintf(`"%s": null`, field), 1) + `}`
	}
	failures := []struct {
		name        string
		body        string
		errContains string
	}{
		{name: "missing id is unexpected response", body: without("id"), errContains: "id"},
		{name: "missing allow_auto_merge is unexpected response", body: without("allow_auto_merge"), errContains: "allow_auto_merge"},
		{name: "missing delete_branch_on_merge is unexpected response", body: without("delete_branch_on_merge"), errContains: "delete_branch_on_merge"},
		{name: "missing allow_squash_merge is unexpected response", body: without("allow_squash_merge"), errContains: "allow_squash_merge"},
		{name: "missing allow_merge_commit is unexpected response", body: without("allow_merge_commit"), errContains: "allow_merge_commit"},
		{name: "missing allow_rebase_merge is unexpected response", body: without("allow_rebase_merge"), errContains: "allow_rebase_merge"},
		{name: "missing allow_update_branch is unexpected response", body: without("allow_update_branch"), errContains: "allow_update_branch"},
		{name: "missing squash_merge_commit_title is unexpected response", body: without("squash_merge_commit_title"), errContains: "missing fields: squash_merge_commit_title"},
		{name: "missing squash_merge_commit_message is unexpected response", body: without("squash_merge_commit_message"), errContains: "missing fields: squash_merge_commit_message"},
		{name: "missing merge_commit_title is unexpected response", body: without("merge_commit_title"), errContains: "missing fields: merge_commit_title"},
		{name: "missing merge_commit_message is unexpected response", body: without("merge_commit_message"), errContains: "missing fields: merge_commit_message"},
		{name: "missing has_issues is unexpected response", body: without("has_issues"), errContains: "missing fields: has_issues"},
		{name: "missing has_projects is unexpected response", body: without("has_projects"), errContains: "missing fields: has_projects"},
		{name: "missing has_wiki is unexpected response", body: without("has_wiki"), errContains: "missing fields: has_wiki"},
		// description と homepage は null を許すが、公式の仕様で必須のため、欠落を未設定と読まない
		{name: "missing description is unexpected response", body: without("description"), errContains: "missing fields: description"},
		{name: "missing homepage is unexpected response", body: without("homepage"), errContains: "missing fields: homepage"},
		{name: "non-string description is unexpected response", body: `{` + strings.Replace(accepted, `"description": "d"`, `"description": 1`, 1) + `}`, errContains: "description"},
		{name: "non-string homepage is unexpected response", body: `{` + strings.Replace(accepted, `"homepage": "h"`, `"homepage": 1`, 1) + `}`, errContains: "homepage"},
		{name: "null is_template is unexpected response", body: withNull("is_template"), errContains: "is_template"},
		{name: "null has_pull_requests is unexpected response", body: withNull("has_pull_requests"), errContains: "has_pull_requests"},
		{
			name:        "null pull_request_creation_policy is unexpected response",
			body:        `{` + strings.Replace(accepted, `"pull_request_creation_policy": "all"`, `"pull_request_creation_policy": null`, 1) + `}`,
			errContains: "pull_request_creation_policy",
		},
		{name: "topics with a null element is unexpected response", body: `{` + strings.Replace(accepted, `"topics": ["a"]`, `"topics": ["a", null]`, 1) + `}`, errContains: "topics"},
		{name: "null allow_auto_merge is unexpected response", body: withNull("allow_auto_merge"), errContains: "allow_auto_merge"},
		// 省略を許されるのは欠落だけで、null は省略ではない
		{name: "null web_commit_signoff_required is unexpected response", body: withNull("web_commit_signoff_required"), errContains: "web_commit_signoff_required"},
		{
			name:        "non-boolean web_commit_signoff_required is unexpected response",
			body:        `{` + strings.Replace(accepted, `"web_commit_signoff_required": true`, `"web_commit_signoff_required": "yes"`, 1) + `}`,
			errContains: "web_commit_signoff_required",
		},
		{name: "non-string merge message is unexpected response", body: `{` + strings.Replace(accepted, `"merge_commit_title": "PR_TITLE"`, `"merge_commit_title": 1`, 1) + `}`},
		{name: "missing private is unexpected response", body: without("private"), errContains: "private"},
		// default_branch と archived は公式の仕様で必須のため、欠落を観測不能にも既定値にもしない。どちらも description と違い null も許さない
		{name: "missing default_branch is unexpected response", body: without("default_branch"), errContains: "missing fields: default_branch"},
		{name: "null default_branch is unexpected response", body: `{` + strings.Replace(accepted, `"default_branch": "main"`, `"default_branch": null`, 1) + `}`, errContains: "missing fields: default_branch"},
		{name: "missing archived is unexpected response", body: without("archived"), errContains: "missing fields: archived"},
		{name: "null archived is unexpected response", body: withNull("archived"), errContains: "missing fields: archived"},
		{name: "non-JSON body is unexpected response", body: `<html>`},
		{name: "non-boolean permissions.admin is unexpected response", body: `{` + accepted + `, "permissions": {"admin": "yes"}}`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := decodeRepository([]byte(tc.body))
			if !errors.Is(err, ErrUnexpectedResponse) {
				t.Fatalf("decodeRepository() error = %v, want %v", err, ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeRepository() error = %q, want it to contain %q", err, tc.errContains)
			}
		})
	}
}

// 知らない列挙値と、省略を許された値の欠落は、その設定だけを観測不能にし、ほかの General の設定と観測全体は成り立つ。
//
//trace:checks FR-004 QR-002
func TestDecodeRepository_UnavailableGeneral(t *testing.T) {
	const accepted = `"id": 1, "allow_auto_merge": false, "delete_branch_on_merge": false, ` +
		`"allow_squash_merge": true, "allow_merge_commit": true, "allow_rebase_merge": true, "allow_update_branch": false, ` +
		`"squash_merge_commit_title": "PR_TITLE", "squash_merge_commit_message": "PR_BODY", "merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE", ` +
		`"has_issues": true, "has_projects": true, "has_wiki": true, "web_commit_signoff_required": true, ` +
		`"description": "d", "homepage": "h", "topics": ["a"], "is_template": true, "has_pull_requests": true, "pull_request_creation_policy": "all", "default_branch": "main", "archived": true, "private": false`
	// GitHub が将来足し得る値に見立てる。既知の値とどの位置でも一致しない文字列にする
	withUnknown := func(field, value string) string {
		return `{` + strings.Replace(accepted, fmt.Sprintf(`"%s": %q`, field, value), fmt.Sprintf(`"%s": "PR_BODY_AND_COMMITS"`, field), 1) + `}`
	}
	without := func(field string) string {
		return `{` + strings.Replace(accepted, fmt.Sprintf(`"%s": `, field), fmt.Sprintf(`"unrelated_%s": `, field), 1) + `}`
	}
	observed := General{
		AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true,
		SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}),
		MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
		HasIssues:                true, HasProjects: true, HasWiki: true, WebCommitSignoffRequired: Observed(true),
		Description: "d", Homepage: "h", Topics: Observed([]string{"a"}),
		IsTemplate: Observed(true), HasPullRequests: Observed(true), PullRequestCreationPolicy: Observed(setting.PullRequestCreationPolicyAll),
		DefaultBranch: "main",
	}
	unknownSquash := func(g *General) {
		g.SquashMergeCommitDefault = Unavailable[setting.SquashMergeCommitDefault](UnavailableUnknownValue)
	}
	unknownMerge := func(g *General) {
		g.MergeCommitDefault = Unavailable[setting.MergeCommitDefault](UnavailableUnknownValue)
	}
	cases := []struct {
		name string
		body string
		// makeUnavailable は、observed のうち観測不能になる設定だけを書き換える。
		makeUnavailable func(*General)
	}{
		{name: "unknown squash merge title makes only the squash merge message unavailable", body: withUnknown("squash_merge_commit_title", "PR_TITLE"), makeUnavailable: unknownSquash},
		{name: "unknown squash merge message makes only the squash merge message unavailable", body: withUnknown("squash_merge_commit_message", "PR_BODY"), makeUnavailable: unknownSquash},
		{name: "unknown merge commit title makes only the merge commit message unavailable", body: withUnknown("merge_commit_title", "MERGE_MESSAGE"), makeUnavailable: unknownMerge},
		{name: "unknown merge commit message makes only the merge commit message unavailable", body: withUnknown("merge_commit_message", "PR_TITLE"), makeUnavailable: unknownMerge},
		{
			name:            "missing web_commit_signoff_required makes only it unavailable as not returned",
			body:            without("web_commit_signoff_required"),
			makeUnavailable: func(g *General) { g.WebCommitSignoffRequired = Unavailable[bool](UnavailableNotReturned) },
		},
		{
			name:            "missing topics makes only topics unavailable as not returned",
			body:            without("topics"),
			makeUnavailable: func(g *General) { g.Topics = Unavailable[[]string](UnavailableNotReturned) },
		},
		{
			name:            "missing is_template makes only it unavailable as not returned",
			body:            without("is_template"),
			makeUnavailable: func(g *General) { g.IsTemplate = Unavailable[bool](UnavailableNotReturned) },
		},
		{
			name:            "missing has_pull_requests makes only it unavailable as not returned",
			body:            without("has_pull_requests"),
			makeUnavailable: func(g *General) { g.HasPullRequests = Unavailable[bool](UnavailableNotReturned) },
		},
		{
			name: "missing pull_request_creation_policy makes only it unavailable as not returned",
			body: without("pull_request_creation_policy"),
			makeUnavailable: func(g *General) {
				g.PullRequestCreationPolicy = Unavailable[setting.PullRequestCreationPolicy](UnavailableNotReturned)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := decodeRepository([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeRepository() error = %v, want the observation to succeed", err)
			}
			want := observed
			tc.makeUnavailable(&want)
			if got.RepositoryID != 1 || !reflect.DeepEqual(got.General, want) {
				t.Errorf("decodeRepository() = %+v, want ID 1 and General %+v", got, want)
			}
		})
	}
}

// GitHub が更新で受け付けない組と、マージ方式が無効の方式のマージメッセージも、返った値のまま読む。
//
//trace:checks FR-004
func TestDecodeRepository_GeneralValues(t *testing.T) {
	cases := []struct {
		name string
		body string
		want General
	}{
		{
			name: "every value of the first merge message pair is read for its field",
			body: generalBody(true, true, "PR_TITLE", "PR_BODY", "PR_TITLE", "PR_BODY", `"has_issues": true, "has_projects": false, "has_wiki": false, "web_commit_signoff_required": false`),
			want: General{
				AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true,
				SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}),
				MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}),
				HasIssues:                true,
				WebCommitSignoffRequired: Observed(false),
			},
		},
		{
			name: "BLANK messages are read for their fields",
			body: generalBody(true, true, "PR_TITLE", "BLANK", "PR_TITLE", "BLANK", `"has_issues": false, "has_projects": true, "has_wiki": false, "web_commit_signoff_required": false`),
			want: General{
				AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true,
				SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}),
				MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessageBlank}),
				HasProjects:              true,
				WebCommitSignoffRequired: Observed(false),
			},
		},
		{
			name: "pairs that GitHub does not accept in an update are read as returned",
			body: generalBody(true, true, "COMMIT_OR_PR_TITLE", "PR_BODY", "MERGE_MESSAGE", "BLANK", `"has_issues": false, "has_projects": false, "has_wiki": true, "web_commit_signoff_required": false`),
			want: General{
				AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true,
				SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessagePRBody}),
				MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessageBlank}),
				HasWiki:                  true,
				WebCommitSignoffRequired: Observed(false),
			},
		},
		{
			name: "merge messages of disabled merge methods are read",
			body: generalBody(false, false, "COMMIT_OR_PR_TITLE", "COMMIT_MESSAGES", "MERGE_MESSAGE", "PR_TITLE", `"has_issues": false, "has_projects": false, "has_wiki": false, "web_commit_signoff_required": true`),
			want: General{
				AllowRebaseMerge:         true,
				SquashMergeCommitDefault: Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
				MergeCommitDefault:       Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
				WebCommitSignoffRequired: Observed(true),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := decodeRepository([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeRepository() error = %v", err)
			}
			// generalBody は、マージメッセージの読み方と関係のない、省略を許される4設定を含めない
			want := tc.want
			want.Topics = Unavailable[[]string](UnavailableNotReturned)
			want.IsTemplate = Unavailable[bool](UnavailableNotReturned)
			want.HasPullRequests = Unavailable[bool](UnavailableNotReturned)
			want.PullRequestCreationPolicy = Unavailable[setting.PullRequestCreationPolicy](UnavailableNotReturned)
			want.DefaultBranch = "main"
			if !reflect.DeepEqual(got.General, want) {
				t.Errorf("decodeRepository().General = %+v, want %+v", got.General, want)
			}
		})
	}
}

// generalBody は、rebase merge を常に有効にし、マージ方式がすべて無効という GitHub が取り得ない状態を避けた本文を返す。features はリポジトリの機能と Web コミットのサインオフ必須の項目の並びである。
func generalBody(allowSquashMerge, allowMergeCommit bool, squashTitle, squashMessage, mergeTitle, mergeMessage, features string) string {
	return fmt.Sprintf(`{"id": 1, "allow_auto_merge": false, "delete_branch_on_merge": false, `+
		`"allow_squash_merge": %t, "allow_merge_commit": %t, "allow_rebase_merge": true, "allow_update_branch": false, `+
		`"squash_merge_commit_title": %q, "squash_merge_commit_message": %q, "merge_commit_title": %q, "merge_commit_message": %q, %s, "description": null, "homepage": null, "default_branch": "main", "archived": false, "private": false}`,
		allowSquashMerge, allowMergeCommit, squashTitle, squashMessage, mergeTitle, mergeMessage, features)
}

//trace:checks FR-004
func TestDecodeNullableText(t *testing.T) {
	successes := []struct {
		name string
		raw  string
		want string
	}{
		{name: "null is unset as empty string", raw: `null`, want: ""},
		{name: "empty string is unset as empty string", raw: `""`, want: ""},
		{name: "spaces and control characters are kept as returned", raw: `"  a\tb\u0000\nc  "`, want: "  a\tb\x00\nc  "},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeNullableText("homepage", json.RawMessage(tc.raw))
			if err != nil || got != tc.want {
				t.Errorf("decodeNullableText(%s) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
			}
		})
	}
	t.Run("non-string is unexpected response naming the field", func(t *testing.T) {
		_, err := decodeNullableText("homepage", json.RawMessage(`1`))
		if !errors.Is(err, ErrUnexpectedResponse) || !strings.Contains(err.Error(), "homepage") {
			t.Errorf("decodeNullableText(1) error = %v, want %v naming homepage", err, ErrUnexpectedResponse)
		}
	})
}

//trace:checks FR-004 QR-002
func TestOptionalBoolObservation(t *testing.T) {
	successes := []struct {
		name string
		raw  json.RawMessage
		want SettingObservation[bool]
	}{
		{name: "missing is unavailable as not returned", raw: nil, want: Unavailable[bool](UnavailableNotReturned)},
		{name: "true is observed", raw: json.RawMessage(`true`), want: Observed(true)},
		{name: "false is observed", raw: json.RawMessage(`false`), want: Observed(false)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := optionalBoolObservation("is_template", tc.raw)
			if err != nil || got != tc.want {
				t.Errorf("optionalBoolObservation(%s) = (%+v, %v), want (%+v, nil)", tc.raw, got, err, tc.want)
			}
		})
	}
	failures := []struct {
		name string
		raw  string
	}{
		// 省略を許されるのは欠落だけで、null は省略ではない
		{name: "null is unexpected response naming the field", raw: `null`},
		{name: "non-boolean is unexpected response naming the field", raw: `"yes"`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := optionalBoolObservation("is_template", json.RawMessage(tc.raw))
			if !errors.Is(err, ErrUnexpectedResponse) || !strings.Contains(err.Error(), "is_template") {
				t.Errorf("optionalBoolObservation(%s) error = %v, want %v naming is_template", tc.raw, err, ErrUnexpectedResponse)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodePullRequestCreationPolicy(t *testing.T) {
	successes := []struct {
		name string
		raw  json.RawMessage
		want SettingObservation[setting.PullRequestCreationPolicy]
	}{
		{name: "missing is unavailable as not returned", raw: nil, want: Unavailable[setting.PullRequestCreationPolicy](UnavailableNotReturned)},
		{name: "all is observed", raw: json.RawMessage(`"all"`), want: Observed(setting.PullRequestCreationPolicyAll)},
		{name: "collaborators_only is observed", raw: json.RawMessage(`"collaborators_only"`), want: Observed(setting.PullRequestCreationPolicyCollaboratorsOnly)},
		{name: "unknown string is unavailable as unknown value", raw: json.RawMessage(`"members_only"`), want: Unavailable[setting.PullRequestCreationPolicy](UnavailableUnknownValue)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodePullRequestCreationPolicy(tc.raw)
			if err != nil || got != tc.want {
				t.Errorf("decodePullRequestCreationPolicy(%s) = (%+v, %v), want (%+v, nil)", tc.raw, got, err, tc.want)
			}
		})
	}
	failures := []struct {
		name string
		raw  string
	}{
		{name: "null is unexpected response", raw: `null`},
		{name: "non-string is unexpected response", raw: `1`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodePullRequestCreationPolicy(json.RawMessage(tc.raw))
			if !errors.Is(err, ErrUnexpectedResponse) || !strings.Contains(err.Error(), "pull_request_creation_policy") {
				t.Errorf("decodePullRequestCreationPolicy(%s) error = %v, want %v naming pull_request_creation_policy", tc.raw, err, ErrUnexpectedResponse)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeTopics(t *testing.T) {
	t.Run("missing is unavailable as not returned", func(t *testing.T) {
		got, err := decodeTopics(nil)
		if _, ok := got.Value(); err != nil || ok || got.UnavailableReason() != UnavailableNotReturned {
			t.Errorf("decodeTopics(nil) = (%+v, %v), want unavailable as not returned", got, err)
		}
	})
	successes := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "empty array is observed as an empty set", raw: `[]`, want: []string{}},
		{name: "order and duplicates are kept as returned", raw: `["b", "a", "b"]`, want: []string{"b", "a", "b"}},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeTopics(json.RawMessage(tc.raw))
			if err != nil {
				t.Fatalf("decodeTopics(%s) error = %v", tc.raw, err)
			}
			topics, ok := got.Value()
			if !ok || topics == nil || !reflect.DeepEqual(topics, tc.want) {
				t.Errorf("decodeTopics(%s) = (%#v, %t), want (%#v, true)", tc.raw, topics, ok, tc.want)
			}
		})
	}
	failures := []struct {
		name string
		raw  string
	}{
		{name: "null is unexpected response", raw: `null`},
		{name: "null element is unexpected response", raw: `["a", null]`},
		{name: "non-string element is unexpected response", raw: `["a", 1]`},
		{name: "non-array is unexpected response", raw: `"a"`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeTopics(json.RawMessage(tc.raw))
			if !errors.Is(err, ErrUnexpectedResponse) || !strings.Contains(err.Error(), "topics") {
				t.Errorf("decodeTopics(%s) error = %v, want %v naming topics", tc.raw, err, ErrUnexpectedResponse)
			}
		})
	}
}
