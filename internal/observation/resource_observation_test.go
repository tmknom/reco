package observation

import (
	"reflect"
	"testing"
)

// TestLookupResource は、一覧との名前の突き合わせから、存在する、存在しない、名前の同一性を判定できないことを理由とする観測不能のいずれかを導く規則を確かめる。
//
//trace:checks FR-004
func TestLookupResource(t *testing.T) {
	declared := mustEnvironmentName(t, "production")
	const undetermined = "café"
	cases := []struct {
		name  string
		items []string
		want  resourceObservation[string]
	}{
		{
			name:  "the same name exists as the observed item",
			items: []string{"staging", "PRODUCTION"},
			want:  resourceObservation[string]{state: resourceExisting, existing: "PRODUCTION"},
		},
		{
			name:  "only different names is absent",
			items: []string{"staging", "prod"},
			want:  resourceObservation[string]{state: resourceAbsent},
		},
		{
			name:  "only an undetermined name is unavailable as existence unknown",
			items: []string{undetermined},
			want:  resourceObservation[string]{state: resourceUnavailable, reason: UnverifiableExistenceUnknown},
		},
		{
			name:  "a different name after an undetermined name is still unavailable",
			items: []string{undetermined, "staging"},
			want:  resourceObservation[string]{state: resourceUnavailable, reason: UnverifiableExistenceUnknown},
		},
		{
			name:  "an undetermined name before the same name does not hide the same name",
			items: []string{undetermined, "production"},
			want:  resourceObservation[string]{state: resourceExisting, existing: "production"},
		},
		{
			name:  "an undetermined name after the same name does not hide the same name",
			items: []string{"production", undetermined},
			want:  resourceObservation[string]{state: resourceExisting, existing: "production"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lookupResource(tc.items, func(item string) string { return item }, declared.Compare)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("lookupResource(%q) = %+v, want %+v", tc.items, got, tc.want)
			}
		})
	}
}
