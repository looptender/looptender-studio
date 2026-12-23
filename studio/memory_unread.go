package studio

import "context"

const memoryByteLimit = "byte_limit"

type UnreadView struct {
	Line       string
	Text       string
	recordsOut bool
}

func unreadView(u MemoryUnread, searched bool) UnreadView {
	v := UnreadView{Text: u.Text, recordsOut: u.RecordsLeftOut}
	project := firstNonEmpty(u.Project, "this project")
	switch {
	case u.RecordsLeftOut:
		v.Line = "Records in " + project + " are not shown: they could not all be read."
	case u.Code == memoryByteLimit:
		files, are := "Some memory files", "are"
		if u.Files > 0 {
			files = plural(u.Files, "memory file")
		}
		if u.Files == 1 {
			are = "is"
		}
		effect := "not counted or listed."
		if searched {
			effect = "not searched."
		}
		v.Line = files + " in " + project + " " + are + " past the search size limit and " + are + " " + effect
	default:
		v.Line = "Some memory in " + project + " was not read."
	}
	return v
}

func (v *MemoryView) RecordsLeftOut() bool {
	for _, u := range v.Unread {
		if u.recordsOut {
			return true
		}
	}
	return false
}

func (v *MemoryView) addUnread(list []MemoryUnread) {
	for _, u := range list {
		if (u.RecordsLeftOut && v.RecordsLeftOut()) || v.unreadSays(u.Text) {
			continue
		}
		v.Unread = append(v.Unread, unreadView(u, false))
	}
}

func (v *MemoryView) addSearchUnread(list []MemoryUnread) {
	for _, u := range list {
		if u.RecordsLeftOut {
			v.addUnread([]MemoryUnread{u})
			continue
		}
		v.SearchUnread = append(v.SearchUnread, unreadView(u, true))
	}
}

func (v *MemoryView) unreadSays(text string) bool {
	for _, u := range v.Unread {
		if u.Text == text {
			return true
		}
	}
	return false
}

func (v *MemoryView) DueLeftOut() bool {
	if v.DueError != "" {
		return v.unreadSays(v.DueError)
	}
	return len(v.Due) == 0 && v.RecordsLeftOut()
}

func (v *MemoryView) CountLine() string {
	if v.notesOnly {
		return plural(v.Records, "note") + " · records not shown"
	}
	return plural(v.Records, "record")
}

func (v *MemoryView) NothingFound() string {
	switch {
	case v.RecordsLeftOut():
		return "Nothing found in notes; records were not searched."
	case len(v.SearchUnread) > 0:
		return "Nothing found in the files that were searched."
	}
	return "Nothing found."
}

func missingRecord(id string, recordsLeftOut bool) string {
	if recordsLeftOut {
		return "Can't look up " + id + ": this project's records are not shown because they could not all be read."
	}
	return "No record " + id + "."
}

func recordsLeftOut(ctx context.Context, m memoryOps) bool {
	var idx MemoryIndex
	if decodeInto(&idx)(m.index(ctx)) != nil {
		return false
	}
	for _, u := range idx.Unread {
		if u.RecordsLeftOut {
			return true
		}
	}
	return false
}
