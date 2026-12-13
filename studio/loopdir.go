package studio

import (
	"sort"
	"strings"
	"time"
)

type LoopChoice struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Name    string   `json:"name,omitempty"`
	Detail  string   `json:"detail,omitempty"`
	Group   string   `json:"group"`
	Retired bool     `json:"retired,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	AtLimit *AtLimit `json:"atLimit,omitempty"`
}

type LoopDirectory struct {
	Loops   []LoopChoice `json:"loops"`
	Retired int          `json:"retired"`
}

const otherLoops = "Other loops"

var retiredStates = map[string]bool{"off": true, "stopped": true, "finished": true, "archived": true}

func loopRetired(l Loop) (bool, string) {
	switch {
	case l.Archived:
		return true, "Archived"
	case retiredStates[l.State]:
		return true, firstNonEmpty(l.Phrase, upperFirst(l.State))
	case l.Inactive:
		return true, "Inactive"
	}
	return false, ""
}

func loopGroup(title string) string {
	if p, _, ok := strings.Cut(title, " · "); ok && strings.TrimSpace(p) != "" {
		return p
	}
	return otherLoops
}

func (c LoopChoice) CardTitle() string {
	if rest, ok := strings.CutPrefix(c.Title, c.Group+" · "); ok && rest != "" {
		return rest
	}
	return c.Title
}

func loopDirectory(loops []Loop) LoopDirectory {
	type entry struct {
		c  LoopChoice
		at time.Time
	}
	entries := make([]entry, 0, len(loops))
	groupAt := map[string]time.Time{}
	groupLive := map[string]bool{}
	d := LoopDirectory{Loops: []LoopChoice{}}
	for _, l := range loops {
		c := LoopChoice{Key: l.Key, Title: l.Name, Detail: l.Distinct, Group: loopGroup(l.Name), AtLimit: l.AtLimit}
		if l.InternalName != "" && l.InternalName != l.Name {
			c.Name = l.InternalName
		}
		c.Retired, c.Reason = loopRetired(l)
		var at time.Time
		if l.CheckedAt != nil {
			at = *l.CheckedAt
		}
		if c.Retired {
			d.Retired++
		} else {
			groupLive[c.Group] = true
			if at.After(groupAt[c.Group]) {
				groupAt[c.Group] = at
			}
		}
		entries = append(entries, entry{c, at})
	}
	for _, e := range entries {
		if !groupLive[e.c.Group] && e.at.After(groupAt[e.c.Group]) {
			groupAt[e.c.Group] = e.at
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.c.Group != b.c.Group {
			if groupLive[a.c.Group] != groupLive[b.c.Group] {
				return groupLive[a.c.Group]
			}
			if (a.c.Group == otherLoops) != (b.c.Group == otherLoops) {
				return b.c.Group == otherLoops
			}
			if !groupAt[a.c.Group].Equal(groupAt[b.c.Group]) {
				return groupAt[a.c.Group].After(groupAt[b.c.Group])
			}
			return a.c.Group < b.c.Group
		}
		if a.c.Retired != b.c.Retired {
			return !a.c.Retired
		}
		if !a.at.Equal(b.at) {
			return a.at.After(b.at)
		}
		return a.c.Title < b.c.Title
	})
	for _, e := range entries {
		d.Loops = append(d.Loops, e.c)
	}
	return d
}
