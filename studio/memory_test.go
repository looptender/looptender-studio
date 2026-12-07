package studio

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestQueryIsCutOnARuneBoundary(t *testing.T) {
	long := strings.Repeat("é", 150)
	q := parseMemoryQuery(url.Values{"q": {long}}).q
	if !utf8.ValidString(q) || len(q) > maxQuery || len(q) != 200 {
		t.Errorf("query of %d bytes, valid %v; want 200 valid bytes", len(q), utf8.ValidString(q))
	}
	q = parseMemoryQuery(url.Values{"q": {"a" + long}}).q
	if !utf8.ValidString(q) || len(q) != 199 {
		t.Errorf("query of %d bytes, valid %v; want 199 valid bytes", len(q), utf8.ValidString(q))
	}
	if q := parseMemoryQuery(url.Values{"q": {"route\xff order"}}).q; q != "route order" {
		t.Errorf("query %q, want invalid bytes dropped", q)
	}
}

func TestRecordIDMustMatchItsGrammar(t *testing.T) {
	for id, want := range map[string]string{
		"route-order-example-batch": "route-order-example-batch",
		"../secret":                 "",
		"a/b":                       "",
		".hidden":                   "",
		strings.Repeat("a", 129):    "",
	} {
		if got := parseMemoryQuery(url.Values{"record": {id}}).record; got != want {
			t.Errorf("record %q parsed as %q, want %q", id, got, want)
		}
	}
}
