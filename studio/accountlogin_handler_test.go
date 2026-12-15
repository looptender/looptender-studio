package studio_test

import (
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestTheAccountsPageOffersOneClickSignInChecksAndSaysWhatTheyDo(t *testing.T) {
	core := fixturecore.New(nil)
	core.AgeLogin("acct-1", -1)
	body := get(t, studio.New(core), "/accounts").Body.String()
	for _, want := range []string{
		`data-login-line="entry-acct-1"`,
		`Not confirmed which login claude-a uses. It was never checked.`,
		`data-account-check="acct-1"`,
		`data-login-line="all-claude-code"`,
		`3 entries not checked: they may share one login and one allowance.`,
		`data-account-check="acct-1,acct-6,acct-7"`,
		`reads the sign-in, changes nothing`,
		`data-login-result role="status"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(between(body, `data-account="claude-a"`, `</th>`), `data-account-login=`) {
		t.Errorf("an unchecked entry claimed a login")
	}
	if !strings.Contains(between(body, `data-account="claude-b"`, `</th>`), `data-account-login="checked"`) {
		t.Errorf("a checked entry did not say so")
	}
}

func between(s, from, to string) string {
	i := strings.Index(s, from)
	if i < 0 {
		return ""
	}
	s = s[i:]
	if j := strings.Index(s, to); j >= 0 {
		return s[:j]
	}
	return s
}
