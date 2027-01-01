package main

import (
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Finding struct {
	File string
	Line int
	Text string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d: comment not allowed: %s", f.File, f.Line, f.Text)
}

var skipDirs = map[string]bool{
	".git":              true,
	"node_modules":      true,
	"test-results":      true,
	"playwright-report": true,
	"blob-report":       true,
}

func main() {
	roots := os.Args[1:]
	if len(roots) == 0 {
		roots = []string{"."}
	}
	findings, err := CheckTree(roots...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "commentcheck:", err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "commentcheck: %d comment(s) found; explain in docs/ or the pull request instead\n", len(findings))
		os.Exit(1)
	}
}

func CheckTree(roots ...string) ([]Finding, error) {
	var findings []Finding
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != root && skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if language(path) == "" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			findings = append(findings, Check(path, src)...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		return findings[i].Line < findings[j].Line
	})
	return findings, nil
}

func language(path string) string {
	base := filepath.Base(path)
	if base == ".gitignore" {
		return "hash"
	}
	switch filepath.Ext(path) {
	case ".go":
		return "go"
	case ".js", ".mjs", ".cjs", ".ts", ".mts":
		return "js"
	case ".css":
		return "css"
	case ".html", ".tmpl":
		return "html"
	case ".yml", ".yaml", ".sh":
		return "hash"
	}
	return ""
}

func Check(path string, src []byte) []Finding {
	var found []Finding
	add := func(line int, text string) {
		text = strings.TrimSpace(text)
		if len(text) > 60 {
			text = text[:60] + "…"
		}
		found = append(found, Finding{File: path, Line: line, Text: text})
	}
	switch language(path) {
	case "go":
		checkGo(src, add)
	case "js":
		checkC(src, true, add)
	case "css":
		checkC(src, false, add)
	case "html":
		checkHTML(src, add)
	case "hash":
		checkHash(src, add)
	}
	return found
}

func checkGo(src []byte, add func(int, string)) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return
		}
		if tok == token.COMMENT && !strings.HasPrefix(lit, "//go:") {
			add(fset.Position(pos).Line, lit)
		}
	}
}

func checkC(src []byte, lineComments bool, add func(int, string)) {
	line := 1
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\n':
			line++
		case c == '"' || c == '\'' || (c == '`' && lineComments):
			for i++; i < len(src) && src[i] != c; i++ {
				if src[i] == '\\' {
					i++
				} else if src[i] == '\n' {
					line++
				}
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			start, startLine := i, line
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				end = len(src) - i - 2
			}
			i += end + 3
			line += bytes.Count(src[start:min(i, len(src))], []byte("\n"))
			add(startLine, string(src[start:min(i, len(src))]))
		case lineComments && c == '/' && i+1 < len(src) && src[i+1] == '/':
			end := bytes.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src) - i
			}
			add(line, string(src[i:i+end]))
			i += end - 1
		case lineComments && c == '/':
			i = jsRegexEnd(src, i)
		}
	}
}

func jsRegexEnd(src []byte, start int) int {
	before := bytes.TrimRight(src[:start], " \t\r\n")
	if len(before) > 0 && !strings.ContainsRune("([{:;,=?&|^~%", rune(before[len(before)-1])) {
		return start
	}
	inClass := false
	for i := start + 1; i < len(src); i++ {
		switch src[i] {
		case '\r', '\n':
			return start
		case '\\':
			i++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				return i
			}
		}
	}
	return start
}

func checkHTML(src []byte, add func(int, string)) {
	for _, marker := range []string{"<!--", "{{/*", "{{- /*"} {
		rest := src
		offset := 0
		for {
			at := bytes.Index(rest, []byte(marker))
			if at < 0 {
				break
			}
			abs := offset + at
			end := min(abs+60, len(src))
			add(bytes.Count(src[:abs], []byte("\n"))+1, string(src[abs:end]))
			offset = abs + len(marker)
			rest = src[offset:]
		}
	}
}

func checkHash(src []byte, add func(int, string)) {
	for n, text := range strings.Split(string(src), "\n") {
		if n == 0 && strings.HasPrefix(text, "#!") {
			continue
		}
		if at := hashComment(text); at >= 0 {
			add(n+1, text[at:])
		}
	}
}

func hashComment(text string) int {
	var quote rune
	for i, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '#' && (i == 0 || text[i-1] == ' ' || text[i-1] == '\t'):
			return i
		}
	}
	return -1
}
