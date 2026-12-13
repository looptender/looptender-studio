package contract

import (
	"context"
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
