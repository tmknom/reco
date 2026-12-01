package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Dependabot は Dependabot の領域のうち、reco が観測する設定である。どちらも取得条件を持たない。
// SecurityUpdates は、GitHub が reco の意味を知らない組を返したときだけ観測不能になる。
type Dependabot struct {
	Alerts          bool
	SecurityUpdates SettingObservation[setting.DependabotSecurityUpdatesState]
}

// UnknownSecurityUpdatesCombination は、Dependabot security updates の取得で reco が知らない値として読む、ただ一つの組である。
// 表示が汎用の文言の代わりに返った組を示すために使う。組を変えたらこの値も変え、組を増やすなら、観測結果がどの組かを持つ形に変える。
const UnknownSecurityUpdatesCombination = "enabled: false with paused: true"

// observeDependabot は Dependabot の2設定を読み取る。片方だけの観測結果は作らない。
func (c *Client) observeDependabot(ctx context.Context, reference repository.Reference, admin bool) (Dependabot, error) {
	alerts, err := c.observeDependabotAlerts(ctx, reference, admin)
	if err != nil {
		return Dependabot{}, fmt.Errorf("fetch dependabot alerts %s: %w", reference, err)
	}
	updates, err := c.observeDependabotSecurityUpdates(ctx, reference)
	if err != nil {
		return Dependabot{}, fmt.Errorf("fetch dependabot security updates %s: %w", reference, err)
	}
	return Dependabot{Alerts: alerts, SecurityUpdates: updates}, nil
}

// observeDependabotAlerts は、ステータスで値を返す Dependabot alerts の取得を送る。
// リダイレクトやレート制限の分類をほかの取得と揃えるため send を通す。
func (c *Client) observeDependabotAlerts(ctx context.Context, reference repository.Reference, admin bool) (bool, error) {
	_, _, err := c.send(ctx, http.MethodGet, c.vulnerabilityAlertsURL(reference), nil, http.StatusNoContent)
	return dependabotAlertsEnabled(err, admin)
}

// observeDependabotSecurityUpdates は Dependabot security updates を読み取る。無効も 200 で返るため、404 は読み替えない。
func (c *Client) observeDependabotSecurityUpdates(ctx context.Context, reference repository.Reference) (SettingObservation[setting.DependabotSecurityUpdatesState], error) {
	_, body, err := c.send(ctx, http.MethodGet, c.automatedSecurityFixesURL(reference), nil, http.StatusOK)
	if err != nil {
		return SettingObservation[setting.DependabotSecurityUpdatesState]{}, err
	}
	return decodeAutomatedSecurityFixes(body)
}

// dependabotAlertsEnabled は、Dependabot alerts の取得の結果を有効状態に読む。
// 404 は無効のときにも権限の不足やリポジトリの不存在のときにも返るため、admin のアクセスを確かめたときに限り無効と読む。
func dependabotAlertsEnabled(err error, admin bool) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrNotFound) && admin {
		return false, nil
	}
	return false, err
}

// automatedSecurityFixesPayload は欠落と null を検出するため、各フィールドをポインタで受ける。
type automatedSecurityFixesPayload struct {
	Enabled *bool `json:"enabled"`
	Paused  *bool `json:"paused"`
}

// decodeAutomatedSecurityFixes は Dependabot security updates の応答本文を観測結果に変換する。
// 無効で一時停止中という組を知らない値の観測不能にする理由は、Security の設計の観測が定める。
func decodeAutomatedSecurityFixes(data []byte) (SettingObservation[setting.DependabotSecurityUpdatesState], error) {
	var p automatedSecurityFixesPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return SettingObservation[setting.DependabotSecurityUpdatesState]{}, fmt.Errorf("%w: %w", ErrUnexpectedResponse, err)
	}
	var missing []string
	if p.Enabled == nil {
		missing = append(missing, "enabled")
	}
	if p.Paused == nil {
		missing = append(missing, "paused")
	}
	if len(missing) > 0 {
		return SettingObservation[setting.DependabotSecurityUpdatesState]{}, fmt.Errorf("%w: missing fields: %s", ErrUnexpectedResponse, strings.Join(missing, ", "))
	}
	switch {
	case *p.Enabled && *p.Paused:
		return Observed(setting.DependabotSecurityUpdatesPaused), nil
	case *p.Enabled:
		return Observed(setting.DependabotSecurityUpdatesEnabled), nil
	case *p.Paused:
		// UnknownSecurityUpdatesCombination の組である
		return Unavailable[setting.DependabotSecurityUpdatesState](UnavailableUnknownValue), nil
	default:
		return Observed(setting.DependabotSecurityUpdatesDisabled), nil
	}
}
