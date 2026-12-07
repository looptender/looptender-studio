package studio

import (
	"context"
	"encoding/json"
	"time"
)

const SchemaVersion = 1

type Backend interface {
	Info(ctx context.Context, session string) (json.RawMessage, error)
	Snapshot(ctx context.Context) (json.RawMessage, error)
	Subscribe(ctx context.Context) (<-chan json.RawMessage, error)
	Prepare(ctx context.Context, session, key string, body json.RawMessage, form string) (json.RawMessage, error)
	Confirm(ctx context.Context, session, key string, body json.RawMessage, form string) (json.RawMessage, error)
}

type Info struct {
	SchemaVersion int    `json:"schemaVersion"`
	Build         string `json:"build,omitempty"`
	Changes       string `json:"changes"`
	Person        bool   `json:"person"`
	Presence      bool   `json:"presence"`
	Form          string `json:"form,omitempty"`
}

type Snapshot struct {
	SchemaVersion int          `json:"schemaVersion"`
	ReadAt        time.Time    `json:"readAt"`
	Complete      bool         `json:"complete"`
	Build         string       `json:"build,omitempty"`
	Summary       Summary      `json:"summary"`
	NeedsYou      []Need       `json:"needsYou"`
	Loops         []Loop       `json:"loops"`
	Accounts      AccountsPart `json:"accounts"`
}

type Summary struct {
	Loops    int `json:"loops"`
	Working  int `json:"working"`
	NeedsYou int `json:"needsYou"`
	AtLimit  int `json:"atLimit"`
	Lanes    int `json:"lanes"`
	Inactive int `json:"inactive"`
	Archived int `json:"archived"`
}

type Need struct {
	Key     string     `json:"key"`
	Loop    string     `json:"loop"`
	Kind    string     `json:"kind"`
	Waiting string     `json:"waiting,omitempty"`
	By      string     `json:"by,omitempty"`
	Reason  string     `json:"reason"`
	Since   *time.Time `json:"since,omitempty"`
	Actions []string   `json:"actions"`
}

type Loop struct {
	Key        string     `json:"key"`
	Name       string     `json:"name"`
	State      string     `json:"state"`
	Phrase     string     `json:"phrase"`
	Reason     string     `json:"reason"`
	NeedsYou   bool       `json:"needsYou"`
	Provider   string     `json:"provider,omitempty"`
	Model      string     `json:"model,omitempty"`
	CheckedAt  *time.Time `json:"checkedAt,omitempty"`
	Supervisor string     `json:"supervisor"`
	Can        []string   `json:"can"`
	Sends      *Sends     `json:"sends,omitempty"`
	Lanes      LanesPart  `json:"lanes"`
	Inactive   bool       `json:"inactive"`
	Archived   bool       `json:"archived"`
	Account    string     `json:"account,omitempty"`
	UsageBurn  string     `json:"usageBurn,omitempty"`
}

type Sends struct {
	Used int `json:"used"`
	Max  int `json:"max"`
}

type LanesPart struct {
	Availability string `json:"availability"`
	Items        []Lane `json:"items"`
	Omitted      int    `json:"omitted"`
	Usage        string `json:"usage"`
}

type Lane struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Phrase string `json:"phrase"`
	Title  string `json:"title,omitempty"`
}

type AccountsPart struct {
	State    string    `json:"state"`
	Complete bool      `json:"complete"`
	Items    []Account `json:"items"`
	Omitted  int       `json:"omitted,omitempty"`
}

type Account struct {
	ID         string     `json:"id,omitempty"`
	Label      string     `json:"label"`
	Provider   string     `json:"provider"`
	State      string     `json:"state"`
	Text       string     `json:"text,omitempty"`
	Freshness  string     `json:"freshness,omitempty"`
	ObservedAt *time.Time `json:"observedAt,omitempty"`
	Windows    []Window   `json:"windows"`
	Loops      []string   `json:"loops"`
	Warning    string     `json:"warning,omitempty"`
}

type Window struct {
	Name             string     `json:"name"`
	Text             string     `json:"text,omitempty"`
	UsedPercent      *float64   `json:"usedPercent,omitempty"`
	ResetsAt         *time.Time `json:"resetsAt,omitempty"`
	Ended            bool       `json:"ended,omitempty"`
	Kind             string     `json:"kind,omitempty"`
	RemainingPercent *float64   `json:"remainingPercent,omitempty"`
	Burn             *Burn      `json:"burn,omitempty"`
}

type Burn struct {
	State          string     `json:"state"`
	Text           string     `json:"text,omitempty"`
	PercentPerHour *float64   `json:"percentPerHour,omitempty"`
	ExhaustsAt     *time.Time `json:"exhaustsAt,omitempty"`
	BeforeReset    *bool      `json:"beforeReset,omitempty"`
}

type ActionRequest struct {
	Action string `json:"action"`
}

type TextPart struct {
	T  string     `json:"t,omitempty"`
	At *time.Time `json:"at,omitempty"`
	F  string     `json:"f,omitempty"`
}

type Preview struct {
	Action    string       `json:"action"`
	Key       string       `json:"key"`
	Title     string       `json:"title"`
	Lines     [][]TextPart `json:"lines"`
	Confirm   string       `json:"confirm"`
	Form      string       `json:"form"`
	ExpiresAt time.Time    `json:"expiresAt"`
}

type Result struct {
	Outcome string   `json:"outcome"`
	Text    string   `json:"text"`
	Retry   bool     `json:"retry,omitempty"`
	Lines   []string `json:"lines,omitempty"`
}

type ChangeReply struct {
	SchemaVersion int      `json:"schemaVersion"`
	Preview       *Preview `json:"preview,omitempty"`
	Result        *Result  `json:"result,omitempty"`
}
