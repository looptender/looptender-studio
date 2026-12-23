package studio

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxKeptReads   = 64
	unreadableText = "The answer is in a form this Studio does not read."
	changesWait    = "Changes need a new read."
)

var errUnreadable = errors.New(unreadableText)

type FailedRead struct {
	Reason   string
	LastRead string
	Waits    string
	age      time.Duration
}

type keptRead struct {
	raw json.RawMessage
	at  time.Time
}

type keptReads struct {
	mu    sync.Mutex
	reads map[string]keptRead
}

func (k *keptReads) put(key string, raw json.RawMessage, at time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.reads == nil {
		k.reads = map[string]keptRead{}
	}
	if _, ok := k.reads[key]; !ok && len(k.reads) >= maxKeptReads {
		oldest := ""
		for name, r := range k.reads {
			if oldest == "" || r.at.Before(k.reads[oldest].at) {
				oldest = name
			}
		}
		delete(k.reads, oldest)
	}
	k.reads[key] = keptRead{raw: raw, at: at}
}

func (k *keptReads) get(key string) (keptRead, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	r, ok := k.reads[key]
	return r, ok
}

func (k *keptReads) drop(name, project string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.reads, name+" "+project)
}

var storeReads = []string{"index", "due", "decisions", "imports"}

func (k *keptReads) dropStore(slug string, every bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for key, r := range k.reads {
		name, project, _ := strings.Cut(key, " ")
		if !slices.Contains(storeReads, name) {
			continue
		}
		if name == "index" && project == "" {
			project = keptStoreSlug(r.raw)
		}
		if every || project == slug || project == "" {
			delete(k.reads, key)
		}
	}
}

func keptStoreSlug(raw json.RawMessage) string {
	var idx MemoryIndex
	if json.Unmarshal(raw, &idx) != nil {
		return ""
	}
	return idx.Store.Slug
}

func decodeMemory[T any](raw json.RawMessage, err error, complete func(T) bool) (T, error) {
	var none T
	if err != nil {
		return none, err
	}
	var version struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if json.Unmarshal(raw, &version) != nil || version.SchemaVersion < OldestSchemaVersion || version.SchemaVersion > SchemaVersion {
		return none, errUnreadable
	}
	var doc T
	if json.Unmarshal(raw, &doc) != nil || !complete(doc) {
		return none, errUnreadable
	}
	return doc, nil
}

type keptReader struct {
	kept *keptReads
	now  time.Time
}

func readKept[T any](r keptReader, name, project string, raw json.RawMessage, err error, complete, filled func(T) bool) (T, *FailedRead) {
	key := name + " " + project
	doc, err := decodeMemory(raw, err, complete)
	if err == nil {
		r.kept.put(key, raw, r.now)
		return doc, nil
	}
	failed := &FailedRead{Reason: err.Error()}
	if last, ok := r.kept.get(key); ok {
		if old, oldErr := decodeMemory(last.raw, nil, complete); oldErr == nil && filled(old) {
			failed.LastRead, failed.age = age(r.now, last.at), max(0, r.now.Sub(last.at))
			return old, failed
		}
	}
	return doc, failed
}

func withoutDueActions(items []DueItem, failed *FailedRead) []DueItem {
	if failed == nil {
		return items
	}
	out := slices.Clone(items)
	for i := range out {
		if len(out[i].Actions) > 0 {
			failed.Waits = changesWait
		}
		out[i].Actions = nil
	}
	return out
}

func (f *FailedRead) withoutDetail() *FailedRead {
	if f != nil && f.Reason != unreadableText {
		f.Reason = ""
	}
	return f
}

func readAge(failed *FailedRead, filled bool) string {
	switch {
	case !filled:
		return ""
	case failed == nil:
		return "0"
	}
	return strconv.Itoa(int(failed.age / time.Second))
}

func (v *MemoryView) showOnce(f *FailedRead) *FailedRead {
	if f == nil || v.Failed == nil || f.Reason != v.Failed.Reason {
		return f
	}
	short := *f
	short.Reason = ""
	return &short
}

func (v *MemoryView) withoutStore(err error, kept *keptReads) *MemoryView {
	none := answers(err, noMemoryStore)
	kept.dropStore(v.Project, none)
	return &MemoryView{Available: true, NoStore: noStoreLine(err, v.Project), OtherStores: !none, SharedOn: v.SharedOn, SharedHref: sharedHref("", 0)}
}

func noStoreLine(err error, project string) string {
	switch {
	case answers(err, noMemoryStore):
		return "There is no memory store."
	case project == "":
		return "There is no such memory store."
	}
	return "There is no memory store named " + project + "."
}
