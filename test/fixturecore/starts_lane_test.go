package fixturecore

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
)

func startsLaneDoc(t *testing.T, c *Core) studio.RoutesDoc {
	t.Helper()
	var doc studio.RoutesDoc
	if err := json.Unmarshal(valid(t, "routes")(c.Routes(context.Background(), true)), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func startsLaneLoop(t *testing.T, doc studio.RoutesDoc, key string) studio.LoopRoutes {
	t.Helper()
	for _, l := range doc.Loops {
		if l.Key == key {
			return l
		}
	}
	t.Fatalf("no loop %s", key)
	return studio.LoopRoutes{}
}

func TestRoutesStartsLaneAgreesWithCheckpointPrepare(t *testing.T) {
	for name, tc := range map[string]struct {
		headless bool
		provider string
		starts   []string
	}{
		"conversation coordinator":              {starts: []string{"claude-opus-headless", "claude-sonnet-headless"}},
		"headless coordinator":                  {headless: true, starts: []string{"primary", "claude-opus-headless", "claude-sonnet-headless", "codex-headless"}},
		"headless coordinator, Codex lanes":     {headless: true, provider: "codex", starts: []string{"codex-headless"}},
		"headless coordinator, Claude lanes":    {headless: true, provider: "claude-code", starts: []string{"primary", "claude-opus-headless", "claude-sonnet-headless"}},
		"conversation coordinator, Codex lanes": {provider: "codex"},
	} {
		t.Run(name, func(t *testing.T) {
			c := New(nil)
			c.SetHeadlessRoutes()
			if tc.headless && !c.SetHeadlessCoordinator("k-api") {
				t.Fatal("no such loop")
			}
			if !c.SetLaneProvider("k-api", tc.provider) {
				t.Fatal("unknown provider")
			}
			doc := startsLaneDoc(t, c)
			loop := startsLaneLoop(t, doc, "k-api")
			answers := map[string]*bool{loop.First.ID: loop.First.StartsLane}
			for _, r := range loop.Routes {
				answers[r.ID] = r.StartsLane
			}
			shared := map[string]bool{}
			for _, r := range doc.Standard.Routes {
				if _, own := answers[r.ID]; !own {
					answers[r.ID], shared[r.ID] = r.StartsLane, true
				}
			}
			var accepted []string
			for id, starts := range answers {
				if starts == nil {
					t.Errorf("%s: no answer", id)
					continue
				}
				body, _ := json.Marshal(studio.WorkCheckpointPrepareRequest{Route: id, SpawnSuccessor: true})
				_, err := c.PrepareWorkCheckpoint(context.Background(), "", "k-api", "usage-reading", body, "form-session-1")
				if err == nil {
					accepted = append(accepted, id)
				}
				var refusal *Refusal
				otherProvider := errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest && strings.Contains(refusal.Text, "is not this loop's lane provider")
				if *starts != (err == nil) && !(shared[id] && *starts && otherProvider) {
					t.Errorf("%s: startsLane %t, prepare %v", id, *starts, err)
				}
			}
			if len(accepted) != len(tc.starts) {
				t.Fatalf("prepare accepted %v, want %v", accepted, tc.starts)
			}
			for _, id := range tc.starts {
				if !strings.Contains(" "+strings.Join(accepted, " ")+" ", " "+id+" ") {
					t.Errorf("prepare refused %s", id)
				}
			}
		})
	}
}

func TestRoutesOmitStartsLaneWhenItIsUnknown(t *testing.T) {
	c := New(nil)
	for i := range c.loopRoutes["k-docs"].ownRoutes {
		if rt := &c.loopRoutes["k-docs"].ownRoutes[i]; rt.id == "codex-high-a" {
			rt.disabled = true
		}
	}
	for _, r := range startsLaneLoop(t, startsLaneDoc(t, c), "k-docs").Routes {
		if known := r.StartsLane != nil; known != (r.ID != "codex-high-a") {
			t.Errorf("%s: answered %t", r.ID, known)
		}
	}

	if c.SetStartsLane("unknown") || c.SetLaneProvider("k-api", "unknown") || c.SetLaneProvider("missing", "codex") || c.SetHeadlessCoordinator("missing") {
		t.Fatal("an unknown setting was accepted")
	}
	if !c.SetStartsLane("older") {
		t.Fatal("older refused")
	}
	raw, err := c.Routes(context.Background(), true)
	if err != nil || strings.Contains(string(raw), "startsLane") {
		t.Fatalf("an older core sent startsLane: %v %s", err, raw)
	}
}

func TestStartsLaneIsABooleanInTheContract(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := New(nil).Routes(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, place := range []string{"standard", "first", "routes"} {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		loop := doc["loops"].([]any)[0].(map[string]any)
		row := map[string]any{}
		switch place {
		case "standard":
			row = doc["standard"].(map[string]any)["routes"].([]any)[0].(map[string]any)
		case "first":
			row = loop["first"].(map[string]any)
		case "routes":
			row = loop["routes"].([]any)[0].(map[string]any)
		}
		row["startsLane"] = "yes"
		changed, _ := json.Marshal(doc)
		if schema.Validate("routes", changed) == nil {
			t.Errorf("%s: a startsLane that is not a boolean was accepted", place)
		}
	}
}

func TestCheckpointConfirmAsksForAReviewWhenLaneSettingsChanged(t *testing.T) {
	c := New(nil)
	c.SetHeadlessRoutes()
	var reply studio.WorkCheckpointReply
	raw, err := c.PrepareWorkCheckpoint(context.Background(), "", "k-api", "usage-reading", json.RawMessage(`{"route":"claude-sonnet-headless","spawnSuccessor":true}`), "form-session-1")
	if err := json.Unmarshal(valid(t, "workCheckpointReply")(raw, err), &reply); err != nil {
		t.Fatal(err)
	}
	c.SetLaneProvider("k-api", "codex")
	raw, err = c.ConfirmWorkCheckpoint(context.Background(), "", "k-api", "usage-reading", json.RawMessage(`{"form":"`+reply.Form+`"}`), "form-session-1")
	if err := json.Unmarshal(valid(t, "workCheckpointReply")(raw, err), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Result == nil || reply.Result.Outcome != "review_again" || reply.Result.SuccessorLane != nil {
		t.Fatalf("confirm: %+v", reply.Result)
	}
}
