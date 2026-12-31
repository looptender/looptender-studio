package studio_test

import (
	"context"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestTheLoopDetailShowsAnUnknownError(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	const offer = `data-as-limit="q_00000000000000000000000000000001"`
	for value, tc := range map[string]struct{ want, absent []string }{
		"":            {nil, []string{"data-unknown-error", "data-as-limit"}},
		"limit":       {[]string{"Unknown error", "Claude Code · claude-opus-5-5", "HTTP 529", "server error", "100% used in the weekly window, which resets at <time datetime=", "</time>. It looks like a limit.", offer}, nil},
		"unread":      {[]string{"code example_error", "exit 1", "Usage not read (timed out).", offer}, []string{"data-local-time"}},
		"not-offered": {[]string{"Unknown error", "12% used"}, []string{"data-as-limit"}},
	} {
		core := fixturecore.New(nil)
		core.SetUnknownError(value)
		raw, err := core.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("snapshot", raw); err != nil {
			t.Errorf("%q: %v", value, err)
		}
		for _, path := range []string{"/?loop=k-site", "/work?loop=k-site"} {
			body := get(t, studio.New(core), path).Body.String()
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("%q: %s lacks %q", value, path, want)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(body, absent) {
					t.Errorf("%q: %s has %q", value, path, absent)
				}
			}
		}
	}
}
