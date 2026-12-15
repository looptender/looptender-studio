package studio

import (
	"testing"
	"time"
)

func loginLines(items ...Account) []LoginLineView {
	part := AccountsPart{Complete: true, Items: items}
	byID := map[string]Account{}
	for _, a := range items {
		byID[a.ID] = a
	}
	groups := buildGroups(part)
	var out []LoginLineView
	for i := range groups {
		buildLoginLines(&groups[i], byID, testNow)
		out = append(out, groups[i].LoginLines...)
	}
	return out
}

func claude(id, label string) Account {
	return Account{ID: id, Label: label, Provider: "claude-code", ProviderName: "Claude Code", State: "reported"}
}

func checkedAgo(a Account, d time.Duration, state string, same ...string) Account {
	a.Login = &AccountLogin{State: state, CheckedAt: testNow.Add(-d), SameAs: same}
	return a
}

func TestTheDefaultLoginLineSaysItWasNeverCheckedAndOffersOneCheck(t *testing.T) {
	a := claude("a1", "Claude 1")
	a.DefaultLogin = true
	lines := loginLines(a)
	if len(lines) != 1 {
		t.Fatalf("%+v", lines)
	}
	l := lines[0]
	if l.Text != "Not confirmed which account the default login is. It was never checked." || l.Check != "a1" || l.Label != "Check sign-in" {
		t.Fatalf("%+v", l)
	}
}

func TestTheAccountInUseSaysHowLongAgoItsLoginWasChecked(t *testing.T) {
	a := checkedAgo(claude("a1", "Claude 1"), 72*time.Hour, "checked")
	a.Use = "in_use"
	lines := loginLines(a)
	if len(lines) != 1 || lines[0].Text != "Not confirmed which login Claude 1 uses. It was last checked 3d ago." || lines[0].Check != "a1" {
		t.Fatalf("%+v", lines)
	}
}

func TestARecentCheckShowsItsResultInPlaceWithoutAButton(t *testing.T) {
	for _, x := range []struct {
		ago   time.Duration
		state string
		same  []string
		want  string
	}{
		{10 * time.Second, "checked", nil, "Checked Claude 1 just now: no other entry has this login."},
		{4 * time.Minute, "same_as", []string{"Claude 2"}, "Checked Claude 1 4m ago: same login as Claude 2."},
	} {
		a := checkedAgo(claude("a1", "Claude 1"), x.ago, x.state, x.same...)
		a.DefaultLogin = true
		lines := loginLines(a)
		if len(lines) != 1 || lines[0].Text != x.want || lines[0].Check != "" {
			t.Errorf("%+v", lines)
		}
	}
}

func TestACheckFromEarlierTodayNeedsNoLine(t *testing.T) {
	a := checkedAgo(claude("a1", "Claude 1"), 3*time.Hour, "checked")
	a.Use = "in_use"
	if lines := loginLines(a); len(lines) != 0 {
		t.Fatalf("%+v", lines)
	}
}

func TestTwoUncheckedEntriesMayShareOneLoginAndThePageDoesNotGuess(t *testing.T) {
	lines := loginLines(claude("a1", "Claude 1"), claude("a2", "Claude 2"), checkedAgo(claude("a3", "Claude 3"), time.Hour, "checked"))
	if len(lines) != 1 {
		t.Fatalf("%+v", lines)
	}
	if l := lines[0]; l.Text != "2 entries not checked: they may share one login and one allowance." || l.Check != "a1,a2" || l.Label != "Check all" {
		t.Fatalf("%+v", l)
	}
	if lines := loginLines(claude("a1", "Claude 1"), Account{ID: "c1", Label: "Codex 1", Provider: "codex", ProviderName: "Codex"}); len(lines) != 0 {
		t.Fatalf("entries of different providers were counted together: %+v", lines)
	}
	codex := Account{ID: "c1", Label: "Codex 1", Provider: "codex", ProviderName: "Codex", Use: "in_use"}
	codex2 := Account{ID: "c2", Label: "Codex 2", Provider: "codex", ProviderName: "Codex"}
	if lines := loginLines(codex, codex2); len(lines) != 0 {
		t.Fatalf("a provider whose check records no login got lines it could never clear: %+v", lines)
	}
}

func TestTheRowSaysWhichLoginItHasAndThatItsUsageIsShared(t *testing.T) {
	changedFrom := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for _, x := range []struct {
		login  AccountLogin
		text   string
		shared string
	}{
		{AccountLogin{State: "checked", CheckedAt: testNow.Add(-2 * time.Hour)}, "Login checked 2h ago · no other entry has this login", ""},
		{AccountLogin{State: "same_as", SameAs: []string{"Claude 2"}, CheckedAt: testNow.Add(-2 * time.Hour)}, "Same login as Claude 2 · checked 2h ago", "usage shared with Claude 2"},
		{AccountLogin{State: "changed", ChangedFrom: &changedFrom, CheckedAt: testNow.Add(-2 * time.Hour)}, "A different login than when checked on " + changedFrom.Local().Format("Jan 2") + " · checked 2h ago", ""},
	} {
		a := claude("a1", "Claude 1")
		login := x.login
		a.Login = &login
		v := buildAccount(a, testNow, &noteSet{})
		if v.Login != x.text || v.Shared != x.shared || v.LoginState != x.login.State {
			t.Errorf("%q %q %q", v.Login, v.Shared, v.LoginState)
		}
	}
	fresh := checkedAgo(claude("a1", "Claude 1"), 20*time.Second, "same_as", "Claude 2")
	if v := buildAccount(fresh, testNow, &noteSet{}); v.Login != "Same login as Claude 2 · checked just now" {
		t.Errorf("%q", v.Login)
	}
	if v := buildAccount(claude("a1", "Claude 1"), testNow, &noteSet{}); v.Login != "" || v.Shared != "" {
		t.Errorf("an unchecked entry claimed a login: %+v", v)
	}
}

func TestAFailedOrInconclusiveCheckIsShownFromTheCoreForTenMinutes(t *testing.T) {
	a := claude("a1", "Claude 1")
	a.DefaultLogin = true
	a.SignInCheck = &SignInCheck{Outcome: "failed", Text: "the provider reports no login for this entry. Nothing was recorded.", At: testNow.Add(-2 * time.Minute)}
	lines := loginLines(a)
	if len(lines) != 1 || lines[0].Text != "Not confirmed which account the default login is. It was never checked." || lines[0].Result != "Checked Claude 1 2m ago: the provider reports no login for this entry. Nothing was recorded." || lines[0].Check != "a1" {
		t.Fatalf("%+v", lines)
	}
	b := checkedAgo(claude("a1", "Claude 1"), 3*time.Hour, "checked")
	b.Use = "in_use"
	b.SignInCheck = &SignInCheck{Outcome: "uncertain", Text: "the provider did not say whether this entry is signed in. Nothing was recorded.", At: testNow.Add(-30 * time.Second)}
	lines = loginLines(b)
	if len(lines) != 1 || lines[0].Text != "Not confirmed which login Claude 1 uses. Its login was last recorded 3h ago." || lines[0].Result != "Checked Claude 1 just now: the provider did not say whether this entry is signed in. Nothing was recorded." {
		t.Fatalf("a check that recorded nothing after an earlier success was hidden: %+v", lines)
	}
	b.SignInCheck.At = testNow.Add(-11 * time.Minute)
	if lines := loginLines(b); len(lines) != 0 {
		t.Fatalf("an old inconclusive check is still shown: %+v", lines)
	}
	c, d := claude("c1", "Claude 3"), claude("d1", "Claude 4")
	c.SignInCheck = &SignInCheck{Outcome: "failed", Text: "the provider reports no login for this entry. Nothing was recorded.", At: testNow.Add(-time.Minute)}
	lines = loginLines(c, d)
	if len(lines) != 2 || lines[0].Key != "check-c1" || lines[0].Text != "Claude 3: sign-in checked 1m ago." || lines[0].Result != "the provider reports no login for this entry. Nothing was recorded." || lines[0].Check != "c1" || lines[1].Key != "all-claude-code" || lines[1].Result != "" {
		t.Fatalf("Check all did not say what it found: %+v", lines)
	}
	ok := checkedAgo(claude("d1", "Claude 4"), time.Minute, "checked")
	if lines := loginLines(c, ok); len(lines) != 1 || lines[0].Key != "check-c1" {
		t.Fatalf("with fewer than two entries unchecked, the failure lost its line: %+v", lines)
	}
	c.Login = &AccountLogin{State: "checked", CheckedAt: testNow.Add(-3 * time.Hour)}
	if lines := loginLines(c, ok); len(lines) != 1 || lines[0].Key != "check-c1" {
		t.Fatalf("a checked entry's later failure lost its line: %+v", lines)
	}
	c.SignInCheck.At = testNow.Add(-10 * time.Minute)
	if lines := loginLines(c, ok); len(lines) != 0 {
		t.Fatalf("an old failure is still shown: %+v", lines)
	}
}
