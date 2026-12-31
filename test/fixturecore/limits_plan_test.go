package fixturecore

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLimitsPlanMatchesTheContract(t *testing.T) {
	c := New(func() time.Time { return time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC) })
	for value, want := range map[string]int{"": 6, "ready": 3, "long": 7, "many": 11, "partial": 6, "empty": 0, "headless": 6, "watched": 7} {
		if !c.SetLimitsPlan(value) {
			t.Fatalf("%q refused", value)
		}
		var doc struct{ Loops []json.RawMessage }
		if err := json.Unmarshal(valid(t, "limitsPlan")(c.limitsPlanDoc(true)), &doc); err != nil || len(doc.Loops) != want {
			t.Fatalf("%q: %d loops, want %d, %v", value, len(doc.Loops), want, err)
		}
	}
	c.SetLimitsPlan("headless")
	raw, _ := c.limitsPlanDoc(true)
	for _, word := range []string{"BB", "same_conversation", "same conversation"} {
		if strings.Contains(string(raw), word) {
			t.Fatalf("the headless world mentions %q", word)
		}
	}
	for _, value := range []string{"older", "failed"} {
		c.SetLimitsPlan(value)
		if _, err := c.limitsPlanDoc(true); err == nil {
			t.Fatalf("%q answered", value)
		}
	}
	if c.SetLimitsPlan("other") {
		t.Fatal("an unknown value was accepted")
	}
}
