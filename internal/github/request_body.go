package github

import (
	"encoding/json"

	"github.com/tmknom/reco/internal/invariant"
)

// mustMarshalJSON は v を JSON にする。
// 本文の型は bool、整数、string と、それらのポインタ、slice、struct、string をキーとする map だけで組み、json.Marshaler を実装しないため、
// json.Marshal がどの値でも失敗しない。
// encoding/json に Must の関数がないため、この包みを置く。
func mustMarshalJSON(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		return invariant.Violated[[]byte]("github: marshal request body: %v", err)
	}
	return data
}

// nonNil は、nil の s を長さ 0 のスライスにして返す。
// encoding/json は nil のスライスを null にするため、空の集合を [] として送るときに通す。
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
