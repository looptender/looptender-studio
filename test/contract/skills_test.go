package contract_test

import (
	"context"
	"testing"

	"github.com/looptender/looptender-studio/test/contract"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestFixtureSkillsWithRouteFoldersMatchTheSchema(t *testing.T) {
	s, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, identifiers := range []bool{false, true} {
		raw, err := fixturecore.New(nil).Skills(context.Background(), identifiers)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Validate("skills", raw); err != nil {
			t.Errorf("identifiers=%v: %v", identifiers, err)
		}
	}
	if err := s.Validate("skills", []byte(`{"schemaVersion":2,"readAt":"2026-12-12T09:00:00Z","coverage":"incomplete","discovery":"not_verified","ownership":"unknown","comparison":"skill_md_bytes_only","identifiers":false,"roots":[],"skills":[],"omitted":0,"routeFoldersOmitted":2,"routeFoldersProblem":"routes_unreadable"}`)); err != nil {
		t.Errorf("a route folder problem was refused: %v", err)
	}
	if err := s.Validate("skills", []byte(`{"schemaVersion":2,"readAt":"2026-12-12T09:00:00Z","coverage":"incomplete","discovery":"not_verified","ownership":"unknown","comparison":"skill_md_bytes_only","identifiers":false,"roots":[],"skills":[],"omitted":0,"routeFoldersProblem":"something_else"}`)); err == nil {
		t.Error("an unknown route folder problem was accepted")
	}
	if err := s.Validate("skills", []byte(`{"schemaVersion":2,"readAt":"2026-12-12T09:00:00Z","coverage":"complete_selected_scope","discovery":"not_verified","ownership":"unknown","comparison":"skill_md_bytes_only","identifiers":false,"roots":[{"harness":"Codex","scope":"account","state":"observed"}],"skills":[],"omitted":0}`)); err == nil {
		t.Error("an unknown scope was accepted")
	}
}

func TestSkillDocumentRequestsAreBoundToOneCopy(t *testing.T) {
	s, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind, body string
		ok         bool
	}{
		{"skillDocumentCreate", `{"action":"create","folder":"~/.agents/skills","name":"review","content":"example"}`, true},
		{"skillDocumentCreate", `{"action":"create","folder":"/tmp","name":"review","content":"example"}`, false},
		{"skillDocumentEdit", `{"action":"edit","name":"review","location":"~/.agents/skills","content":"new","digest":"short"}`, false},
		{"skillDocumentRead", `{"name":"review","location":"~/.agents/skills","digest":"short","path":"private"}`, false},
		{"skillDocument", `{"schemaVersion":1,"content":"example","revision":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","editable":true}`, true},
	} {
		if err := s.Validate(tc.kind, []byte(tc.body)); (err == nil) != tc.ok {
			t.Fatalf("%s validation got %v", tc.kind, err)
		}
	}
}
