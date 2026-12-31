package contract

import (
	"bytes"
	"os"
	"testing"
)

func TestTheCoresLimitsPlanExampleMatchesItsSchema(t *testing.T) {
	s, err := LoadLimitsPlan()
	if err != nil {
		t.Fatal(err)
	}
	onlySupportedKeywords(t, s)
	example, err := os.ReadFile("../fixturecore/limits-plan.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate("limitsPlan", example); err != nil {
		t.Fatal(err)
	}
	wrong := bytes.Replace(example, []byte(`"outcome": "next"`), []byte(`"outcome": "guessed"`), 1)
	if err := s.Validate("limitsPlan", wrong); err == nil {
		t.Fatal("an unknown outcome was accepted")
	}
}
