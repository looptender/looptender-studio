package studio

import (
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"
)

const (
	maxKeptReads   = 64
	noSuchRecord   = "No such record."
	noMemoryStore  = "No memory store is named."
	unreadableText = "The answer is in a form this Studio does not read."
)

var errUnreadable = errors.New(unreadableText)

type FailedRead struct {
	Reason   string
	LastRead string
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
