package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// CodeScanningDefaultSetup は CodeQL Default setup の領域のうち、reco が観測する設定である。非公開リポジトリでは4つとも観測不能になる。
// 解析する言語は列挙にせず、GitHub が返した順と重複を保つ（Security の設計の観測）。
type CodeScanningDefaultSetup struct {
	State       SettingObservation[setting.CodeScanningDefaultSetupState]
	Languages   SettingObservation[[]string]
	QuerySuite  SettingObservation[setting.CodeScanningQuerySuite]
	ThreatModel SettingObservation[setting.CodeScanningThreatModel]
}

// observeCodeScanningDefaultSetup は、公開範囲が取得条件に当たれば要求を送らずに観測不能とし、当たらなければ Default setup を読み取る。
// 公開と観測したあとの失敗は、403 と 404 を含めて観測不能にも未構成にも読み替えず error として返す。
func (c *Client) observeCodeScanningDefaultSetup(ctx context.Context, reference repository.Reference, private bool) (CodeScanningDefaultSetup, error) {
	if reason, unavailable := unavailableInPrivateRepository(private); unavailable {
		return unavailableCodeScanningDefaultSetup(reason), nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.codeScanningDefaultSetupURL(reference), nil, http.StatusOK)
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	return decodeCodeScanningDefaultSetup(body)
}

// codeScanningDefaultSetupPayload は欠落と null を区別するため、フィールドを未解釈の値で受ける。
type codeScanningDefaultSetupPayload struct {
	State       json.RawMessage `json:"state"`
	Languages   json.RawMessage `json:"languages"`
	QuerySuite  json.RawMessage `json:"query_suite"`
	ThreatModel json.RawMessage `json:"threat_model"`
}

// decodeCodeScanningDefaultSetup は Default setup の応答本文を4つの設定の観測結果に変換する。
// state が返らなければ4つとも観測不能にし、3項目は構成済みのときだけ読む（Security の設計の観測）。
func decodeCodeScanningDefaultSetup(data []byte) (CodeScanningDefaultSetup, error) {
	var p codeScanningDefaultSetupPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return CodeScanningDefaultSetup{}, fmt.Errorf("%w: %w", ErrUnexpectedResponse, err)
	}
	if err := checkTypeIfPresent[[]*string]("languages", p.Languages); err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	if err := checkTypeIfPresent[string]("query_suite", p.QuerySuite); err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	if err := checkTypeIfPresent[string]("threat_model", p.ThreatModel); err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	rawState, returned, err := optionalValue[string]("state", p.State)
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	if !returned {
		return unavailableCodeScanningDefaultSetup(UnavailableNotReturned), nil
	}
	state, ok := setting.ParseCodeScanningDefaultSetupState(rawState)
	if !ok {
		return unavailableCodeScanningDefaultSetup(UnavailableUnknownValue), nil
	}
	if state == setting.CodeScanningDefaultSetupNotConfigured {
		notConfigured := unavailableCodeScanningDefaultSetup(UnavailableDefaultSetupNotConfigured)
		notConfigured.State = Observed(state)
		return notConfigured, nil
	}
	languages, err := languagesObservation(p.Languages)
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	querySuite, err := optionalEnumObservation("query_suite", p.QuerySuite, setting.ParseCodeScanningQuerySuite)
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	threatModel, err := optionalEnumObservation("threat_model", p.ThreatModel, setting.ParseCodeScanningThreatModel)
	if err != nil {
		return CodeScanningDefaultSetup{}, err
	}
	return CodeScanningDefaultSetup{
		State:       Observed(state),
		Languages:   languages,
		QuerySuite:  querySuite,
		ThreatModel: threatModel,
	}, nil
}

// checkTypeIfPresent は、raw が欠落か null でなければ T の値であることを確かめる。構成済みでないときに読まない項目の型も、取得契約に含めるため。
// 欠落と null を受け入れるのは、構成済みでないときの項目を読まないためで、構成済みのときの欠落と null は値を読む関数が分ける。
func checkTypeIfPresent[T any](field string, raw json.RawMessage) error {
	if raw == nil {
		return nil
	}
	var v *T
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrUnexpectedResponse, field, err)
	}
	return nil
}

// languagesObservation は、構成済みの Default setup の languages を観測結果にする。
// 要素を *string で受けるのは、null の要素を空文字列と読まないため。
func languagesObservation(raw json.RawMessage) (SettingObservation[[]string], error) {
	items, returned, err := optionalValue[[]*string]("languages", raw)
	if err != nil {
		return SettingObservation[[]string]{}, err
	}
	if !returned {
		return Unavailable[[]string](UnavailableNotReturned), nil
	}
	languages := make([]string, len(items))
	for i, language := range items {
		if language == nil {
			return SettingObservation[[]string]{}, fmt.Errorf("%w: unsupported value: languages", ErrUnexpectedResponse)
		}
		languages[i] = *language
	}
	return Observed(languages), nil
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
