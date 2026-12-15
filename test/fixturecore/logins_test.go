package fixturecore

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAccountCheckRecordsTheLoginAndFindsEntriesThatShareIt(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	check := func(account string) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/accounts/check", strings.NewReader(`{"account":"`+account+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", "form-session-1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	login := func(id string) string {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, a := range c.accounts {
			if a.ID == id {
				if a.Login == nil {
					return ""
				}
				return a.Login.State + " " + strings.Join(a.Login.SameAs, ",")
			}
		}
		return "missing"
	}
	if login("acct-6") != "" || login("acct-1") != "checked " {
		t.Fatalf("seed: %q %q", login("acct-6"), login("acct-1"))
	}
	c.ShareLogin([]string{"acct-6", "acct-7"})
	if code, body := check("acct-6"); code != http.StatusOK || !strings.Contains(body, `"done"`) {
		t.Fatalf("%d %s", code, body)
	}
	if login("acct-6") != "checked " || login("acct-7") != "" {
		t.Fatalf("one check: %q %q", login("acct-6"), login("acct-7"))
	}
	check("acct-7")
	if login("acct-6") != "same_as claude-d" || login("acct-7") != "same_as claude-c" {
		t.Fatalf("both checked: %q %q", login("acct-6"), login("acct-7"))
	}
	c.ShareLogin([]string{"acct-2", "acct-1"})
	check("acct-1")
	if got := login("acct-1"); got != "same_as claude-b" {
		t.Fatalf("acct-1 now answers with claude-b's login: %q", got)
	}
	c.mu.Lock()
	changed := c.accounts[0].Login.ChangedFrom != nil && strings.HasPrefix(c.accounts[0].Login.Text, "A different login than when checked on ")
	c.mu.Unlock()
	if !changed {
		t.Fatal("the change from acct-1's earlier login was not reported")
	}
	c.FailLogin("acct-3", "")
	if code, body := check("acct-3"); code != http.StatusOK || !strings.Contains(body, `"failed"`) || login("acct-3") != "" {
		t.Fatalf("%d %s %q", code, body, login("acct-3"))
	}
	attempt := func(id string) string {
		c.mu.Lock()
		defer c.mu.Unlock()
		snap := c.snapshotLocked()
		for _, a := range snap.Accounts.Items {
			if a.ID == id && a.SignInCheck != nil {
				return a.SignInCheck.Outcome + " " + a.SignInCheck.Text
			}
		}
		return ""
	}
	if got := attempt("acct-3"); got != "failed the provider reports no login for this entry. Nothing was recorded." {
		t.Fatalf("the failed check is not served: %q", got)
	}
	c.clockShift.Add(int64(9 * time.Minute))
	if attempt("acct-3") == "" {
		t.Fatal("the failed check was dropped before ten minutes")
	}
	c.clockShift.Add(int64(2 * time.Minute))
	if got := attempt("acct-3"); got != "" {
		t.Fatalf("the failed check is still served after ten minutes: %q", got)
	}
	if code, _ := check("acct-missing"); code != http.StatusNotFound {
		t.Fatalf("unknown account = %d", code)
	}
	c.SetPerson(false)
	if code, _ := check("acct-1"); code != http.StatusForbidden {
		t.Fatalf("non-person = %d", code)
	}
	c.SetPerson(true)
	c.SetChanges("remote")
	if code, _ := check("acct-1"); code != http.StatusForbidden {
		t.Fatalf("remote = %d", code)
	}
}
