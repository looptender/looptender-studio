package fixturecore

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

func importReply(t *testing.T) func(json.RawMessage, error) studio.ChangeReply {
	return func(raw json.RawMessage, err error) studio.ChangeReply {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out studio.ChangeReply
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func importBody(action, name string) json.RawMessage {
	body := map[string]string{"action": action, "project": "example-project", "run": fixtureImportRun}
	if name != "" {
		body["name"] = name
	}
	raw, _ := json.Marshal(body)
	return raw
}

func TestImportAcceptFollowsTheUnreadCode(t *testing.T) {
	ctx := context.Background()
	for code, refuses := range map[string]bool{"": false, "memory_scan_incomplete": true, "byte_limit": false, "file_limit": false} {
		for _, body := range []json.RawMessage{importBody("accept", "rule-changelog.md"), importBody("accept-remaining", "")} {
			c := New(nil)
			ready := importReply(t)(c.PrepareMemoryImport(ctx, "", body, c.form))
			if ready.Preview == nil {
				t.Fatalf("%s: no review with a full read", body)
			}
			if !c.SetMemoryImportsUnread(code) {
				t.Fatalf("%q was not accepted", code)
			}
			prepared := importReply(t)(c.PrepareMemoryImport(ctx, "", body, c.form))
			confirmed := importReply(t)(c.ConfirmMemoryImport(ctx, "", body, ready.Preview.Form))
			if refuses {
				if prepared.Result == nil || prepared.Result.Outcome != "refused" || prepared.Result.Text != importMemoryUnread {
					t.Errorf("%q: prepare %s answered %+v", code, body, prepared)
				}
				if confirmed.Result.Outcome != "refused" || confirmed.Result.Text != importMemoryUnread {
					t.Errorf("%q: confirm %s answered %+v", code, body, confirmed.Result)
				}
				if c.imports[1].State != "to_review" {
					t.Errorf("%q: a refused accept changed the proposal to %s", code, c.imports[1].State)
				}
				continue
			}
			if prepared.Preview == nil || confirmed.Result.Outcome != "done" {
				t.Fatalf("%q: %s was not accepted", code, body)
			}
			last := prepared.Preview.Lines[len(prepared.Preview.Lines)-1][0].T
			if code != "" && !strings.Contains(last, "("+code+")") {
				t.Errorf("%q: the review does not say so: %q", code, last)
			}
		}
	}
}

func TestImportRejectWorksWithUnreadMemory(t *testing.T) {
	ctx := context.Background()
	c := New(nil)
	c.SetMemoryImportsUnread("memory_scan_incomplete")
	body := importBody("reject", "rule-changelog.md")
	prepared := importReply(t)(c.PrepareMemoryImport(ctx, "", body, c.form))
	if prepared.Preview == nil {
		t.Fatalf("reject was refused: %+v", prepared.Result)
	}
	if done := importReply(t)(c.ConfirmMemoryImport(ctx, "", body, prepared.Preview.Form)); done.Result.Outcome != "done" {
		t.Errorf("reject answered %+v", done.Result)
	}
}

func TestImportUnreadKnowsOnlyTheCodesOfTheCore(t *testing.T) {
	c := New(nil)
	if c.SetMemoryImportsUnread("unsupported_schema") {
		t.Error("a code the import read does not send was accepted")
	}
}
