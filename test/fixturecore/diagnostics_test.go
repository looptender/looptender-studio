package fixturecore

import (
	"encoding/json"
	"fmt"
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
		"breakdown": {
			"withheld": [
				{"kind":"idle_unchanged","count":"7"},
				{"kind":"child_busy","count":"1"},
				{"kind":"child_input","count":"1"},
				{"kind":"idle","count":"1"},
				{"kind":"limit_wait","count":"1"},
				{"kind":"network_down","count":"1"},
				{"kind":"other","count":"1"}
			],
			"sent": [
				{"kind":"wake","count":"20"},
				{"kind":"nudge","count":"3"},
				{"kind":"reprompt","count":"2"},
				{"kind":"turn_retry","count":"2"},
				{"kind":"handoff","count":"1"},
				{"kind":"switch_back","count":"1"}
			]
		},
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

func TestBBLoopDiagnosticsBreakdown(t *testing.T) {
	check := valid(t, "loopDiagnostics")
	raw := check(json.RawMessage(bbLoopDiagnostics), nil)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	usage := doc["usage"].(map[string]any)
	breakdown := usage["breakdown"].(map[string]any)
	delete(usage, "breakdown")
	check(json.Marshal(doc))

	const max = "9,223,372,036,854,775,807"
	const over = "9,223,372,036,854,775,808"
	for _, field := range []string{"withheld", "sent"} {
		limit := maps.Clone(usage)
		limit["silent"] = max
		limit["withheld"] = "0"
		limit["sent"] = "0"
		limit[field] = max
		rows := map[string]any{"withheld": []any{}, "sent": []any{}}
		first := breakdown[field].([]any)[0].(map[string]any)
		rows[field] = []any{map[string]any{"kind": first["kind"], "count": max}}
		limit["breakdown"] = rows
		doc["usage"] = limit
		check(json.Marshal(doc))
	}
	doc["usage"] = usage

	s := schema(t)
	reject := func(name string, value any) {
		t.Run(name, func(t *testing.T) {
			usage["breakdown"] = value
			bad, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Validate("loopDiagnostics", bad); err == nil {
				t.Fatalf("accepted %s", bad)
			}
		})
	}
	reject("null", nil)
	reject("array", []any{})
	extra := maps.Clone(breakdown)
	extra["silent"] = []any{}
	reject("extra field", extra)

	for _, pair := range []struct{ field, kind, wrong string }{
		{"withheld", "idle", "wake"},
		{"sent", "wake", "idle"},
	} {
		field := pair.field
		missing := maps.Clone(breakdown)
		delete(missing, field)
		reject(field+"/missing", missing)
		rows := breakdown[field].([]any)
		for _, tc := range []struct {
			name  string
			value any
		}{
			{"null", nil},
			{"object", map[string]any{}},
			{"too many rows", append(rows, rows[0])},
			{"null row", []any{nil}},
			{"missing kind", []any{map[string]any{"count": "1"}}},
			{"missing count", []any{map[string]any{"kind": pair.kind}}},
			{"wrong kind", []any{map[string]any{"kind": pair.wrong, "count": "1"}}},
			{"extra field", []any{map[string]any{"kind": pair.kind, "count": "1", "target": "example"}}},
		} {
			bad := maps.Clone(breakdown)
			bad[field] = tc.value
			reject(field+"/"+tc.name, bad)
		}
		for _, count := range []any{nil, 1, "0", "-1", "01", "1000", "1,00", over} {
			bad := maps.Clone(breakdown)
			bad[field] = []any{map[string]any{"kind": pair.kind, "count": count}}
			reject(fmt.Sprintf("%s/count %v", field, count), bad)
		}
	}
}
