package main

import (
	"testing"
)

func TestCheckFindsCommentsAndAllowsDirectives(t *testing.T) {
	cases := []struct {
		name, path, src string
		want            []int
	}{
		{"go directive allowed", "a.go", "package a\n\n//go:embed x\nvar x string\n", nil},
		{"go build tag allowed", "a.go", "//go:build linux\n\npackage a\n", nil},
		{"go line comment", "a.go", "package a\n\n// Doc says hi.\nfunc A() {}\n", []int{3}},
		{"go block comment", "a.go", "package a\n\n/* note */\nvar b = 1\n", []int{3}},
		{"go spaced directive is a comment", "a.go", "package a\n\n// go:embed x\n", []int{3}},
		{"go comment marker inside a string", "a.go", "package a\n\nvar u = \"http://example.com/*x*/\"\n", nil},
		{"js line comment", "a.js", "const a = 1;\n// why\n", []int{2}},
		{"js quote in regex before url", "a.js", "const row = [key, /device's PATH/i, \"device's folder\"];\nconst url = \"http://example.com\";\n// why\n", []int{3}},
		{"js regex escapes and character class", "a.js", "const re = /a\\/[/']/; /* why */\n", []int{1}},
		{"js division before comment", "a.js", "const n = total / count /* why */;\n", []int{1}},
		{"js comment before expression", "a.js", "const n = // why\n  1;\n", []int{1}},
		{"js trailing comment", "a.mjs", "const a = 1; /* why */\n", []int{1}},
		{"js url in string", "a.js", "const u = \"http://example.com\";\nconst t = `a // b`;\nconst s = '/* x */';\n", nil},
		{"css comment", "a.css", "a {\n  color: red;\n}\n/* tokens */\n", []int{4}},
		{"css url string", "a.css", "a { background: url(\"http://example.com/x\"); }\n", nil},
		{"html comment", "a.html", "<p>\n<!-- hi -->\n</p>\n", []int{2}},
		{"template comment", "a.html", "{{define \"x\"}}\n{{/* hi */}}\n{{end}}\n", []int{2}},
		{"yaml comment", "a.yml", "on: push\n# why\njobs: {}\n", []int{2}},
		{"yaml trailing comment", "a.yml", "name: ci # why\n", []int{1}},
		{"yaml hash inside quotes", "a.yml", "run: echo \"#1 lane\"\nkey: a#b\n", nil},
		{"shebang allowed", "a.sh", "#!/bin/sh\necho hi\n", nil},
		{"gitignore comment", ".gitignore", "# build\n/bin/\n", []int{1}},
		{"markdown ignored", "a.md", "<!-- fine in docs -->\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Check(tc.path, []byte(tc.src))
			var lines []int
			for _, f := range got {
				lines = append(lines, f.Line)
			}
			if len(lines) != len(tc.want) {
				t.Fatalf("lines %v, want %v (%v)", lines, tc.want, got)
			}
			for i := range lines {
				if lines[i] != tc.want[i] {
					t.Fatalf("lines %v, want %v", lines, tc.want)
				}
			}
		})
	}
}

func TestRepositoryHasNoComments(t *testing.T) {
	findings, err := CheckTree("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		t.Error(f)
	}
}
