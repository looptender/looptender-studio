package studio_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

type skillsReadRecorder struct {
	*fixturecore.Core
	reads []bool
}

func (c *skillsReadRecorder) Skills(ctx context.Context, identifiers bool) (json.RawMessage, error) {
	c.reads = append(c.reads, identifiers)
	return c.Core.Skills(ctx, identifiers)
}

func TestSkillsPageReadsInventoryWithoutIdentifiers(t *testing.T) {
	for _, path := range []string{"/skills", "/skills?identifiers=1"} {
		core := &skillsReadRecorder{Core: fixturecore.New(nil)}
		rec := get(t, studio.New(core), path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", path, rec.Code)
		}
		if len(core.reads) == 0 {
			t.Fatalf("GET %s did not read the inventory", path)
		}
		for _, identifiers := range core.reads {
			if identifiers {
				t.Errorf("GET %s requested skill identifiers", path)
			}
		}
	}
}
