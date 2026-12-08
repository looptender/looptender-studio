package contract

import (
	"strings"
	"testing"
)

func TestValidateAcceptsTheContractExample(t *testing.T) {
	s := mustLoad(t)
	doc := `{"schemaVersion":2,"readAt":"2026-12-07T09:00:00Z","complete":true,
	"summary":{"loops":1,"working":1,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0},
	"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"items":[]},
	"work":{"availability":"available","usage":"not_reported","pullRequests":"not_looked_up","items":[]}}`
	if err := s.Validate("snapshot", []byte(doc)); err != nil {
		t.Fatalf("valid snapshot refused: %v", err)
	}
	proposal := `{"kind":"loop","action":"pause","key":"k-api","target":"example-api","title":"Pause example-api","summary":"Not paused yet · review and confirm on this device.","preparePath":"api/v2/loops/k-api/prepare","confirmPath":"api/v2/loops/k-api/confirm","prepareBody":{"action":"pause"},"confirmBody":{"action":"pause"}}`
	if err := s.Validate("askProposal", []byte(proposal)); err != nil {
		t.Fatalf("valid askProposal refused: %v", err)
	}
	acctProposal := `{"kind":"account","action":"set_account_reserve","account":"acct-1","reservePercent":25,"target":"claude-a","title":"Set personal reserve on claude-a to 25%","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/accounts/prepare","confirmPath":"api/v2/accounts/confirm","prepareBody":{"action":"set_account_reserve","account":"acct-1","reservePercent":25},"confirmBody":{"action":"set_account_reserve"},"requiresAllowChanges":true}`
	if err := s.Validate("askProposal", []byte(acctProposal)); err != nil {
		t.Fatalf("valid account askProposal refused: %v", err)
	}
}

func TestValidateReportsEachKindOfMistake(t *testing.T) {
	s := mustLoad(t)
	cases := []struct {
		name, def, doc, want string
	}{
		{"missing required", "info", `{"schemaVersion":2,"changes":"controls","person":true}`, `missing required "presence"`},
		{"wrong const", "info", `{"schemaVersion":1,"changes":"controls","person":true,"presence":false}`, "want 2"},
		{"bad enum", "info", `{"schemaVersion":2,"changes":"everything","person":true,"presence":false}`, "is not one of"},
		{"wrong type", "lane", `{"number":"one","state":"working","phrase":"Working"}`, "want integer"},
		{"bad time", "need", `{"key":"k","loop":"l","kind":"waiting","reason":"r","actions":[],"since":"yesterday"}`, "is not a date-time"},
		{"below minimum", "summary", `{"loops":-1,"working":0,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0}`, "below the minimum"},
		{"above maximum", "account", `{"label":"a","provider":"codex","state":"reported","windows":[],"loops":[],"reservePercent":55}`, "above the maximum"},
		{"not multipleOf", "account", `{"label":"a","provider":"codex","state":"reported","windows":[],"loops":[],"reservePercent":7}`, "not a multiple of"},
		{"bad nested item", "need", `{"key":"k","loop":"l","kind":"waiting","reason":"r","actions":["delete"]}`, "need.actions[0]"},
		{"lane id pattern", "workLane", `{"id":"../x","kind":"native","name":"x","harness":"codex","state":"running","phrase":"Running"}`, "does not match"},
		{"lane kind", "workLane", `{"id":"x","kind":"thread","name":"x","harness":"codex","state":"running","phrase":"Running"}`, "is not one of"},
		{"pattern", "memoryRef", `{"id":"../secret","title":"t"}`, "does not match"},
		{"null for optional field", "loop", `{"key":"k","name":"n","state":"off","phrase":"Off","reason":"","needsYou":false,"supervisor":"none_recorded","can":[],"lanes":{"availability":"none","items":[],"omitted":0,"usage":"not_reported"},"inactive":false,"archived":false,"checkedAt":null}`, "loop.checkedAt: want string"},
		{"bad ask proposal path", "askProposal", `{"kind":"loop","action":"pause","target":"example-api","title":"Pause","summary":"Review","preparePath":"../evil/prepare","confirmPath":"api/v2/loops/k1/confirm","prepareBody":{"action":"pause"},"confirmBody":{"action":"pause"}}`, "does not match"},
		{"bad work new action", "workNewConfirmRequest", `{"action":"delete_lane"}`, "want launch_lane"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := s.Validate(tc.def, []byte(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestEveryKeywordInTheSchemaIsSupported(t *testing.T) {
	s := mustLoad(t)
	supported := map[string]bool{
		"$ref": true, "type": true, "required": true, "properties": true,
		"additionalProperties": true, "items": true, "enum": true, "const": true,
		"format": true, "minimum": true, "maximum": true, "multipleOf": true, "pattern": true,
	}
	var walk func(path string, node map[string]any)
	walk = func(path string, node map[string]any) {
		for keyword, arg := range node {
			if !supported[keyword] && !ignoredKeywords[keyword] {
				t.Errorf("%s: keyword %q is not supported by this checker", path, keyword)
			}
			switch keyword {
			case "properties":
				for name, sub := range arg.(map[string]any) {
					walk(path+"."+name, sub.(map[string]any))
				}
			case "items":
				walk(path+"[]", arg.(map[string]any))
			}
		}
	}
	for _, name := range s.Definitions() {
		walk(name, s.defs[name].(map[string]any))
	}
}

func mustLoad(t *testing.T) *Schema {
	t.Helper()
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}
