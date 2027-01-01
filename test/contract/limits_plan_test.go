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

func TestLimitsPlanProviderLanes(t *testing.T) {
	s, err := LoadLimitsPlan()
	if err != nil {
		t.Fatal(err)
	}
	for _, lanes := range []string{
		`{"what":"new-provider","follow":false,"ownModel":false,"text":"Future lanes continue on Codex.","rows":[{"label":"Account","value":"example"}]}`,
		`{"what":"stay","follow":false,"ownModel":false,"text":"Future lanes continue on Codex.","rows":[{"label":"Account","value":"example"}],"notice":"Off because errors.failover_on omits rate_limit."}`,
	} {
		if err := s.Validate("stepLanes", []byte(lanes)); err != nil {
			t.Error(err)
		}
	}
	missingValue := `{"what":"new-provider","follow":false,"ownModel":false,"text":"Future lanes continue on Codex.","rows":[{"label":"Account"}]}`
	if err := s.Validate("stepLanes", []byte(missingValue)); err == nil {
		t.Fatal("accepted a lane review row without a value")
	}
}
