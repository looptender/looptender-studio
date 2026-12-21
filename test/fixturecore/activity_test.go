package fixturecore

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDeviceActivityFixture(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 1, 0, 0, 0, time.FixedZone("east", 2*60*60)) })
	c.SetChanges("off")
	c.SetPerson(false)
	api := c.API()
	request := func(method, path, site string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s (%s): got %d %v, want %d and no-store", method, path, site, w.Code, w.Header(), want)
		}
		return w.Body.Bytes()
	}
	read := func() map[string]any {
		t.Helper()
		raw := request("GET", "/activity", "same-origin", 200)
		if len(raw) > 512 {
			t.Fatalf("activity response is %d bytes", len(raw))
		}
		var doc map[string]any
		if err := json.Unmarshal(valid(t, "deviceActivity")(raw, nil), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	doc := read()
	if doc["from"] != "2030-02-25T00:00:00Z" || doc["readAt"] != "2030-03-03T23:00:00Z" {
		t.Fatalf("unexpected UTC interval: %v", doc)
	}
	if doc["registered"] != float64(len(c.loops)) || doc["counted"] != doc["registered"] || doc["counts"] == nil {
		t.Fatalf("unexpected coverage: %v", doc)
	}
	request("GET", "/activity?identifiers=1", "same-origin", 400)
	request("HEAD", "/activity", "same-origin", 405)
	request("POST", "/activity", "same-origin", 405)
	request("GET", "/activity", "cross-site", 403)
	c.Empty()
	empty := read()
	if _, ok := empty["counts"]; ok || empty["registered"] != 0.0 || empty["counted"] != 0.0 {
		t.Fatalf("unexpected empty inventory: %v", empty)
	}
	c.SetChanges("remote")
	request("GET", "/activity", "same-origin", 404)
}
