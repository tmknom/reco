package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// codeScanningDefaultSetup は CodeQL Default setup の領域のうち、reco が観測する設定である。非公開リポジトリでは4つとも観測不能になる。
// 解析する言語は列挙にせず、GitHub が返した順と重複を保つ（Security の設計の観測）。
type codeScanningDefaultSetup struct {
	State       observation.SettingObservation[setting.CodeScanningDefaultSetupState]
	Languages   observation.SettingObservation[[]string]
	QuerySuite  observation.SettingObservation[setting.CodeScanningQuerySuite]
	ThreatModel observation.SettingObservation[setting.CodeScanningThreatModel]
}

// recordSettings は、CodeQL Default setup の設定ごとの観測結果を b に渡す。
func (s codeScanningDefaultSetup) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.DefaultSetupState, observation.Convert(s.State, setting.CodeScanningDefaultSetupStateValue))
	b.SetSetting(setting.DefaultSetupLanguages, observation.Convert(s.Languages, setting.CodeScanningLanguagesValue))
	b.SetSetting(setting.DefaultSetupQuerySuite, observation.Convert(s.QuerySuite, setting.CodeScanningQuerySuiteValue))
	b.SetSetting(setting.DefaultSetupThreatModel, observation.Convert(s.ThreatModel, setting.CodeScanningThreatModelValue))
}

// observeCodeScanningDefaultSetup は、公開範囲が取得条件に当たれば要求を送らずに観測不能とし、当たらなければ Default setup を読み取る。
// 公開と観測したあとの失敗は、403 と 404 を含めて観測不能にも未構成にも読み替えず error として返す。
func (c *Client) observeCodeScanningDefaultSetup(ctx context.Context, reference repository.Reference, private bool) (codeScanningDefaultSetup, error) {
	if reason, unavailable := observation.UnavailableForVisibility(setting.DefaultSetupState, private); unavailable {
		return unavailableCodeScanningDefaultSetup(reason), nil
	}
	_, body, err := c.send(ctx, http.MethodGet, c.codeScanningDefaultSetupURL(reference), nil, http.StatusOK)
	if err != nil {
		return codeScanningDefaultSetup{}, err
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
func decodeCodeScanningDefaultSetup(data []byte) (codeScanningDefaultSetup, error) {
	var p codeScanningDefaultSetupPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return codeScanningDefaultSetup{}, fmt.Errorf("%w: %w", observation.ErrUnexpectedResponse, err)
	}
	if err := checkTypeIfPresent[[]*string]("languages", p.Languages); err != nil {
		return codeScanningDefaultSetup{}, err
	}
	if err := checkTypeIfPresent[string]("query_suite", p.QuerySuite); err != nil {
		return codeScanningDefaultSetup{}, err
	}
	if err := checkTypeIfPresent[string]("threat_model", p.ThreatModel); err != nil {
		return codeScanningDefaultSetup{}, err
	}
	rawState, returned, err := optionalValue[string]("state", p.State)
	if err != nil {
		return codeScanningDefaultSetup{}, err
	}
	if !returned {
		return unavailableCodeScanningDefaultSetup(observation.UnverifiableNotReturned), nil
	}
	state, ok := setting.ParseCodeScanningDefaultSetupState(rawState)
	if !ok {
		return unavailableCodeScanningDefaultSetup(observation.UnverifiableUnknownValue), nil
	}
	if state == setting.CodeScanningDefaultSetupNotConfigured {
		notConfigured := unavailableCodeScanningDefaultSetup(observation.UpperSettingState(setting.DefaultSetupState))
		notConfigured.State = observation.Observed(state)
		return notConfigured, nil
	}
	languages, err := languagesObservation(p.Languages)
	if err != nil {
		return codeScanningDefaultSetup{}, err
	}
	querySuite, err := optionalEnumObservation("query_suite", p.QuerySuite, setting.ParseCodeScanningQuerySuite)
	if err != nil {
		return codeScanningDefaultSetup{}, err
	}
	threatModel, err := optionalEnumObservation("threat_model", p.ThreatModel, setting.ParseCodeScanningThreatModel)
	if err != nil {
		return codeScanningDefaultSetup{}, err
	}
	return codeScanningDefaultSetup{
		State:       observation.Observed(state),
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
		return fmt.Errorf("%w: %s: %w", observation.ErrUnexpectedResponse, field, err)
	}
	return nil
}

// languagesObservation は、構成済みの Default setup の languages を観測結果にする。
// 要素を *string で受けるのは、null の要素を空文字列と読まないため。
func languagesObservation(raw json.RawMessage) (observation.SettingObservation[[]string], error) {
	items, returned, err := optionalValue[[]*string]("languages", raw)
	if err != nil {
		return observation.SettingObservation[[]string]{}, err
	}
	if !returned {
		return observation.Unavailable[[]string](observation.UnverifiableNotReturned), nil
	}
	languages := make([]string, len(items))
	for i, language := range items {
		if language == nil {
			return observation.SettingObservation[[]string]{}, fmt.Errorf("%w: unsupported value: languages", observation.ErrUnexpectedResponse)
		}
		languages[i] = *language
	}
	return observation.Observed(languages), nil
}

// unavailableCodeScanningDefaultSetup は、4つの設定を同じ理由 reason の観測不能にした観測結果を返す。
func unavailableCodeScanningDefaultSetup(reason observation.UnavailableReason) codeScanningDefaultSetup {
	return codeScanningDefaultSetup{
		State:       observation.Unavailable[setting.CodeScanningDefaultSetupState](reason),
		Languages:   observation.Unavailable[[]string](reason),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](reason),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](reason),
	}
}
