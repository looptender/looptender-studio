package studio

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var titleSeparators = []string{" · ", " — ", " – ", " - ", " | "}

func loopTitle(l Loop) string {
	name := strings.TrimSpace(l.Name)
	if name == "" {
		name = strings.TrimSpace(l.InternalName)
	}
	if name == "" {
		return l.Key
	}
	if l.NameSource == "slug" || (l.InternalName != "" && name == l.InternalName) || isSlug(name) {
		return tidySlug(name, l.Project)
	}
	for _, sep := range titleSeparators {
		if p, r, ok := strings.Cut(name, sep); ok && strings.TrimSpace(p) != "" && strings.TrimSpace(r) != "" {
			return joinTitle(strings.TrimSpace(p), strings.TrimSpace(r))
		}
	}
	if l.Project != "" {
		if p, rest, ok := cutProject(name, l.Project); ok {
			return joinTitle(p, rest)
		}
		return joinTitle(l.Project, name)
	}
	return name
}

func cutProject(name, project string) (string, string, bool) {
	pw := slugWords(project)
	if len(pw) == 0 {
		return "", "", false
	}
	i, n := 0, 0
	for n < len(pw) {
		for i < len(name) && strings.ContainsRune(" -_.", rune(name[i])) {
			i++
		}
		j := i
		for j < len(name) && !strings.ContainsRune(" -_.:·|—–", rune(name[j])) {
			j++
		}
		if i == j || !strings.EqualFold(name[i:j], pw[n]) {
			return "", "", false
		}
		i, n = j, n+1
	}
	if i < len(name) && !strings.ContainsRune(" -_.:·|—–", rune(name[i])) {
		return "", "", false
	}
	return name[:i], strings.TrimSpace(strings.TrimLeft(name[i:], " -_.:·|—–")), true
}

func joinTitle(project, role string) string {
	if role == "" {
		return projectCase(project)
	}
	return projectCase(project) + " · " + roleCase(role)
}

func isSlug(s string) bool {
	if strings.ContainsRune(s, ' ') {
		return false
	}
	for _, r := range s {
		if unicode.IsUpper(r) {
			return false
		}
	}
	return strings.ContainsAny(s, "-_")
}

func slugWords(s string) []string {
	words := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	for len(words) > 1 && strings.Trim(words[len(words)-1], "0123456789") == "" {
		words = words[:len(words)-1]
	}
	return words
}

func tidySlug(slug, project string) string {
	text := strings.Join(slugWords(slug), " ")
	if project != "" {
		if _, rest, ok := cutProject(text, project); ok {
			return joinTitle(strings.Join(slugWords(project), " "), rest)
		}
		return joinTitle(strings.Join(slugWords(project), " "), text)
	}
	return roleCase(text)
}

func oneCase(s string) bool {
	return s == strings.ToLower(s) || s == strings.ToUpper(s)
}

func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func projectCase(s string) string {
	if s == strings.ToLower(s) {
		return upperFirst(s)
	}
	return s
}

func roleCase(s string) string {
	if !oneCase(s) {
		return upperFirst(s)
	}
	words := strings.Split(s, " ")
	for i, w := range words {
		if !isAcronym(w) {
			words[i] = strings.ToLower(w)
		}
	}
	return upperFirst(strings.Join(words, " "))
}

func isAcronym(w string) bool {
	letters := 0
	for _, r := range w {
		switch {
		case unicode.IsLower(r):
			return false
		case unicode.IsUpper(r):
			letters++
		}
	}
	return letters >= 2 && letters <= 4
}

func projectRank(s string) int {
	if s != strings.ToUpper(s) {
		return 1
	}
	return 0
}

func upperCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsUpper(r) {
			n++
		}
	}
	return n
}

func titleKey(s string) string {
	return strings.ToLower(strings.Join(slugWords(strings.ReplaceAll(s, "·", " ")), " "))
}

func titleLoops(loops []Loop) {
	titles := make([]string, len(loops))
	canon := map[string]string{}
	for i, l := range loops {
		titles[i] = loopTitle(l)
		if l.Project == "" {
			continue
		}
		p, _, _ := strings.Cut(titles[i], " · ")
		k := titleKey(l.Project)
		if titleKey(p) != k {
			continue
		}
		if c, ok := canon[k]; !ok || projectRank(p) > projectRank(c) || (projectRank(p) == projectRank(c) && upperCount(p) > upperCount(c)) {
			canon[k] = p
		}
	}
	count := map[string]int{}
	for i, l := range loops {
		if c, ok := canon[titleKey(l.Project)]; ok && l.Project != "" {
			if p, r, found := strings.Cut(titles[i], " · "); titleKey(p) == titleKey(l.Project) {
				titles[i] = c
				if found {
					titles[i] += " · " + r
				}
			}
		}
		count[titleKey(titles[i])]++
	}
	routes := make([]string, len(loops))
	routed := map[string]int{}
	for i, l := range loops {
		if count[titleKey(titles[i])] > 1 {
			routes[i] = firstNonEmpty(l.Account, l.ProviderName, harnessName(l.Provider), l.Model)
		}
		routed[titleKey(titles[i])+"\x00"+routes[i]]++
	}
	for i, l := range loops {
		loops[i].Name = titles[i]
		loops[i].Distinct = routes[i]
		loops[i].Twin = routed[titleKey(titles[i])+"\x00"+routes[i]] > 1 && l.InternalName != ""
	}
}
