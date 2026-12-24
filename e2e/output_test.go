package e2e

import (
	"bytes"
	"encoding/json"
	"testing"
)

// result は、JSON モードの結果のうち、受け入れテストが合否に使うフィールドである。
// 人向けの文は合否に使わないため、持たない。
type result struct {
	Status   string `json:"status"`
	Approval struct {
		Result string `json:"result"`
		Reason string `json:"reason"`
	} `json:"approval"`
	Repositories []struct {
		Changes []struct {
			Key     string `json:"key"`
			Current struct {
				UnavailableReason string `json:"unavailable_reason"`
			} `json:"current"`
			Applicability struct {
				State string `json:"state"`
			} `json:"applicability"`
		} `json:"changes"`
		LogicalChanges []struct {
			Result string `json:"result"`
			Reason string `json:"reason"`
		} `json:"logical_changes"`
	} `json:"repositories"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func decodeResult(t *testing.T, stdout *bytes.Buffer) result {
	t.Helper()
	var got result
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("decode stdout %q as one JSON object: %v", stdout.String(), err)
	}
	return got
}
