package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// retention は保持日数の観測値と、同じ取得で GitHub が返す、保持日数の上限である。
// 上限は設定の値ではないため、SettingObservation にせず観測値と並べて持つ。保持日数は取得条件を持たない。
type retention struct {
	Days               int
	MaximumAllowedDays int
}

// recordSettings は、保持日数の観測値と、その上限を b に渡す。
func (r retention) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.RetentionDays, observation.Observed(setting.RetentionDaysValue(r.Days)))
	b.SetMaximumAllowed(setting.RetentionDays, r.MaximumAllowedDays)
}

// observeRetention は保持日数とその上限を、公開範囲によらず読み取る。
func (c *Client) observeRetention(ctx context.Context, reference repository.Reference) (retention, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.retentionURL(reference), nil, http.StatusOK)
	if err != nil {
		return retention{}, err
	}
	return decodeRetention(body)
}

// retentionPayload は欠落と null を検出するため、フィールドをポインタで受ける。
type retentionPayload struct {
	Days               *int `json:"days"`
	MaximumAllowedDays *int `json:"maximum_allowed_days"`
}

// decodeRetention は保持期間の応答本文を、保持日数の観測値とその上限に変換する。
// 上限を超える日数も、上限があとから下がった状態としてあり得るため、範囲を確かめずにそのまま持つ。
// 1 未満の上限は取得契約に適合しない応答とする (Actions の設計の観測)。
func decodeRetention(data []byte) (retention, error) {
	p, fields, err := decodePayload[retentionPayload](data)
	if err != nil {
		return retention{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("days", p.Days), required("maximum_allowed_days", p.MaximumAllowedDays)); err != nil {
		return retention{}, err
	}
	if *p.MaximumAllowedDays < 1 {
		return retention{}, fmt.Errorf("%w: unsupported value: maximum_allowed_days", observation.ErrUnexpectedResponse)
	}
	return retention{Days: *p.Days, MaximumAllowedDays: *p.MaximumAllowedDays}, nil
}
