package github

import (
	"encoding/json"
	"fmt"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// repositoryPayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type repositoryPayload struct {
	ID                       *int64  `json:"id"`
	AllowAutoMerge           *bool   `json:"allow_auto_merge"`
	DeleteBranchOnMerge      *bool   `json:"delete_branch_on_merge"`
	AllowSquashMerge         *bool   `json:"allow_squash_merge"`
	AllowMergeCommit         *bool   `json:"allow_merge_commit"`
	AllowRebaseMerge         *bool   `json:"allow_rebase_merge"`
	AllowUpdateBranch        *bool   `json:"allow_update_branch"`
	SquashMergeCommitTitle   *string `json:"squash_merge_commit_title"`
	SquashMergeCommitMessage *string `json:"squash_merge_commit_message"`
	MergeCommitTitle         *string `json:"merge_commit_title"`
	MergeCommitMessage       *string `json:"merge_commit_message"`
	HasIssues                *bool   `json:"has_issues"`
	HasProjects              *bool   `json:"has_projects"`
	HasWiki                  *bool   `json:"has_wiki"`
	// 省略を許されるフィールドと、null を許す必須のフィールドは、欠落と null を区別するため、未解釈のまま受ける。
	WebCommitSignoffRequired  json.RawMessage `json:"web_commit_signoff_required"`
	Description               json.RawMessage `json:"description"`
	Homepage                  json.RawMessage `json:"homepage"`
	Topics                    json.RawMessage `json:"topics"`
	IsTemplate                json.RawMessage `json:"is_template"`
	HasPullRequests           json.RawMessage `json:"has_pull_requests"`
	PullRequestCreationPolicy json.RawMessage `json:"pull_request_creation_policy"`
	DefaultBranch             *string         `json:"default_branch"`
	Archived                  *bool           `json:"archived"`
	Private                   *bool           `json:"private"`
	// Permissions は Dependabot の領域を読まない観測では使わないため、取得契約に含めず、欠落と null を許す。
	Permissions *repositoryPermissionsPayload `json:"permissions"`
	// SecurityAndAnalysis は Secret scanning の領域を読む観測だけが解釈する。ほかの設定の領域の観測が、この領域の応答の形で失敗しないよう、型を合わせず未解釈のまま受ける。
	SecurityAndAnalysis json.RawMessage `json:"security_and_analysis"`
}

type repositoryPermissionsPayload struct {
	Admin *bool `json:"admin"`
}

// decodedRepository は、リポジトリの応答から読んだ、リポジトリ指定が指す実体の ID と General の観測値である。
type decodedRepository struct {
	RepositoryID repository.ID
	General      general
}

// repositoryAttributes は、リポジトリの応答のうち、観測結果に写さない値である。
type repositoryAttributes struct {
	// archived は、アーカイブ済みのリポジトリの観測結果を作らないよう、観測を打ち切るかの判定にだけ使う。
	archived            bool
	private             bool
	admin               bool
	securityAndAnalysis json.RawMessage
}

// decodeRepository はリポジトリの応答本文を、Repository ID と General の値と、観測結果に写さない値に変換する。
// 欠落の理由を応答から確認できないため、欠けた値を既定値で補わず、契約外の応答として返す。
func decodeRepository(data []byte) (decodedRepository, repositoryAttributes, error) {
	p, fields, err := decodePayload[repositoryPayload](data)
	if err != nil {
		return decodedRepository{}, repositoryAttributes{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "",
		required("id", p.ID),
		required("allow_auto_merge", p.AllowAutoMerge),
		required("delete_branch_on_merge", p.DeleteBranchOnMerge),
		required("allow_squash_merge", p.AllowSquashMerge),
		required("allow_merge_commit", p.AllowMergeCommit),
		required("allow_rebase_merge", p.AllowRebaseMerge),
		required("allow_update_branch", p.AllowUpdateBranch),
		required("squash_merge_commit_title", p.SquashMergeCommitTitle),
		required("squash_merge_commit_message", p.SquashMergeCommitMessage),
		required("merge_commit_title", p.MergeCommitTitle),
		required("merge_commit_message", p.MergeCommitMessage),
		required("has_issues", p.HasIssues),
		required("has_projects", p.HasProjects),
		required("has_wiki", p.HasWiki),
		// description と homepage は null を許すため、欠落だけを読めなかったとする
		requiredField{key: "description", read: p.Description != nil},
		requiredField{key: "homepage", read: p.Homepage != nil},
		required("default_branch", p.DefaultBranch),
		required("archived", p.Archived),
		required("private", p.Private),
	); err != nil {
		return decodedRepository{}, repositoryAttributes{}, err
	}
	g, err := decodeGeneral(p)
	if err != nil {
		return decodedRepository{}, repositoryAttributes{}, err
	}
	return decodedRepository{RepositoryID: repository.ID(*p.ID), General: g}, repositoryAttributes{
		archived:            *p.Archived,
		private:             *p.Private,
		admin:               p.Permissions != nil && p.Permissions.Admin != nil && *p.Permissions.Admin,
		securityAndAnalysis: p.SecurityAndAnalysis,
	}, nil
}

// decodeGeneral は、必須のフィールドがそろった応答 p から General の観測値を組み立てる。
func decodeGeneral(p repositoryPayload) (general, error) {
	webCommitSignoffRequired, err := optionalBoolObservation("web_commit_signoff_required", p.WebCommitSignoffRequired)
	if err != nil {
		return general{}, err
	}
	description, err := decodeNullableText("description", p.Description)
	if err != nil {
		return general{}, err
	}
	homepage, err := decodeNullableText("homepage", p.Homepage)
	if err != nil {
		return general{}, err
	}
	topics, err := decodeTopics(p.Topics)
	if err != nil {
		return general{}, err
	}
	isTemplate, err := optionalBoolObservation("is_template", p.IsTemplate)
	if err != nil {
		return general{}, err
	}
	hasPullRequests, err := optionalBoolObservation("has_pull_requests", p.HasPullRequests)
	if err != nil {
		return general{}, err
	}
	pullRequestCreationPolicy, err := optionalEnumObservation("pull_request_creation_policy", p.PullRequestCreationPolicy, setting.ParsePullRequestCreationPolicy)
	if err != nil {
		return general{}, err
	}
	return general{
		AllowAutoMerge:            *p.AllowAutoMerge,
		DeleteBranchOnMerge:       *p.DeleteBranchOnMerge,
		AllowSquashMerge:          *p.AllowSquashMerge,
		AllowMergeCommit:          *p.AllowMergeCommit,
		AllowRebaseMerge:          *p.AllowRebaseMerge,
		AllowUpdateBranch:         *p.AllowUpdateBranch,
		SquashMergeCommitDefault:  observeSquashMergeCommitDefault(*p.SquashMergeCommitTitle, *p.SquashMergeCommitMessage),
		MergeCommitDefault:        observeMergeCommitDefault(*p.MergeCommitTitle, *p.MergeCommitMessage),
		HasIssues:                 *p.HasIssues,
		HasProjects:               *p.HasProjects,
		HasWiki:                   *p.HasWiki,
		WebCommitSignoffRequired:  webCommitSignoffRequired,
		Description:               description,
		Homepage:                  homepage,
		Topics:                    topics,
		IsTemplate:                isTemplate,
		HasPullRequests:           hasPullRequests,
		PullRequestCreationPolicy: pullRequestCreationPolicy,
		DefaultBranch:             *p.DefaultBranch,
	}, nil
}

// observeSquashMergeCommitDefault は、squash merge のタイトルと本文の組を観測結果にする。
// GitHub は API バージョンを変えずに列挙の値を足すため、知らない値は観測操作の失敗にせず、組だけを観測不能にする。
func observeSquashMergeCommitDefault(title, message string) observation.SettingObservation[setting.SquashMergeCommitDefault] {
	t, titleOK := setting.ParseSquashMergeCommitTitle(title)
	m, messageOK := setting.ParseSquashMergeCommitMessage(message)
	if !titleOK || !messageOK {
		return observation.Unavailable[setting.SquashMergeCommitDefault](observation.UnverifiableUnknownValue)
	}
	return observation.Observed(setting.SquashMergeCommitDefault{Title: t, Message: m})
}

// observeMergeCommitDefault は、merge commit のタイトルと本文の組を観測結果にする。知らない値の扱いは observeSquashMergeCommitDefault と同じ。
func observeMergeCommitDefault(title, message string) observation.SettingObservation[setting.MergeCommitDefault] {
	t, titleOK := setting.ParseMergeCommitTitle(title)
	m, messageOK := setting.ParseMergeCommitMessage(message)
	if !titleOK || !messageOK {
		return observation.Unavailable[setting.MergeCommitDefault](observation.UnverifiableUnknownValue)
	}
	return observation.Observed(setting.MergeCommitDefault{Title: t, Message: m})
}

// decodeNullableText は、公式の仕様で必須で null を許す文字列 raw を読み、null を空文字列にする。欠落は呼び出し側が先に確かめる。
func decodeNullableText(field string, raw json.RawMessage) (string, error) {
	var text *string
	if err := json.Unmarshal(raw, &text); err != nil {
		return "", fmt.Errorf("%w: %s: %w", observation.ErrUnexpectedResponse, field, err)
	}
	if text == nil {
		return "", nil
	}
	return *text, nil
}

// decodeTopics は、Topics の未解釈の値 raw を観測結果にする。
// 要素を *string で受けるのは、null の要素を空文字列の Topic と読まないためである。
func decodeTopics(raw json.RawMessage) (observation.SettingObservation[[]string], error) {
	elements, returned, err := optionalValue[[]*string]("topics", raw)
	if err != nil {
		return observation.SettingObservation[[]string]{}, err
	}
	if !returned {
		return observation.Unavailable[[]string](observation.UnverifiableNotReturned), nil
	}
	topics := make([]string, 0, len(elements))
	for _, element := range elements {
		if element == nil {
			return observation.SettingObservation[[]string]{}, fmt.Errorf("%w: null element in topics", observation.ErrUnexpectedResponse)
		}
		topics = append(topics, *element)
	}
	return observation.Observed(topics), nil
}
