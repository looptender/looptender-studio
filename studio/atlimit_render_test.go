package studio_test

import (
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestAtLimitLineRendersOnServerPages(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	routes := get(t, h, "/routes").Body.String()
	for _, want := range []string{
		`<p class="at-limit" data-at-limit="next"><span class="at-limit-label">At a limit</span><span class="chip good">next at 85%: Codex · gpt-5.3-codex · other provider</span><button type="button" class="note" popovertarget="route-at-limit-k-api"`,
		`<p class="at-limit" data-at-limit="held"><span class="at-limit-label">At a limit</span><span class="chip attn">held · no move until resumed</span>`,
	} {
		if !strings.Contains(routes, want) {
			t.Errorf("routes page lacks %q", want)
		}
	}
	detail := get(t, h, "/?loop=k-api").Body.String()
	if !strings.Contains(detail, `<span class="chip good">next at 85%: Codex · gpt-5.3-codex · other provider</span><button type="button" class="note"`) {
		t.Error("loop detail lacks the at-limit line with its note")
	}

	core.EmptyStandardRoutes()
	if body := get(t, h, "/routes").Body.String(); !strings.Contains(body, `<span class="chip limit">waits for reset · no other route</span>`) {
		t.Error("a wait is not shown with the limit chip")
	}

	core.Reset()
	core.UseNewThreadCap()
	if body := get(t, h, "/routes").Body.String(); !strings.Contains(body, `<p class="at-limit" data-at-limit="holds"><span class="at-limit-label">At a limit</span><span class="chip attn">holds for you · new-thread cap used</span>`) {
		t.Error("a hold for a person is not shown with the attention chip")
	}

	core.Reset()
	core.EmptyWrittenStandardRoutes()
	body := get(t, h, "/routes").Body.String()
	for _, want := range []string{`data-routes-standard-chip>Empty</span>`, `No routes yet.`, `Linked to account order · nothing to order yet`} {
		if !strings.Contains(body, want) {
			t.Errorf("a written but empty order lacks %q", want)
		}
	}
}
