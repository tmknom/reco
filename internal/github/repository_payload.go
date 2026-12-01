package github

import (
	"encoding/json"
	"fmt"
	"strings"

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

// repositoryAttributes は、リポジトリの応答のうち、decodeRepository が観測結果に変換しない値である。
type repositoryAttributes struct {
	// archived は、アーカイブ済みのリポジトリの観測結果を作らないよう、観測を打ち切るかの判定にだけ使う。
	archived            bool
	private             bool
	admin               bool
	securityAndAnalysis json.RawMessage
}

// decodeRepository はリポジトリの応答本文を、観測結果と、観測結果に変換しない値に変換する。
// 欠落の理由を応答から確認できないため、欠けた値を既定値で補わず、契約外の応答として返す。
func decodeRepository(data []byte) (ObservationResult, repositoryAttributes, error) {
	var p repositoryPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return ObservationResult{}, repositoryAttributes{}, fmt.Errorf("%w: %w", ErrUnexpectedResponse, err)
	}
	var missing []string
	if p.ID == nil {
		missing = append(missing, "id")
	}
	if p.AllowAutoMerge == nil {
		missing = append(missing, "allow_auto_merge")
	}
	if p.DeleteBranchOnMerge == nil {
		missing = append(missing, "delete_branch_on_merge")
	}
	if p.AllowSquashMerge == nil {
		missing = append(missing, "allow_squash_merge")
	}
	if p.AllowMergeCommit == nil {
		missing = append(missing, "allow_merge_commit")
	}
	if p.AllowRebaseMerge == nil {
		missing = append(missing, "allow_rebase_merge")
	}
	if p.AllowUpdateBranch == nil {
		missing = append(missing, "allow_update_branch")
	}
	if p.SquashMergeCommitTitle == nil {
		missing = append(missing, "squash_merge_commit_title")
	}
	if p.SquashMergeCommitMessage == nil {
		missing = append(missing, "squash_merge_commit_message")
	}
	if p.MergeCommitTitle == nil {
		missing = append(missing, "merge_commit_title")
	}
	if p.MergeCommitMessage == nil {
		missing = append(missing, "merge_commit_message")
	}
	if p.HasIssues == nil {
		missing = append(missing, "has_issues")
	}
	if p.HasProjects == nil {
		missing = append(missing, "has_projects")
	}
	if p.HasWiki == nil {
		missing = append(missing, "has_wiki")
	}
	if p.Description == nil {
		missing = append(missing, "description")
	}
	if p.Homepage == nil {
		missing = append(missing, "homepage")
	}
	if p.DefaultBranch == nil {
		missing = append(missing, "default_branch")
	}
	if p.Archived == nil {
		missing = append(missing, "archived")
	}
	if p.Private == nil {
		missing = append(missing, "private")
	}
	if len(missing) > 0 {
		return ObservationResult{}, repositoryAttributes{}, fmt.Errorf("%w: missing fields: %s", ErrUnexpectedResponse, strings.Join(missing, ", "))
	}
	general, err := decodeGeneral(p)
	if err != nil {
		return ObservationResult{}, repositoryAttributes{}, err
	}
	return ObservationResult{RepositoryID: repository.ID(*p.ID), General: general}, repositoryAttributes{
		archived:            *p.Archived,
		private:             *p.Private,
		admin:               p.Permissions != nil && p.Permissions.Admin != nil && *p.Permissions.Admin,
		securityAndAnalysis: p.SecurityAndAnalysis,
	}, nil
}

// decodeGeneral は、必須のフィールドがそろった応答 p から General の観測値を組み立てる。
func decodeGeneral(p repositoryPayload) (General, error) {
	webCommitSignoffRequired, err := optionalBoolObservation("web_commit_signoff_required", p.WebCommitSignoffRequired)
	if err != nil {
		return General{}, err
	}
	description, err := decodeNullableText("description", p.Description)
	if err != nil {
		return General{}, err
	}
	homepage, err := decodeNullableText("homepage", p.Homepage)
	if err != nil {
		return General{}, err
	}
	topics, err := decodeTopics(p.Topics)
	if err != nil {
		return General{}, err
	}
	isTemplate, err := optionalBoolObservation("is_template", p.IsTemplate)
	if err != nil {
		return General{}, err
	}
	hasPullRequests, err := optionalBoolObservation("has_pull_requests", p.HasPullRequests)
	if err != nil {
		return General{}, err
	}
	pullRequestCreationPolicy, err := decodePullRequestCreationPolicy(p.PullRequestCreationPolicy)
	if err != nil {
		return General{}, err
	}
	return General{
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
func observeSquashMergeCommitDefault(title, message string) SettingObservation[setting.SquashMergeCommitDefault] {
	t, titleOK := setting.ParseSquashMergeCommitTitle(title)
	m, messageOK := setting.ParseSquashMergeCommitMessage(message)
	if !titleOK || !messageOK {
		return Unavailable[setting.SquashMergeCommitDefault](UnavailableUnknownValue)
	}
	return Observed(setting.SquashMergeCommitDefault{Title: t, Message: m})
}

// observeMergeCommitDefault は、merge commit のタイトルと本文の組を観測結果にする。知らない値の扱いは observeSquashMergeCommitDefault と同じ。
func observeMergeCommitDefault(title, message string) SettingObservation[setting.MergeCommitDefault] {
	t, titleOK := setting.ParseMergeCommitTitle(title)
	m, messageOK := setting.ParseMergeCommitMessage(message)
	if !titleOK || !messageOK {
		return Unavailable[setting.MergeCommitDefault](UnavailableUnknownValue)
	}
	return Observed(setting.MergeCommitDefault{Title: t, Message: m})
}

// decodeNullableText は、公式の仕様で必須で null を許す文字列 raw を読み、null を空文字列にする。欠落は呼び出し側が先に確かめる。
func decodeNullableText(field string, raw json.RawMessage) (string, error) {
	var text *string
	if err := json.Unmarshal(raw, &text); err != nil {
		return "", fmt.Errorf("%w: %s: %w", ErrUnexpectedResponse, field, err)
	}
	if text == nil {
		return "", nil
	}
	return *text, nil
}

// optionalBoolObservation は、公式の仕様が省略を許す真偽値 raw を観測結果にする。
func optionalBoolObservation(field string, raw json.RawMessage) (SettingObservation[bool], error) {
	value, returned, err := optionalValue[bool](field, raw)
	if err != nil {
		return SettingObservation[bool]{}, err
	}
	if !returned {
		return Unavailable[bool](UnavailableNotReturned), nil
	}
	return Observed(value), nil
}

// decodePullRequestCreationPolicy は、Pull Request の作成制限の未解釈の値 raw を観測結果にする。
func decodePullRequestCreationPolicy(raw json.RawMessage) (SettingObservation[setting.PullRequestCreationPolicy], error) {
	value, returned, err := optionalValue[string]("pull_request_creation_policy", raw)
	if err != nil {
		return SettingObservation[setting.PullRequestCreationPolicy]{}, err
	}
	if !returned {
		return Unavailable[setting.PullRequestCreationPolicy](UnavailableNotReturned), nil
	}
	return enumObservation(value, setting.ParsePullRequestCreationPolicy), nil
}

// decodeTopics は、Topics の未解釈の値 raw を観測結果にする。
// 要素を *string で受けるのは、null の要素を空文字列の Topic と読まないためである。
func decodeTopics(raw json.RawMessage) (SettingObservation[[]string], error) {
	elements, returned, err := optionalValue[[]*string]("topics", raw)
	if err != nil {
		return SettingObservation[[]string]{}, err
	}
	if !returned {
		return Unavailable[[]string](UnavailableNotReturned), nil
	}
	topics := make([]string, 0, len(elements))
	for _, element := range elements {
		if element == nil {
			return SettingObservation[[]string]{}, fmt.Errorf("%w: null element in topics", ErrUnexpectedResponse)
		}
		topics = append(topics, *element)
	}
	return Observed(topics), nil
}

// optionalValue は、公式の仕様が省略を許すフィールドの未解釈の値 raw を T として読む。欠落なら returned が偽になる。
// 欠落は観測不能にするが、null と T に合わない値は省略ではないため、取得契約に適合しない応答にする。
func optionalValue[T any](field string, raw json.RawMessage) (value T, returned bool, err error) {
	if raw == nil {
		return value, false, nil
	}
	var p *T
	if err := json.Unmarshal(raw, &p); err != nil {
		return value, false, fmt.Errorf("%w: %s: %w", ErrUnexpectedResponse, field, err)
	}
	if p == nil {
		return value, false, fmt.Errorf("%w: missing fields: %s", ErrUnexpectedResponse, field)
	}
	return *p, true, nil
}
