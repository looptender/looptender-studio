package studio_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const fixtureDevice = "example-laptop.example.com"

var localDialogs = regexp.MustCompile(`(?s)<dialog.*?</dialog>`)

func TestServedPagesNeverCarryTheDeviceName(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetDevice(fixtureDevice)
	if err := core.SetAway("back"); err != nil {
		t.Fatal(err)
	}
	raw, err := core.Snapshot(context.Background())
	if err != nil || !strings.Contains(string(raw), fixtureDevice) {
		t.Fatalf("the core must send the name to Studio for this test: %v", err)
	}
	h := studio.New(core)
	for _, path := range []string{"/", "/work", "/accounts", "/routes", "/memory", "/skills", "/schedules", "/settings", "/?loop=k-api", "/work?loop=k-api", "/board?view=overview", "/board?view=work", "/loops", "/?identifiers=1"} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s status %d", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), fixtureDevice) {
			t.Errorf("%s carries the device name", path)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events?view=overview", nil).WithContext(ctx))
	if body := rec.Body.String(); !strings.Contains(body, "event: board") || strings.Contains(body, fixtureDevice) {
		t.Error("the live board is missing or carries the device name")
	}
}

func TestSharedPageTextNamesTheComputerRunningLooptender(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetChanges("remote")
	core.SetHostLevel("warning")
	core.EmptySchedules()
	h := studio.New(core)
	for path, want := range map[string]string{
		"/routes":    "for every loop on the computer running Looptender.",
		"/schedules": "No owned schedules configured on the computer running Looptender.",
		"/memory":    "Memory is read on the computer running Looptender only",
		"/settings":  "The computer running Looptender is busy",
	} {
		body := localDialogs.ReplaceAllString(get(t, h, path).Body.String(), "")
		if !strings.Contains(body, want) {
			t.Errorf("%s lacks %q", path, want)
		}
		for _, bad := range []string{"this device", "this computer", "This device", "This computer"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s says %q", path, bad)
			}
		}
	}
}
