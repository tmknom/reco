package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// UnknownSecurityUpdatesCombination は、Dependabot security updates の取得で reco が知らない値として読む、ただ一つの組である。
// 表示が汎用の文言の代わりに返った組を示すために使う。組を変えたらこの値も変え、組を増やすなら、観測結果がどの組かを持つ形に変える。
const UnknownSecurityUpdatesCombination = "enabled: false with paused: true"

// dependabot は Dependabot の領域のうち、reco が観測する設定である。どちらも取得条件を持たない。
// SecurityUpdates は、GitHub が reco の意味を知らない組を返したときだけ観測不能になる。
type dependabot struct {
	Alerts          bool
	SecurityUpdates observation.SettingObservation[setting.DependabotSecurityUpdatesState]
}

// recordSettings は、Dependabot の設定ごとの観測結果を b に渡す。
func (d dependabot) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.DependabotAlerts, observation.Observed(setting.BoolValue(d.Alerts)))
	b.SetSetting(setting.DependabotSecurityUpdates, observation.Convert(d.SecurityUpdates, setting.DependabotSecurityUpdatesValue))
}

// observeDependabot は Dependabot の2設定を読み取る。片方だけの観測結果は作らない。
func (c *Client) observeDependabot(ctx context.Context, reference repository.Reference, admin bool) (dependabot, error) {
	alerts, err := c.observeDependabotAlerts(ctx, reference, admin)
	if err != nil {
		return dependabot{}, fmt.Errorf("fetch dependabot alerts %s: %w", reference, err)
	}
	updates, err := c.observeDependabotSecurityUpdates(ctx, reference)
	if err != nil {
		return dependabot{}, fmt.Errorf("fetch dependabot security updates %s: %w", reference, err)
	}
	return dependabot{Alerts: alerts, SecurityUpdates: updates}, nil
}

// observeDependabotAlerts は、ステータスで値を返す Dependabot alerts の取得を送る。
// リダイレクトやレート制限の分類をほかの取得と揃えるため send を通す。
func (c *Client) observeDependabotAlerts(ctx context.Context, reference repository.Reference, admin bool) (bool, error) {
	_, _, err := c.send(ctx, http.MethodGet, c.vulnerabilityAlertsURL(reference), nil, http.StatusNoContent)
	return dependabotAlertsEnabled(err, admin)
}

// observeDependabotSecurityUpdates は Dependabot security updates を読み取る。無効も 200 で返るため、404 は読み替えない。
func (c *Client) observeDependabotSecurityUpdates(ctx context.Context, reference repository.Reference) (observation.SettingObservation[setting.DependabotSecurityUpdatesState], error) {
	_, body, err := c.send(ctx, http.MethodGet, c.automatedSecurityFixesURL(reference), nil, http.StatusOK)
	if err != nil {
		return observation.SettingObservation[setting.DependabotSecurityUpdatesState]{}, err
	}
	return decodeAutomatedSecurityFixes(body)
}

// dependabotAlertsEnabled は、Dependabot alerts の取得の結果を有効状態に読む。
// 404 は無効のときにも権限の不足やリポジトリの不存在のときにも返るため、admin のアクセスを確かめたときに限り無効と読む。
func dependabotAlertsEnabled(err error, admin bool) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, observation.ErrNotFound) && admin {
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
func decodeAutomatedSecurityFixes(data []byte) (observation.SettingObservation[setting.DependabotSecurityUpdatesState], error) {
	p, fields, err := decodePayload[automatedSecurityFixesPayload](data)
	if err != nil {
		return observation.SettingObservation[setting.DependabotSecurityUpdatesState]{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("enabled", p.Enabled), required("paused", p.Paused)); err != nil {
		return observation.SettingObservation[setting.DependabotSecurityUpdatesState]{}, err
	}
	switch {
	case *p.Enabled && *p.Paused:
		return observation.Observed(setting.DependabotSecurityUpdatesPaused), nil
	case *p.Enabled:
		return observation.Observed(setting.DependabotSecurityUpdatesEnabled), nil
	case *p.Paused:
		// UnknownSecurityUpdatesCombination の組である
		return observation.Unavailable[setting.DependabotSecurityUpdatesState](observation.UnverifiableUnknownValue), nil
	default:
		return observation.Observed(setting.DependabotSecurityUpdatesDisabled), nil
	}
}
