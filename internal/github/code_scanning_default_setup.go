package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// CodeScanningDefaultSetup は CodeQL Default setup の領域のうち、reco が観測する設定である。非公開かアーカイブ済みのリポジトリでは4つとも観測不能になる。
// 解析する言語は列挙にせず、GitHub が返した順と重複を保つ（Security の設計の観測）。
type CodeScanningDefaultSetup struct {
	State       SettingObservation[setting.CodeScanningDefaultSetupState]
	Languages   SettingObservation[[]string]
	QuerySuite  SettingObservation[setting.CodeScanningQuerySuite]
	ThreatModel SettingObservation[setting.CodeScanningThreatModel]
}

// observeCodeScanningDefaultSetup は、公開範囲かアーカイブ状態が取得条件に当たれば要求を送らずに観測不能とし、当たらなければ Default setup を読み取る。
// 公開でアーカイブしていないと観測したあとの失敗は、403 と 404 を含めて観測不能にも未構成にも読み替えず error として返す。
func (c *Client) observeCodeScanningDefaultSetup(ctx context.Context, reference repository.Reference, private, archived bool) (CodeScanningDefaultSetup, error) {
	if reason, unavailable := codeScanningDefaultSetupUnavailability(private, archived); unavailable {
		return unavailableCodeScanningDefaultSetup(reason), nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.codeScanningDefaultSetupURL(reference), nil, http.StatusOK)
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	return decodeCodeScanningDefaultSetup(body)
}

// codeScanningDefaultSetupUnavailability は、観測した公開範囲とアーカイブ状態から、Default setup が取得条件により観測不能になる理由を返す。
// 読み取り要求を送るかもこの戻り値で決め、表す理由と送る条件を食い違わせない。
// 両方に当たれば、アーカイブを解除しても変わらない非公開を理由にする。
func codeScanningDefaultSetupUnavailability(private, archived bool) (reason UnavailableReason, unavailable bool) {
	switch {
	case private:
		return UnavailablePrivateRepository, true
	case archived:
		return UnavailableArchivedRepository, true
	}
	return 0, false
}

// codeScanningDefaultSetupPayload は欠落と null を検出するため、フィールドをポインタで受ける。
// 言語の要素もポインタで受けるのは、string で受けると null の要素が空文字列としてデコードされるためである。
type codeScanningDefaultSetupPayload struct {
	State       *string    `json:"state"`
	Languages   *[]*string `json:"languages"`
	QuerySuite  *string    `json:"query_suite"`
	ThreatModel *string    `json:"threat_model"`
}

// decodeCodeScanningDefaultSetup は Default setup の応答本文を4つの設定の観測結果に変換する。
// 3項目は状態が構成済みのときだけ読む（Security の設計の観測）。
func decodeCodeScanningDefaultSetup(data []byte) (CodeScanningDefaultSetup, error) {
	var p codeScanningDefaultSetupPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return CodeScanningDefaultSetup{}, fmt.Errorf("%w: %w", ErrUnexpectedResponse, err)
	}
	if p.State == nil {
		return CodeScanningDefaultSetup{}, fmt.Errorf("%w: missing fields: state", ErrUnexpectedResponse)
	}
	state, ok := setting.ParseCodeScanningDefaultSetupState(*p.State)
	if !ok {
		return unavailableCodeScanningDefaultSetup(UnavailableUnknownValue), nil
	}
	if state == setting.CodeScanningDefaultSetupNotConfigured {
		notConfigured := unavailableCodeScanningDefaultSetup(UnavailableDefaultSetupNotConfigured)
		notConfigured.State = Observed(state)
		return notConfigured, nil
	}
	var missing []string
	if p.Languages == nil {
		missing = append(missing, "languages")
	}
	if p.QuerySuite == nil {
		missing = append(missing, "query_suite")
	}
	if p.ThreatModel == nil {
		missing = append(missing, "threat_model")
	}
	if len(missing) > 0 {
		return CodeScanningDefaultSetup{}, fmt.Errorf("%w: missing fields: %s", ErrUnexpectedResponse, strings.Join(missing, ", "))
	}
	languages := make([]string, len(*p.Languages))
	for i, language := range *p.Languages {
		if language == nil {
			return CodeScanningDefaultSetup{}, fmt.Errorf("%w: unsupported value: languages", ErrUnexpectedResponse)
		}
		languages[i] = *language
	}
	return CodeScanningDefaultSetup{
		State:       Observed(state),
		Languages:   Observed(languages),
		QuerySuite:  enumObservation(*p.QuerySuite, setting.ParseCodeScanningQuerySuite),
		ThreatModel: enumObservation(*p.ThreatModel, setting.ParseCodeScanningThreatModel),
	}, nil
}

// unavailableCodeScanningDefaultSetup は、4つの設定を同じ理由 reason の観測不能にした観測結果を返す。
func unavailableCodeScanningDefaultSetup(reason UnavailableReason) CodeScanningDefaultSetup {
	return CodeScanningDefaultSetup{
		State:       Unavailable[setting.CodeScanningDefaultSetupState](reason),
		Languages:   Unavailable[[]string](reason),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](reason),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](reason),
	}
}
