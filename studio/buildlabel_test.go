package studio

import "testing"

func TestShortBuildShowsTheVersionAndMarksAnythingThatIsNotARelease(t *testing.T) {
	for _, c := range []struct {
		full    string
		short   string
		preview bool
	}{
		{"", "", false},
		{"v0.5.0", "v0.5.0", false},
		{"0.5.0", "v0.5.0", false},
		{"v0.5.0+main.3a9b7712a7ee", "v0.5.0", true},
		{"v0.5.0-rc.1", "v0.5.0-rc.1", true},
		{"v0.5.0-rc.1+main.3a9b7712a7ee.dirty", "v0.5.0-rc.1", true},
		{"v0.5.0-fixture", "v0.5.0-fixture", true},
		{"devel", "development build", true},
		{"3a9b7712a7ee", "development build", true},
	} {
		short, preview := shortBuild(c.full)
		if short != c.short || preview != c.preview {
			t.Errorf("shortBuild(%q) = %q, %v; want %q, %v", c.full, short, preview, c.short, c.preview)
		}
	}
}
