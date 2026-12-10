package observationview

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// Observation は、設定かリポジトリリソースの観測結果。値、観測不能の理由、存在を別のフィールドで持ち、判別のフィールドと null を使わない。
// Value に入れるのは、真偽値、整数、文字列、nil でないスライス、出力用の型の値だけにする。nil のスライスは null になるため。
type Observation struct {
	// Existence は、リポジトリリソースで存在を確かめたときだけ持つ。真偽値にしないのは、ないフィールドを受け手が偽と読み、存在しないことと取り違えるため。
	Existence         Existence    `json:"existence,omitempty"`
	Value             any          `json:"value,omitempty"`
	UnavailableReason string       `json:"unavailable_reason,omitempty"`
	RelatedSettings   []Identifier `json:"related_settings,omitempty"`
}

// Existence は、リポジトリリソースの存在。
type Existence string

const (
	ExistencePresent Existence = "present"
	ExistenceAbsent  Existence = "absent"
)

// ObservationOf は、key の設定の観測結果 observed を、JSON 出力の観測結果にする。
func ObservationOf(key setting.Key, observed observation.SettingObservation[setting.Value]) Observation {
	if v, ok := observed.Value(); ok {
		existence, value := EncodeValue(key, v)
		return Observation{Existence: existence, Value: value}
	}
	return unavailableObservation(observed.UnavailableReason())
}

// unavailableObservation は、理由 reason の観測不能を表す観測結果を返す。
// 存在を示すかは、キーによらず理由だけで決める (ドメインモデル「存在の観測」)。ほかの理由で存在を示すと、確かめていない存在を受け手に読ませる。
func unavailableObservation(reason observation.UnavailableReason) Observation {
	word, related := UnavailableReason(reason)
	o := Observation{UnavailableReason: word, RelatedSettings: related}
	if reason == observation.UnverifiableUninterpretedParts {
		o.Existence = ExistencePresent
	}
	return o
}
