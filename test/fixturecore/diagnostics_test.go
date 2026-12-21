package fixturecore

import (
	"encoding/json"
	"maps"
	"testing"
)

const bbLoopDiagnostics = `{
	"schemaVersion": 2,
	"loop": "l012345abcdef",
	"readAt": "2030-03-04T09:15:00Z",
	"usage": {
		"period": "2030-02-26 – 2030-03-04 UTC",
		"silent": "At least 37",
		"withheld": "At least 13",
		"sent": "At least 29",
		"context": "48,000 of 200,000 tokens (24%), reported by BB, read 1 h ago",
		"history": "Some check history is missing.",
		"days": [
			{"day":"Sun 3 Mar","lowest":"0","highest":"150,000","last":"0","window":"100,000","estimated":true},
			{"day":"Mon 4 Mar","lowest":"12,000","highest":"48,000","last":"48,000","window":"200,000"}
		]
	},
	"pr": {"state":"not_recorded","repo":"","number":"","historical":[]}
}`

func TestBBLoopDiagnosticsDays(t *testing.T) {
	check := valid(t, "loopDiagnostics")
	raw := check(json.RawMessage(bbLoopDiagnostics), nil)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	usage := doc["usage"].(map[string]any)
	days := usage["days"].([]any)
	if len(days) != 2 {
		t.Fatalf("want two days, got %v", days)
	}
	delete(usage, "days")
	check(json.Marshal(doc))
	usage["days"] = []any{}
	check(json.Marshal(doc))

	const max = "9,223,372,036,854,775,807"
	const over = "9,223,372,036,854,775,808"
	limit := maps.Clone(days[0].(map[string]any))
	for _, field := range []string{"lowest", "highest", "last", "window"} {
		limit[field] = max
	}
	usage["days"] = []any{limit}
	check(json.Marshal(doc))

	s := schema(t)
	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"null", "", nil},
		{"eight days", "", []any{days[0], days[1], days[0], days[1], days[0], days[1], days[0], days[1]}},
		{"zero window", "window", "0"},
		{"lowest overflow", "lowest", over},
		{"highest overflow", "highest", over},
		{"last overflow", "last", over},
		{"window overflow", "window", over},
		{"ungrouped high", "highest", "150000"},
		{"string estimate", "estimated", "true"},
		{"extra field", "target", "example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.field == "" {
				usage["days"] = tc.value
			} else {
				row := maps.Clone(days[0].(map[string]any))
				row[tc.field] = tc.value
				usage["days"] = []any{row}
			}
			bad, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Validate("loopDiagnostics", bad); err == nil {
				t.Fatalf("accepted %s", bad)
			}
		})
	}
}
