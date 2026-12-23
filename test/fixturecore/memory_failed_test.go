package fixturecore

import (
	"context"
	"testing"
)

func TestMemoryFailsOnlyTheNamedRead(t *testing.T) {
	c := New(nil)
	if c.SetMemoryFailed("other") {
		t.Error("an unknown read was accepted")
	}
	if !c.SetMemoryFailed("decisions") {
		t.Fatal("decisions was not accepted")
	}
	if _, err := c.MemoryDecisions(context.Background()); err == nil {
		t.Error("decisions still answers")
	}
	if _, err := c.MemoryDue(context.Background()); err != nil {
		t.Errorf("due fails too: %v", err)
	}
	c.SetMemoryFailed("all")
	if _, err := c.MemoryImports(context.Background(), ""); err == nil {
		t.Error("imports still answers")
	}
	c.Reset()
	if _, err := c.MemoryDecisions(context.Background()); err != nil {
		t.Errorf("reset leaves decisions failing: %v", err)
	}
}
