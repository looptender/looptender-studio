package fixturecore

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

func sentNotices(t *testing.T, c *Core) []studio.Notice {
	t.Helper()
	var snap studio.Snapshot
	if err := json.Unmarshal([]byte(apiRead(t, c, "snapshot")), &snap); err != nil {
		t.Fatal(err)
	}
	return snap.Notices
}

func TestNoticesNameLoopsOnlyWithIdentifiers(t *testing.T) {
	c := New(nil)
	for _, path := range []string{"snapshot", "events"} {
		if strings.Contains(apiRead(t, c, path+"?identifiers=1"), `"groupText":`) || sentNotices(t, c) != nil {
			t.Errorf("%s sends notices nobody set", path)
		}
	}
	if !c.SetNotices("none", true) || sentNotices(t, c) == nil {
		t.Error("no notices must be an empty list")
	}
	if c.SetNotices("unknown", true) {
		t.Error("an unknown notice is accepted")
	}
	if !c.SetNotices("asked,hold,host", true) {
		t.Fatal("known notices refused")
	}
	for _, path := range []string{"snapshot", "events"} {
		if body := apiRead(t, c, path); strings.Contains(body, "Example Docs was held") || !strings.Contains(body, "A loop was held.") || !strings.Contains(body, "A loop is no longer held.") {
			t.Errorf("%s names a loop without identifiers", path)
		}
		if body := apiRead(t, c, path+"?identifiers=1"); !strings.Contains(body, "Example Docs was held.") {
			t.Errorf("%s omits the name with identifiers", path)
		}
	}
	valid(t, "snapshot")(json.RawMessage(apiRead(t, c, "snapshot")), nil)
	valid(t, "snapshot")(json.RawMessage(apiRead(t, c, "snapshot?identifiers=1")), nil)
	c.SetChanges("remote")
	if strings.Contains(apiRead(t, c, "snapshot?identifiers=1"), "Example Docs was held") {
		t.Error("a remote read names a loop")
	}
	c.Reset()
	if sentNotices(t, c) != nil {
		t.Error("reset keeps the notices")
	}
}
