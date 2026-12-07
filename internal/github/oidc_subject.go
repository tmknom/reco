package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// oidcSubject は OIDC トークンの subject クレームのうち、reco が観測する設定である。
// subject のカスタマイズは取得条件を持たないが、公式の仕様が省略を許す use_immutable_subject が返らなければ観測不能になる。
type oidcSubject struct {
	Customization observation.SettingObservation[setting.OIDCSubjectCustomization]
}

// recordSettings は、subject のカスタマイズの観測結果を b に渡す。
func (s oidcSubject) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.OIDCSubject, observation.Convert(s.Customization, setting.OIDCSubjectCustomizationValue))
}

// observeOIDCSubject は subject のカスタマイズを、公開範囲によらず読み取る。
func (c *Client) observeOIDCSubject(ctx context.Context, reference repository.Reference) (oidcSubject, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.oidcSubjectURL(reference), nil, http.StatusOK)
	if err != nil {
		return oidcSubject{}, err
	}
	customization, err := decodeOIDCSubject(body)
	if err != nil {
		return oidcSubject{}, err
	}
	return oidcSubject{Customization: customization}, nil
}

// oidcSubjectPayload は、必須の use_default の欠落と null をポインタで検出し、
// 公式の仕様が省略を許す use_immutable_subject は欠落と null を区別するため、未解釈のまま受ける。
// key の要素もポインタで受けるのは、string で受けると null の要素が空文字列としてデコードされるためである。
// key の並びの欠落と null は、どちらも nil として同じに扱う。
type oidcSubjectPayload struct {
	UseDefault          *bool           `json:"use_default"`
	IncludeClaimKeys    []*string       `json:"include_claim_keys"`
	UseImmutableSubject json.RawMessage `json:"use_immutable_subject"`
}

// decodeOIDCSubject は subject のカスタマイズの応答本文を観測結果に変換する。
// key の要素は、観測値に含めない use_default が真の応答でも確かめ、未知の形を観測値にしない。
// 3項目は一つの値のため、use_immutable_subject が返らなければ、残りの2項目だけを観測値にせず、設定の全体を観測不能にする。
func decodeOIDCSubject(data []byte) (observation.SettingObservation[setting.OIDCSubjectCustomization], error) {
	p, fields, err := decodePayload[oidcSubjectPayload](data)
	if err != nil {
		return observation.SettingObservation[setting.OIDCSubjectCustomization]{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := requireFields(fields, "", required("use_default", p.UseDefault)); err != nil {
		return observation.SettingObservation[setting.OIDCSubjectCustomization]{}, err
	}
	immutable, returned, err := optionalValue[bool]("use_immutable_subject", p.UseImmutableSubject)
	if err != nil {
		return observation.SettingObservation[setting.OIDCSubjectCustomization]{}, err
	}
	if slices.Contains(p.IncludeClaimKeys, nil) {
		return observation.SettingObservation[setting.OIDCSubjectCustomization]{}, fmt.Errorf("%w: include_claim_keys has a null element", observation.ErrUnexpectedResponse)
	}
	if !returned {
		return observation.Unavailable[setting.OIDCSubjectCustomization](observation.UnverifiableNotReturned), nil
	}
	customization := setting.OIDCSubjectCustomization{UseDefault: *p.UseDefault, UseImmutableSubject: &immutable}
	if !customization.UseDefault {
		for _, key := range p.IncludeClaimKeys {
			customization.IncludeClaimKeys = append(customization.IncludeClaimKeys, *key)
		}
	}
	return observation.Observed(customization), nil
}
