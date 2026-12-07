package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
)

// branchNotFoundMessage は、GitHub がブランチの取得で、リポジトリは見つけたがブランチがないときに返す 404 の message。
// リポジトリを見つけられないときの 404 は Not Found で、文言が違う (GitHub API 通信の設計のブランチの存在の読み取り)。
const branchNotFoundMessage = "Branch not found"

// observeNamedBranch は、name のブランチの存在を読む。パスに組み込めない名前は、要求を送らずに失敗する。
// 失敗の文言にブランチの名前を入れるのは、どのブランチで失敗したかを示す識別子で、秘密情報ではないため。%q で制御文字をエスケープする。
func (c *Client) observeNamedBranch(ctx context.Context, reference repository.Reference, name string) (observation.BranchExistence, error) {
	u, ok := c.branchURL(reference, name)
	if !ok {
		return observation.BranchExistence{}, fmt.Errorf("fetch branch %q of %s: %w: the name cannot be sent as a path element", name, reference, observation.ErrUnexpectedResponse)
	}
	status, body, err := c.sendWithBodyLimit(ctx, http.MethodGet, u, nil, []int{http.StatusOK, http.StatusMovedPermanently, http.StatusNotFound}, maxResponseBytes)
	if err != nil {
		return observation.BranchExistence{}, fmt.Errorf("fetch branch %q of %s: %w", name, reference, err)
	}
	exists, err := decodeBranchExistence(status, body, name)
	if err != nil {
		return observation.BranchExistence{}, fmt.Errorf("fetch branch %q of %s: %w", name, reference, err)
	}
	return observation.BranchExistence{Name: name, Exists: exists}, nil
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
		return false, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, parseErr)
	}
	if p.Name == nil || *p.Name != name {
		return false, fmt.Errorf("%w: the response is not for the requested branch", observation.ErrUnexpectedResponse)
	}
	return true, nil
}
