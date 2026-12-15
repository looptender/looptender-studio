package studio_test

import (
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestFooterShowsTheShortVersionAndSettingsCarriesTheFullBuild(t *testing.T) {
	for _, c := range []struct {
		build  string
		footer string
	}{
		{"v0.5.0+main.0123456789ab", `title="Build v0.5.0&#43;main.0123456789ab">v0.5.0 · preview</span>`},
		{"v0.5.0", `title="Build v0.5.0">v0.5.0</span>`},
	} {
		core := fixturecore.New(nil)
		core.SetBuild(c.build, "")
		h := studio.New(core)
		page := get(t, h, "/").Body.String()
		if !strings.Contains(page, c.footer) {
			t.Errorf("%s: footer lacks %s", c.build, c.footer)
		}
		foot := page[strings.Index(page, `<div class="side-foot">`):]
		foot = foot[:strings.Index(foot, "</nav>")]
		for _, gone := range []string{">live<", "read ", "main.0123456789ab<"} {
			if strings.Contains(foot, gone) {
				t.Errorf("%s: footer still shows %q", c.build, gone)
			}
		}
		if !strings.Contains(foot, `data-live-state data-state="connecting" role="status" aria-live="polite"></span>`) {
			t.Errorf("%s: footer lacks an empty status line", c.build)
		}
		settings := get(t, h, "/settings").Body.String()
		escaped := strings.ReplaceAll(c.build, "+", "&#43;")
		for _, want := range []string{`<code class="about-build" data-about-build>` + escaped + `</code>`, `data-copy-text="` + escaped + `"`} {
			if !strings.Contains(settings, want) {
				t.Errorf("%s: settings lacks %s", c.build, want)
			}
		}
	}
}
