package studio

import "strings"

type AtLimitView struct {
	Kind  string
	Text  string
	Class string
	Note  *Note
}

var atLimitClasses = map[string]string{
	"next":    "good",
	"waits":   "limit",
	"holds":   "attn",
	"held":    "attn",
	"stopped": "muted",
}

func buildAtLimit(a *AtLimit, notes *noteSet) *AtLimitView {
	if a == nil || a.Text == "" {
		return nil
	}
	return &AtLimitView{Kind: a.Kind, Text: a.Text, Class: firstNonEmpty(atLimitClasses[a.Kind], "muted"), Note: notes.note(a.Detail)}
}

func loopsAtLimit(loops []Loop) map[string]Loop {
	out := map[string]Loop{}
	for _, l := range loops {
		if l.AtLimit == nil {
			continue
		}
		out[l.Name] = l
		if l.InternalName != "" {
			out[l.InternalName] = l
		}
	}
	return out
}

func accountLoopsAtLimit(a Account, byName map[string]Loop) string {
	var parts []string
	found := false
	for _, name := range a.Loops {
		if l, ok := byName[name]; ok {
			parts, found = append(parts, l.Name+": "+l.AtLimit.Text), true
		} else {
			parts = append(parts, name)
		}
	}
	if !found {
		return ""
	}
	return "At a limit: " + strings.Join(parts, "; ")
}
