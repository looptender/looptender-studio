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

func routeOrderLoops(a AccountsPart, notes *noteSet) (string, *Note) {
	if a.RouteOrderLoops == nil {
		return "", nil
	}
	n := *a.RouteOrderLoops
	if n == 0 {
		return "no loop follows it", notes.note("No loop follows the default route order, so linking changes no loop's routes. A loop follows it with Follow default order… on its page.")
	}
	return followCount(n), notes.note("Loops that follow the default route order use it at their next check. Other loops keep their own list or have none. Counts live loops; archived and inactive loops are left out.")
}

func switchingCovers(a AccountsPart, notes *noteSet) (string, *Note) {
	sw := a.Switching
	if sw == nil || sw.ProviderName == "" {
		return "", nil
	}
	covers := sw.ProviderName + " only"
	if sw.Accounts != nil {
		covers += " · " + plural(*sw.Accounts, "account")
	}
	var others []string
	seen := map[string]bool{sw.Provider: true, sw.ProviderName: true}
	for _, it := range a.Items {
		name := firstNonEmpty(it.ProviderName, it.Provider)
		if it.Provider == "" || seen[it.Provider] || seen[name] {
			continue
		}
		seen[it.Provider], seen[name] = true, true
		others = append(others, name)
	}
	text := "Moves a " + sw.ProviderName + " session between " + sw.ProviderName + " accounts only, never to another provider."
	if len(others) > 0 {
		text += " Not covered: " + strings.Join(others, ", ") + "."
	}
	return covers, notes.note(text)
}

func followCount(n int) string {
	if n == 1 {
		return "1 loop follows it"
	}
	return plural(n, "loop") + " follow it"
}
