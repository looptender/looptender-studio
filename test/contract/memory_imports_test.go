package contract

import (
	"context"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestMemoryImportsMatchTheContract(t *testing.T) {
	s := mustLoad(t)
	raw, err := fixturecore.New(nil).MemoryImports(context.Background(), "example-project")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate("memoryImports", raw); err != nil {
		t.Fatalf("fixture memoryImports refused: %v", err)
	}
	for _, code := range []string{"memory_scan_incomplete", "byte_limit", "file_limit"} {
		c := fixturecore.New(nil)
		c.SetMemoryImportsUnread(code)
		raw, err := c.MemoryImports(context.Background(), "example-project")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"code":"`+code+`"`) {
			t.Errorf("fixture memoryImports does not say %s", code)
		}
		if err := s.Validate("memoryImports", raw); err != nil {
			t.Errorf("%s: fixture memoryImports refused: %v", code, err)
		}
	}
	bare := `{"schemaVersion":2,"readAt":"2030-01-04T09:00:00Z","runs":[],"items":[],"loops":[],"unread":[{"code":"byte_limit"}]}`
	if s.Validate("memoryImports", []byte(bare)) == nil {
		t.Error("an unread entry without its text was accepted")
	}
	for _, ok := range []string{
		`{"action":"accept","project":"example-project","run":"20300104T090000Z","name":"decision-release-window.md"}`,
		`{"action":"request","project":"example-project","loop":"example-api"}`,
	} {
		if err := s.Validate("memoryImportActionRequest", []byte(ok)); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{`{"action":"merge"}`, `{"action":"accept","extra":1}`} {
		if s.Validate("memoryImportActionRequest", []byte(bad)) == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
