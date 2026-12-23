package studio

import "context"

const (
	memoryScanIncomplete = "memory_scan_incomplete"
	memoryByteLimit      = "byte_limit"
	memoryFileLimit      = "file_limit"
)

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
		effect := "not counted or listed."
		if searched {
			effect = "not searched."
		}
		v.Line = pastLimitLine(u, project, "size", effect)
	default:
		v.Line = "Some memory in " + project + " was not read."
	}
	return v
}

func pastLimitLine(u MemoryUnread, project, limit, effect string) string {
	files, are := "Some memory files", "are"
	if u.Files > 0 {
		files = plural(u.Files, "memory file")
	}
	if u.Files == 1 {
		are = "is"
	}
	return files + " in " + project + " " + are + " past the search " + limit + " limit and " + are + " " + effect
}

func importUnreadView(u MemoryUnread, current bool) UnreadView {
	v := UnreadView{Text: u.Text}
	project := firstNonEmpty(u.Project, "this project")
	switch {
	case u.Code == memoryByteLimit:
		v.Line = pastLimitLine(u, project, "size", "not searched for overlaps.")
	case u.Code == memoryFileLimit:
		v.Line = pastLimitLine(u, project, "file", "not searched for overlaps.")
	case u.Code == memoryScanIncomplete && current:
		v.Line = "Some memory in " + project + " could not be read, so nothing can be accepted until it can."
	default:
		v.Line = "These proposals were compared with only part of the memory in " + project + "."
	}
	if !current {
		v.Text = ""
	}
	return v
}

func (v *ImportsView) addUnread(list []MemoryUnread) {
	for _, u := range list {
		v.Unread = append(v.Unread, importUnreadView(u, v.Failed == nil))
		if u.Code == memoryScanIncomplete {
			v.AcceptRefused = true
		}
	}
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
