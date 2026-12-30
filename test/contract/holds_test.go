package contract

import "testing"

func TestAccountHoldShapes(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	hold := func(fields string) []byte {
		return []byte(`{"provider":"claude-code","providerName":"Claude Code","since":"2030-01-07T12:00:00Z","loops":[]` + fields + `}`)
	}
	for _, ok := range []string{
		`,"scope":"account","account":"acct-1","setBy":"person","can":["clear"]`,
		`,"scope":"provider","can":["clear","narrow"],"severalRefused":true,"narrowBlocked":"example"`,
	} {
		if err := s.Validate("accountHold", hold(ok)); err != nil {
			t.Errorf("refused %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`,"can":["clear"]`,
		`,"scope":"device","can":[]`,
		`,"scope":"account"`,
		`,"scope":"account","can":["move"]`,
		`,"scope":"account","can":[],"message":"example"`,
	} {
		if err := s.Validate("accountHold", hold(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
