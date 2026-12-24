package studio_test

import (
	"html"
	"net/http"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestPagesCarryNoticeIDsAndNeverTheirText(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	paths := []string{"/", "/work", "/accounts", "/routes", "/memory", "/skills", "/schedules", "/settings", "/board?view=overview", "/board?view=settings"}
	for _, path := range paths {
		if strings.Contains(get(t, h, path).Body.String(), "data-notices") {
			t.Errorf("%s says an older core sends notices", path)
		}
	}
	core.SetNotices("none", true)
	if body := get(t, h, "/").Body.String(); !strings.Contains(body, `data-notices="[]" data-notices-complete="true"`) {
		t.Error("an empty list must be told apart from an older core")
	}
	core.SetNotices("asked,hold", false)
	for _, path := range paths {
		rec := get(t, h, path)
		body := html.UnescapeString(rec.Body.String())
		if rec.Code != http.StatusOK || !strings.Contains(body, `data-notices="["needs_you.k-api.`) || !strings.Contains(body, `data-notices-complete="false"`) {
			t.Errorf("%s lacks the notice ids", path)
		}
		for _, text := range []string{"Example API is asking you a question", "Example Docs was held", "loops are asking you a question", "is no longer held"} {
			if strings.Contains(body, text) {
				t.Errorf("%s carries %q", path, text)
			}
		}
	}
}
