package contract

import "testing"

func TestAReviewMayCarryWhatEachLoopDoesAtALimit(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	preview := func(rows string) []byte {
		return []byte(`{"action":"add","key":"routes","title":"Add a route to the default route order?","lines":[],"confirm":"Add route","form":"f","expiresAt":"2030-01-01T12:00:00Z"` + rows + `}`)
	}
	for _, ok := range []string{
		``,
		`,"loopsAtLimit":[]`,
		`,"loopsAtLimit":[{"key":"k","loop":"example-loop","atLimit":{"kind":"waits","why":"none_ready","text":"waits for reset · none ready","detail":"d"}}]`,
		`,"loopsAtLimit":[{"key":"k","loop":"example-loop","problem":"configuration_unavailable","text":"t"},{"key":"k2","loop":"example-other","problem":"records_unavailable","text":"t"}]`,
	} {
		if err := s.Validate("preview", preview(ok)); err != nil {
			t.Errorf("refused %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`,"loopsAtLimit":{}`,
		`,"loopsAtLimit":[{"key":"k"}]`,
		`,"loopsAtLimit":[{"key":"k","loop":"example-loop","problem":"other","text":"t"}]`,
		`,"loopsAtLimit":[{"key":"k","loop":"example-loop","routeId":"r"}]`,
		`,"loopsAtLimit":[{"key":"k","loop":"example-loop","atLimit":{"kind":"waits"}}]`,
	} {
		if err := s.Validate("preview", preview(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
