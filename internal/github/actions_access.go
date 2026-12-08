package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// actionsAccess はリポジトリ外のワークフローからのアクセスのうち、reco が観測する設定である。
type actionsAccess struct {
	AccessLevel observation.SettingObservation[setting.AccessLevel]
}

// recordSettings は、リポジトリ外のワークフローからのアクセスの観測結果を b に渡す。
func (a actionsAccess) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.ActionsAccessLevel, observation.Convert(a.AccessLevel, setting.AccessLevelValue))
}

// observeActionsAccess は、公開範囲が取得条件に当たれば要求を送らずに観測不能とし、当たらなければ access_level を読み取る。
// 非公開と観測したあとの失敗は、二つの要求のあいだに公開範囲が変わった可能性があっても、422 を含めて観測不能にせず error として返す。
func (c *Client) observeActionsAccess(ctx context.Context, reference repository.Reference, private bool) (actionsAccess, error) {
	if reason, unavailable := observation.UnavailableForVisibility(setting.ActionsAccessLevel, private); unavailable {
		return actionsAccess{AccessLevel: observation.Unavailable[setting.AccessLevel](reason)}, nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.actionsAccessURL(reference), nil, http.StatusOK)
	if err != nil {
		return actionsAccess{}, err
	}
	level, err := decodeActionsAccess(body)
	if err != nil {
		return actionsAccess{}, err
	}
	return actionsAccess{AccessLevel: level}, nil
}

// actionsAccessPayload は欠落と null を検出するため、フィールドをポインタで受ける。
type actionsAccessPayload struct {
	AccessLevel *string `json:"access_level"`
}

// decodeActionsAccess はリポジトリ外のワークフローからのアクセスの応答本文を access_level の観測結果に変換する。
// access_level は GitHub が値を足し得る列挙として読み、知らない値なら観測不能にする。
func decodeActionsAccess(data []byte) (observation.SettingObservation[setting.AccessLevel], error) {
	p, fields, err := decodePayload[actionsAccessPayload](data)
	if err != nil {
		return observation.SettingObservation[setting.AccessLevel]{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("access_level", p.AccessLevel)); err != nil {
		return observation.SettingObservation[setting.AccessLevel]{}, err
	}
	return observation.OfEnum(*p.AccessLevel, setting.ParseAccessLevel), nil
}
