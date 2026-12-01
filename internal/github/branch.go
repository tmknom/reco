package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
)

// branchNotFoundMessage は、GitHub がブランチの取得で、リポジトリは見つけたがブランチがないときに返す 404 の message。
// リポジトリを見つけられないときの 404 は Not Found で、文言が違う (GitHub API 通信の設計のブランチの存在の読み取り)。
const branchNotFoundMessage = "Branch not found"

// BranchExistence は、観測を使う側が名指したブランチの存在の観測結果である。
type BranchExistence struct {
	Name   string
	Exists bool
}

// NamedBranchExists は、名指したブランチ name が存在すると観測したかを返す。
// name を読んでいない観測では止まる。読んでいないブランチを存在しないとして返すと、確かめていない存在で適用可能性と変更前提を判断するため。
func (o ObservationResult) NamedBranchExists(name string) bool {
	if o.NamedBranch == nil || o.NamedBranch.Name != name {
		return invariant.Violated[bool]("github: branch %q is not read in this observation", name)
	}
	return o.NamedBranch.Exists
}

// observeNamedBranch は、name のブランチの存在を読む。パスに組み込めない名前は、要求を送らずに失敗する。
// 失敗の文言にブランチの名前を入れるのは、どのブランチで失敗したかを示す識別子で、秘密情報ではないため。%q で制御文字をエスケープする。
func (c *Client) observeNamedBranch(ctx context.Context, reference repository.Reference, name string) (BranchExistence, error) {
	u, ok := c.branchURL(reference, name)
	if !ok {
		return BranchExistence{}, fmt.Errorf("fetch branch %q of %s: %w: the name cannot be sent as a path element", name, reference, ErrUnexpectedResponse)
	}
	status, body, err := c.sendWithBodyLimit(ctx, http.MethodGet, u, nil, []int{http.StatusOK, http.StatusMovedPermanently, http.StatusNotFound}, maxResponseBytes)
	if err != nil {
		return BranchExistence{}, fmt.Errorf("fetch branch %q of %s: %w", name, reference, err)
	}
	exists, err := decodeBranchExistence(status, body, name)
	if err != nil {
		return BranchExistence{}, fmt.Errorf("fetch branch %q of %s: %w", name, reference, err)
	}
	return BranchExistence{Name: name, Exists: exists}, nil
}

// branchPayload は、ブランチの取得の 200 と 404 の本文のうち reco が読むフィールド。欠落を検出するため、ポインタで受ける。
type branchPayload struct {
	Name    *string `json:"name"`
	Message *string `json:"message"`
}

// decodeBranchExistence は、name のブランチの取得の応答を、存在の観測に読む。読み方 (301 と 404 の扱い) は General の設計の観測に従う。
func decodeBranchExistence(status int, body []byte, name string) (bool, error) {
	if status == http.StatusMovedPermanently {
		return false, nil
	}
	var p branchPayload
	parseErr := json.Unmarshal(body, &p)
	if status == http.StatusNotFound {
		if parseErr == nil && p.Message != nil && *p.Message == branchNotFoundMessage {
			return false, nil
		}
		return false, classifyFailure(status, nil)
	}
	if parseErr != nil {
		return false, fmt.Errorf("%w: %w", ErrUnexpectedResponse, parseErr)
	}
	if p.Name == nil || *p.Name != name {
		return false, fmt.Errorf("%w: the response is not for the requested branch", ErrUnexpectedResponse)
	}
	return true, nil
}
