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
