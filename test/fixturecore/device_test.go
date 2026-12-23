package fixturecore

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const exampleDevice = "example-laptop"

func apiRead(t *testing.T, c *Core, path string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	rec := httptest.NewRecorder()
	c.API().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+path, nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status %d", path, rec.Code)
	}
	return rec.Body.String()
}

func TestDeviceNameIsSentOnlyWithIdentifiers(t *testing.T) {
	c := New(nil)
	if err := c.SetAway("back"); err != nil {
		t.Fatal(err)
	}
	reads := []string{"snapshot", "events", "away"}
	for _, path := range reads {
		if strings.Contains(apiRead(t, c, path+"?identifiers=1"), `"device":`) {
			t.Errorf("%s sends a device nobody set", path)
		}
	}
	c.SetDevice(exampleDevice)
	for _, path := range reads {
		if body := apiRead(t, c, path); strings.Contains(body, exampleDevice) {
			t.Errorf("%s names the device without identifiers", path)
		}
		if body := apiRead(t, c, path+"?identifiers=1"); !strings.Contains(body, `"device":"`+exampleDevice+`"`) {
			t.Errorf("%s omits the device with identifiers", path)
		}
	}
	valid(t, "snapshot")(json.RawMessage(apiRead(t, c, "snapshot?identifiers=1")), nil)
	valid(t, "awayDoc")(json.RawMessage(apiRead(t, c, "away?identifiers=1")), nil)
	c.SetChanges("remote")
	if strings.Contains(apiRead(t, c, "snapshot?identifiers=1"), exampleDevice) {
		t.Error("a remote read names the device")
	}
	c.Reset()
	if strings.Contains(apiRead(t, c, "snapshot?identifiers=1"), exampleDevice) {
		t.Error("reset keeps the device")
	}
}
