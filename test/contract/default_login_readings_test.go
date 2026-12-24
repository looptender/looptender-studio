package contract

import "testing"

func TestAnAccountMaySayTheDefaultLoginReadingsDisagree(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	account := func(field string) []byte {
		return []byte(`{"id":"acct-1","label":"claude-a","provider":"claude-code","providerName":"Claude Code","state":"reported","windows":[],"loops":[],"canReauth":false,"defaultLogin":true` + field + `}`)
	}
	for _, ok := range []string{
		``,
		`,"defaultLoginReadingsDisagree":true`,
		`,"defaultLoginReadingsDisagree":false`,
	} {
		if err := s.Validate("account", account(ok)); err != nil {
			t.Errorf("refused %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`,"defaultLoginReadingsDisagree":"true"`,
		`,"defaultLoginReadingsDisagree":null`,
		`,"defaultLoginReadingsDisagree":1`,
	} {
		if err := s.Validate("account", account(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
