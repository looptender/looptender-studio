package studio

import (
	"context"
	"encoding/json"
	"time"
)

const (
	SchemaVersion       = 2
	OldestSchemaVersion = 1
)

type Backend interface {
	Info(ctx context.Context, session string) (json.RawMessage, error)
	Snapshot(ctx context.Context) (json.RawMessage, error)
	Subscribe(ctx context.Context) (<-chan json.RawMessage, error)
	Prepare(ctx context.Context, session, key string, body json.RawMessage, form string) (json.RawMessage, error)
	Confirm(ctx context.Context, session, key string, body json.RawMessage, form string) (json.RawMessage, error)
}

type Info struct {
	SchemaVersion        int    `json:"schemaVersion"`
	Build                string `json:"build,omitempty"`
	Changes              string `json:"changes"`
	Person               bool   `json:"person"`
	Presence             bool   `json:"presence"`
	Form                 string `json:"form,omitempty"`
	NonPersonReason      string `json:"nonPersonReason,omitempty"`
	AskUnavailableReason string `json:"askUnavailableReason,omitempty"`
}

type Snapshot struct {
	SchemaVersion int          `json:"schemaVersion"`
	ReadAt        time.Time    `json:"readAt"`
	Complete      bool         `json:"complete"`
	Build         string       `json:"build,omitempty"`
	Device        string       `json:"device,omitempty"`
	Host          *HostNotice  `json:"host,omitempty"`
	LaneDisk      *LaneDisk    `json:"laneDisk,omitempty"`
	Summary       Summary      `json:"summary"`
	NeedsYou      []Need       `json:"needsYou"`
	ToReview      []Review     `json:"toReview,omitempty"`
	Loops         []Loop       `json:"loops"`
	Accounts      AccountsPart `json:"accounts"`
	Work          *WorkPart    `json:"work,omitempty"`
	Away          *AwayState   `json:"away,omitempty"`
	Notices       []Notice     `json:"notices,omitzero"`
}

type LaneDisk struct {
	UsedBytes        int64     `json:"usedBytes"`
	ReclaimableBytes int64     `json:"reclaimableBytes"`
	Used             string    `json:"used"`
	Reclaimable      string    `json:"reclaimable"`
	Loops            int       `json:"loops"`
	MeasuredAt       time.Time `json:"measuredAt"`
}

type HostLoad struct {
	Level             string   `json:"level"`
	Load1             *float64 `json:"load1,omitempty"`
	Cores             int      `json:"cores,omitempty"`
	PerCore           *float64 `json:"perCore,omitempty"`
	MemoryFreePercent *int     `json:"memoryFreePercent,omitempty"`
	DeferAt           string   `json:"deferAt,omitempty"`
	Deferred          bool     `json:"deferred,omitempty"`
	Message           string   `json:"message,omitempty"`
}

type HostDisk struct {
	Level           string `json:"level"`
	AvailableBytes  uint64 `json:"availableBytes,omitempty"`
	TotalBytes      uint64 `json:"totalBytes,omitempty"`
	LowVolumes      int    `json:"lowVolumes,omitempty"`
	CriticalVolumes int    `json:"criticalVolumes,omitempty"`
	Message         string `json:"message,omitempty"`
}

type HostNotice struct {
	Level   string   `json:"level"`
	Message string   `json:"message,omitempty"`
	Session string   `json:"session"`
	Load    HostLoad `json:"load"`
	Disk    HostDisk `json:"disk"`
	Notices []string `json:"notices"`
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
	Key              string     `json:"key"`
	Loop             string     `json:"loop"`
	Kind             string     `json:"kind"`
	Waiting          string     `json:"waiting,omitempty"`
	By               string     `json:"by,omitempty"`
	Reason           string     `json:"reason"`
	Since            *time.Time `json:"since,omitempty"`
	Actions          []string   `json:"actions"`
	ApprovalKind     string     `json:"approvalKind,omitempty"`
	ApprovalID       string     `json:"approvalId,omitempty"`
	ApprovalAction   string     `json:"approvalAction,omitempty"`
	Digest           string     `json:"digest,omitempty"`
	Principal        string     `json:"principal,omitempty"`
	Generation       uint64     `json:"generation,omitempty"`
	Grants           bool       `json:"grants,omitempty"`
	RequiresPresence bool       `json:"requiresPresence,omitempty"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	ActionNote       string     `json:"actionNote,omitempty"`
	Note             string     `json:"note,omitempty"`
	NoteMasked       bool       `json:"noteMasked,omitempty"`
	MaskedNote       string     `json:"maskedNote,omitempty"`
	NoteWithheld     bool       `json:"noteWithheld,omitempty"`
}

type Review struct {
	Key              string `json:"key"`
	Loop             string `json:"loop"`
	Kind             string `json:"kind"`
	Reason           string `json:"reason"`
	ThresholdPercent int    `json:"thresholdPercent,omitempty"`
}

type LoopLimit struct {
	Label   string `json:"label"`
	Phrase  string `json:"phrase"`
	Used    *int64 `json:"used,omitempty"`
	Max     *int64 `json:"max,omitempty"`
	Reached bool   `json:"reached,omitempty"`
	Unknown bool   `json:"unknown,omitempty"`
	Effect  string `json:"effect,omitempty"`
}

type BuildFreshness struct {
	State      string     `json:"state"`
	Text       string     `json:"text"`
	Detail     string     `json:"detail,omitempty"`
	Running    string     `json:"running,omitempty"`
	Installed  string     `json:"installed,omitempty"`
	SwitchedAt *time.Time `json:"switchedAt,omitempty"`
}

type LoopAssignments struct {
	Availability string         `json:"availability"`
	Coverage     string         `json:"coverage,omitempty"`
	Revision     uint64         `json:"revision,omitempty"`
	ObservedAt   *time.Time     `json:"observedAt,omitempty"`
	RecordedAt   *time.Time     `json:"recordedAt,omitempty"`
	Counts       map[string]int `json:"counts,omitempty"`
	Text         string         `json:"text,omitempty"`
}

type LoopLineage struct {
	Count int    `json:"count"`
	From  string `json:"from,omitempty"`
}

type LoopContinuedIn struct {
	Key string     `json:"key,omitempty"`
	At  *time.Time `json:"at,omitempty"`
}

type MigrationReview struct {
	Availability string           `json:"availability"`
	Text         string           `json:"text,omitempty"`
	ObservedAt   *time.Time       `json:"observedAt,omitempty"`
	Counts       *MigrationCounts `json:"counts,omitempty"`
}

type MigrationCounts struct {
	Assignments       int `json:"assignments"`
	Unfinished        int `json:"unfinished"`
	Dormant           int `json:"dormant"`
	Unresolved        int `json:"unresolved"`
	DirectLanes       int `json:"directLanes"`
	AbsentAssignments int `json:"absentAssignments"`
}

type SessionpipeWake struct {
	Since      *time.Time `json:"since,omitempty"`
	ForSeconds int64      `json:"forSeconds,omitempty"`
	Text       string     `json:"text"`
	Held       bool       `json:"held,omitempty"`
	Outcome    string     `json:"outcome,omitempty"`
	Code       string     `json:"code,omitempty"`
	Until      *time.Time `json:"until,omitempty"`
}

type LoopRepository struct {
	Path  string   `json:"path,omitempty"`
	Paths []string `json:"paths,omitempty"`
	URL   string   `json:"url,omitempty"`
}

type Loop struct {
	Key               string           `json:"key"`
	Name              string           `json:"name"`
	InternalName      string           `json:"internalName,omitempty"`
	Distinct          string           `json:"-"`
	Twin              bool             `json:"-"`
	Project           string           `json:"project,omitempty"`
	NameSource        string           `json:"nameSource,omitempty"`
	State             string           `json:"state"`
	Phrase            string           `json:"phrase"`
	Reason            string           `json:"reason"`
	NeedsYou          bool             `json:"needsYou"`
	Provider          string           `json:"provider,omitempty"`
	ProviderName      string           `json:"providerName,omitempty"`
	Model             string           `json:"model,omitempty"`
	CheckedAt         *time.Time       `json:"checkedAt,omitempty"`
	Supervisor        string           `json:"supervisor"`
	Can               []string         `json:"can"`
	RouteMode         string           `json:"routeMode,omitempty"`
	RouteCan          []string         `json:"routeCan,omitempty"`
	AtLimit           *AtLimit         `json:"atLimit,omitempty"`
	UnknownError      *UnknownError    `json:"unknownError,omitempty"`
	CarryOn           *CarryOn         `json:"carryOn,omitempty"`
	MoveTo            []MoveTarget     `json:"moveTo,omitempty"`
	MoveToProvider    bool             `json:"moveToProvider,omitempty"`
	PersonMoves       *PersonMoves     `json:"personMoves,omitempty"`
	MoveWaiting       *MoveWaiting     `json:"moveWaiting,omitempty"`
	MoveOutcome       *MoveOutcome     `json:"moveOutcome,omitempty"`
	Sends             *Sends           `json:"sends,omitempty"`
	Limits            []LoopLimit      `json:"limits,omitempty"`
	BuildFreshness    *BuildFreshness  `json:"buildFreshness,omitempty"`
	Assignments       *LoopAssignments `json:"assignments,omitempty"`
	Repository        *LoopRepository  `json:"repository,omitempty"`
	Lineage           *LoopLineage     `json:"lineage,omitempty"`
	ContinuedIn       *LoopContinuedIn `json:"continuedIn,omitempty"`
	MigrationReview   *MigrationReview `json:"migrationReview,omitempty"`
	PermissionHistory string           `json:"permissionHistory,omitempty"`
	SessionpipeWake   *SessionpipeWake `json:"sessionpipeWake,omitempty"`
	Lanes             LanesPart        `json:"lanes"`
	Inactive          bool             `json:"inactive"`
	Archived          bool             `json:"archived"`
	Ignored           bool             `json:"ignored,omitempty"`
	Account           string           `json:"account,omitempty"`
	UsageBurn         string           `json:"usageBurn,omitempty"`
	RouteBilling      []RouteBilling   `json:"routeBilling,omitempty"`
	Metered           *MeteredSpend    `json:"metered,omitempty"`
}

type RouteBilling struct {
	ID       string `json:"id,omitempty"`
	Position int    `json:"position"`
	Billing  string `json:"billing"`
}

type MeteredAmount struct {
	DailyCeilingUSD        float64  `json:"dailyCeilingUsd"`
	EstimatedSpentUSD      *float64 `json:"estimatedSpentUsd,omitempty"`
	TurnsUnknown           int      `json:"turnsUnknown,omitempty"`
	TurnsRunning           int      `json:"turnsRunning,omitempty"`
	TurnsCleared           int      `json:"turnsCleared,omitempty"`
	TurnsPriceGuessed      int      `json:"turnsPriceGuessed,omitempty"`
	TurnsPriceNotReported  int      `json:"turnsPriceNotReported,omitempty"`
	TurnsVersionNotChecked int      `json:"turnsVersionNotChecked,omitempty"`
	TurnsTotalNotConfirmed int      `json:"turnsTotalNotConfirmed,omitempty"`
}

type MeteredSpend struct {
	UTCDay string `json:"utcDay"`
	MeteredAmount
	SpendUnreadable bool           `json:"spendUnreadable,omitempty"`
	Routes          []MeteredRoute `json:"routes"`
	TurnsToAnswer   []MeteredTurn  `json:"turnsToAnswer,omitempty"`
}

type MeteredRoute struct {
	ID       string `json:"id,omitempty"`
	Position int    `json:"position"`
	MeteredAmount
	HoldCode string `json:"holdCode,omitempty"`
	Hold     string `json:"hold,omitempty"`
}

type MeteredTurn struct {
	ID                string    `json:"id,omitempty"`
	Route             string    `json:"route,omitempty"`
	At                time.Time `json:"at"`
	Running           bool      `json:"running,omitempty"`
	SpendUnknown      bool      `json:"spendUnknown,omitempty"`
	DatedAheadOfClock bool      `json:"datedAheadOfClock,omitempty"`
	EstimatedCostUSD  *float64  `json:"estimatedCostUsd,omitempty"`
	PriceBasis        string    `json:"priceBasis,omitempty"`
	CostCounted       string    `json:"costCounted,omitempty"`
}

type CarryOn struct {
	State    string     `json:"state"`
	Text     string     `json:"text"`
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
	HasBrief bool       `json:"hasBrief,omitempty"`
	Command  string     `json:"command,omitempty"`
}

type UnknownError struct {
	Question        string     `json:"question"`
	RaisedAt        time.Time  `json:"raisedAt"`
	Route           string     `json:"route,omitempty"`
	RouteText       string     `json:"routeText"`
	Category        string     `json:"category,omitempty"`
	Code            string     `json:"code,omitempty"`
	HTTPStatus      string     `json:"httpStatus,omitempty"`
	ExitCode        string     `json:"exitCode,omitempty"`
	UsageNotRead    string     `json:"usageNotRead,omitempty"`
	UsageWindow     string     `json:"usageWindow,omitempty"`
	UsageText       string     `json:"usageText"`
	UsedPercent     string     `json:"usedPercent,omitempty"`
	ResetsAt        *time.Time `json:"resetsAt,omitempty"`
	LooksLikeALimit bool       `json:"looksLikeALimit"`
	Answers         []string   `json:"answers"`
}

type AtLimit struct {
	Kind            string `json:"kind"`
	Why             string `json:"why,omitempty"`
	Route           string `json:"route,omitempty"`
	RouteID         string `json:"routeId,omitempty"`
	Provider        string `json:"provider,omitempty"`
	ProviderName    string `json:"providerName,omitempty"`
	OtherProvider   bool   `json:"otherProvider,omitempty"`
	NewConversation bool   `json:"newConversation,omitempty"`
	Early           string `json:"early,omitempty"`
	EarlyAt         int    `json:"earlyAt,omitempty"`
	Router          bool   `json:"router,omitempty"`
	Text            string `json:"text"`
	Detail          string `json:"detail"`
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
	Reason string `json:"reason,omitempty"`
}

type AccountsPart struct {
	State               string         `json:"state"`
	Complete            bool           `json:"complete"`
	ConnectProviders    []string       `json:"connectProviders,omitempty"`
	DefaultRouteOrder   bool           `json:"defaultRouteOrder,omitempty"`
	RouteOrderLoops     *int           `json:"routeOrderLoops,omitempty"`
	DefaultRoutes       []DefaultRoute `json:"defaultRoutes,omitempty"`
	DefaultRoutesDiffer bool           `json:"defaultRoutesDiffer,omitempty"`
	Switching           *Switching     `json:"switching,omitempty"`
	Providers           []ProviderUse  `json:"providers,omitempty"`
	Holds               []AccountHold  `json:"holds,omitempty"`
	HoldsUnread         bool           `json:"holdsUnread,omitempty"`
	Items               []Account      `json:"items"`
	Omitted             int            `json:"omitted,omitempty"`
}

type AccountHold struct {
	Scope          string    `json:"scope"`
	Provider       string    `json:"provider"`
	ProviderName   string    `json:"providerName"`
	Account        string    `json:"account,omitempty"`
	AccountLabel   string    `json:"accountLabel,omitempty"`
	Since          time.Time `json:"since"`
	Signal         string    `json:"signal,omitempty"`
	SeveralRefused bool      `json:"severalRefused,omitempty"`
	SetBy          string    `json:"setBy,omitempty"`
	Loops          []string  `json:"loops"`
	Can            []string  `json:"can"`
	NarrowBlocked  string    `json:"narrowBlocked,omitempty"`
}

type DefaultRoute struct {
	Rank         int    `json:"rank"`
	Account      string `json:"account,omitempty"`
	Provider     string `json:"provider"`
	ProviderName string `json:"providerName"`
	Model        string `json:"model"`
	Effort       string `json:"effort,omitempty"`
	Enter        string `json:"enter"`
	Off          bool   `json:"off,omitempty"`
}

type ProviderUse struct {
	Provider     string        `json:"provider"`
	ProviderName string        `json:"providerName"`
	InUse        []string      `json:"inUse"`
	InUseBasis   string        `json:"inUseBasis"`
	Router       string        `json:"servedByRouter,omitempty"`
	Next         string        `json:"next,omitempty"`
	NextState    string        `json:"nextState"`
	NextBasis    string        `json:"nextBasis,omitempty"`
	Switch       string        `json:"switch,omitempty"`
	Skipped      []string      `json:"skipped,omitempty"`
	Unknown      []UnknownLoop `json:"unknown,omitempty"`
	NoLoops      bool          `json:"noLoops,omitempty"`
	Text         string        `json:"text"`
}

type UnknownLoop struct {
	Loop   string `json:"loop"`
	Reason string `json:"reason"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
}

type Switching struct {
	On           bool     `json:"on"`
	Available    bool     `json:"available"`
	Provider     string   `json:"provider,omitempty"`
	ProviderName string   `json:"providerName,omitempty"`
	Accounts     *int     `json:"accounts,omitempty"`
	Text         string   `json:"text,omitempty"`
	Problems     []string `json:"problems,omitempty"`
}

type Account struct {
	ID                           string          `json:"id,omitempty"`
	Label                        string          `json:"label"`
	Provider                     string          `json:"provider"`
	ProviderName                 string          `json:"providerName,omitempty"`
	State                        string          `json:"state"`
	Text                         string          `json:"text,omitempty"`
	Freshness                    string          `json:"freshness,omitempty"`
	ObservedAt                   *time.Time      `json:"observedAt,omitempty"`
	FailedRefreshAt              *time.Time      `json:"failedRefreshAt,omitempty"`
	FailedRefreshText            string          `json:"failedRefreshText,omitempty"`
	Windows                      []Window        `json:"windows"`
	Loops                        []string        `json:"loops"`
	Use                          string          `json:"use,omitempty"`
	Warning                      string          `json:"warning,omitempty"`
	ReservePercent               int             `json:"reservePercent,omitempty"`
	CanReauth                    bool            `json:"canReauth"`
	DefaultLogin                 bool            `json:"defaultLogin,omitempty"`
	DefaultLoginHeldAt           *time.Time      `json:"defaultLoginHeldAt,omitempty"`
	DefaultLoginHeldUnsaved      bool            `json:"defaultLoginHeldUnsaved,omitempty"`
	DefaultLoginReadingsDisagree bool            `json:"defaultLoginReadingsDisagree,omitempty"`
	Updates                      *AccountUpdates `json:"updates,omitempty"`
	Stale                        bool            `json:"stale,omitempty"`
	Login                        *AccountLogin   `json:"login,omitempty"`
	SignInCheck                  *SignInCheck    `json:"signInCheck,omitempty"`
}

type SignInCheck struct {
	Outcome string    `json:"outcome"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
}

type AccountLogin struct {
	State       string     `json:"state"`
	Text        string     `json:"text"`
	SameAs      []string   `json:"sameAs,omitempty"`
	CheckedAt   time.Time  `json:"checkedAt"`
	ChangedFrom *time.Time `json:"changedFrom,omitempty"`
}

type AccountUpdates struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Label  string `json:"label,omitempty"`
	Text   string `json:"text,omitempty"`
	Action string `json:"action,omitempty"`
	Fix    string `json:"fix,omitempty"`
}

type Window struct {
	Name             string     `json:"name"`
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
	Action         string `json:"action"`
	Route          string `json:"route,omitempty"`
	Provider       string `json:"provider,omitempty"`
	Model          string `json:"model,omitempty"`
	Reasoning      string `json:"reasoning,omitempty"`
	PermissionMode string `json:"permissionMode,omitempty"`
	Way            string `json:"way,omitempty"`
	AsLimit        string `json:"asLimit,omitempty"`
}

type LoopSessionBackend interface {
	LoopSession(ctx context.Context, key string) (json.RawMessage, error)
}

type Session struct {
	Key         string    `json:"key"`
	ID          string    `json:"id,omitempty"`
	State       string    `json:"state"`
	Turn        string    `json:"turn"`
	Held        bool      `json:"held"`
	Hold        string    `json:"hold,omitempty"`
	PersonOpen  bool      `json:"personOpen"`
	CanPause    bool      `json:"canPause"`
	Provider    string    `json:"provider,omitempty"`
	Unsupported string    `json:"unsupported,omitempty"`
	Ways        []OpenWay `json:"ways,omitempty"`
	Rule        string    `json:"rule,omitempty"`
}

type OpenWay struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	Kind             string `json:"kind"`
	Command          string `json:"command,omitempty"`
	DefaultLoginOnly bool   `json:"defaultLoginOnly,omitempty"`
	Tried            bool   `json:"tried"`
	Evidence         string `json:"evidence"`
	Allowed          bool   `json:"allowed"`
	Withheld         bool   `json:"withheld,omitempty"`
	Launch           bool   `json:"launch"`
	Note             string `json:"note,omitempty"`
	Setup            string `json:"setup,omitempty"`
	Doc              string `json:"doc"`
}

type PersonMoves struct {
	Used       int  `json:"used"`
	Max        int  `json:"max"`
	Renewals   int  `json:"renewals,omitempty"`
	Unreadable bool `json:"unreadable,omitempty"`
}

type MoveChoice struct {
	Provider  string `json:"provider"`
	Model     string `json:"model,omitempty"`
	Reasoning string `json:"reasoning,omitempty"`
}

type MoveModel struct {
	ID      string   `json:"id"`
	Name    string   `json:"name,omitempty"`
	Default bool     `json:"default,omitempty"`
	Efforts []string `json:"efforts"`
}

type MoveProvider struct {
	ID        string      `json:"id"`
	Available bool        `json:"available"`
	Models    []MoveModel `json:"models"`
}

type MoveChoices struct {
	Current   MoveChoice     `json:"current"`
	Providers []MoveProvider `json:"providers"`
}

type MoveTarget struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
}

type MoveWaiting struct {
	Route       string    `json:"route,omitempty"`
	From        string    `json:"from,omitempty"`
	RequestedAt time.Time `json:"requestedAt"`
	Drop        string    `json:"drop,omitempty"`
	Text        string    `json:"text"`
}

type MoveOutcome struct {
	Route   string    `json:"route,omitempty"`
	Outcome string    `json:"outcome"`
	Reason  string    `json:"reason"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
}

type AccountActionRequest struct {
	Action         string   `json:"action"`
	Enabled        *bool    `json:"enabled,omitempty"`
	IDs            []string `json:"ids,omitempty"`
	Account        string   `json:"account,omitempty"`
	Provider       string   `json:"provider,omitempty"`
	ReservePercent *int     `json:"reservePercent,omitempty"`
	Label          string   `json:"label,omitempty"`
}

type AccountRefreshRequest struct {
	Account string `json:"account"`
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
	Summary   string       `json:"summary,omitempty"`
	Lines     [][]TextPart `json:"lines"`
	Details   [][]TextPart `json:"details,omitempty"`
	Caveats   []int        `json:"caveats,omitempty"`
	Confirm   string       `json:"confirm"`
	Form      string       `json:"form"`
	ExpiresAt time.Time    `json:"expiresAt"`
	AttemptID string       `json:"attemptId,omitempty"`

	LoopsAtLimit []ReviewAtLimit `json:"loopsAtLimit,omitempty"`
}

type ReviewAtLimit struct {
	Key     string   `json:"key"`
	Loop    string   `json:"loop"`
	AtLimit *AtLimit `json:"atLimit,omitempty"`
	Problem string   `json:"problem,omitempty"`
	Text    string   `json:"text,omitempty"`
}

type AccountConnect struct {
	ID                 string    `json:"id"`
	AccountID          string    `json:"accountId"`
	Provider           string    `json:"provider"`
	State              string    `json:"state"`
	Reason             string    `json:"reason,omitempty"`
	ExpiresAt          time.Time `json:"expiresAt"`
	ConnectedAccountID string    `json:"connectedAccountId,omitempty"`
	AuthorizationURL   string    `json:"authorizationUrl,omitempty"`
	SignInURL          string    `json:"signInURL,omitempty"`
}

type AccountReauthAttemptRequest struct {
	Account   string `json:"account"`
	AttemptID string `json:"attemptId"`
}

type AccountConnectAttemptRequest struct {
	Provider  string `json:"provider"`
	AttemptID string `json:"attemptId"`
}

type Result struct {
	Outcome string   `json:"outcome"`
	Text    string   `json:"text"`
	Retry   bool     `json:"retry,omitempty"`
	Code    string   `json:"code,omitempty"`
	Lines   []string `json:"lines,omitempty"`
	Choices []Choice `json:"choices,omitempty"`
}

type Choice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type ChangeReply struct {
	SchemaVersion int             `json:"schemaVersion"`
	Preview       *Preview        `json:"preview,omitempty"`
	Result        *Result         `json:"result,omitempty"`
	Connect       *AccountConnect `json:"connect,omitempty"`
	MoveChoices   *MoveChoices    `json:"moveChoices,omitempty"`
}

type MemoryBackend interface {
	MemoryIndex(ctx context.Context) (json.RawMessage, error)
	MemoryRecall(ctx context.Context, query string) (json.RawMessage, error)
	MemoryDue(ctx context.Context) (json.RawMessage, error)
	MemoryDecisions(ctx context.Context) (json.RawMessage, error)
	MemoryRecord(ctx context.Context, id string) (json.RawMessage, error)
}

type MemoryProjectBackend interface {
	MemoryIndexFor(ctx context.Context, project string) (json.RawMessage, error)
	MemoryRecallFor(ctx context.Context, project, query string) (json.RawMessage, error)
	MemoryDueFor(ctx context.Context, project string) (json.RawMessage, error)
	MemoryDecisionsFor(ctx context.Context, project string) (json.RawMessage, error)
	MemoryRecordFor(ctx context.Context, project, id string) (json.RawMessage, error)
}

type MemoryImportsBackend interface {
	MemoryImports(ctx context.Context, project string) (json.RawMessage, error)
}

type MemoryImports struct {
	SchemaVersion int                `json:"schemaVersion"`
	ReadAt        time.Time          `json:"readAt"`
	Project       string             `json:"project,omitempty"`
	Runs          []MemoryImportRun  `json:"runs"`
	Items         []MemoryImportItem `json:"items"`
	Loops         []MemoryImportLoop `json:"loops"`
	Unread        []MemoryUnread     `json:"unread,omitempty"`
}

type MemoryImportRun struct {
	RunID     string `json:"runId"`
	State     string `json:"state"`
	Compacted bool   `json:"compacted,omitempty"`
	Proposals int    `json:"proposals"`
	OK        int    `json:"ok"`
	Rejected  int    `json:"rejected"`
	Remaining int    `json:"remaining"`
}

type MemoryImportItem struct {
	Run           string   `json:"run"`
	Name          string   `json:"name"`
	State         string   `json:"state"`
	Kind          string   `json:"kind,omitempty"`
	Date          string   `json:"date,omitempty"`
	Claim         string   `json:"claim,omitempty"`
	Words         string   `json:"words,omitempty"`
	Supersedes    []string `json:"supersedes,omitempty"`
	ConflictsWith []string `json:"conflictsWith,omitempty"`
	Overlaps      []string `json:"overlaps,omitempty"`
	Reasons       []string `json:"reasons,omitempty"`
}

type MemoryImportLoop struct {
	Name       string `json:"name"`
	CanRequest bool   `json:"canRequest"`
	Refusal    string `json:"refusal,omitempty"`
}

type MemoryImportActionRequest struct {
	Action  string `json:"action"`
	Project string `json:"project,omitempty"`
	Run     string `json:"run,omitempty"`
	Name    string `json:"name,omitempty"`
	Loop    string `json:"loop,omitempty"`
}

type MemorySharedBackend interface {
	MemoryShared(ctx context.Context) (json.RawMessage, error)
}

type MemoryShared struct {
	SchemaVersion int             `json:"schemaVersion"`
	ReadAt        time.Time       `json:"readAt"`
	File          string          `json:"file"`
	Title         string          `json:"title"`
	Intro         string          `json:"intro"`
	Revision      string          `json:"revision,omitempty"`
	RevisedOn     string          `json:"revisedOn,omitempty"`
	ModifiedAt    time.Time       `json:"modifiedAt"`
	Rules         []SharedRule    `json:"rules"`
	Omitted       int             `json:"omitted"`
	Receipts      *SharedReceipts `json:"receipts,omitempty"`
}

type SharedRule struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Text    string `json:"text"`
}

type SharedReceipts struct {
	File     string          `json:"file"`
	Projects []SharedReceipt `json:"projects"`
}

type SharedReceipt struct {
	Project  string `json:"project"`
	Revision string `json:"revision"`
	ReadOn   string `json:"readOn"`
}

type SharedRulesLink struct {
	Title string `json:"title"`
	Line  string `json:"line"`
}

type MemoryStoreOption struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type MemoryStore struct {
	Slug    string `json:"slug,omitempty"`
	Name    string `json:"name"`
	Records int    `json:"records"`
	Reach   string `json:"reach"`
}

type MemoryIndex struct {
	SchemaVersion int                 `json:"schemaVersion"`
	ReadAt        time.Time           `json:"readAt"`
	Store         MemoryStore         `json:"store"`
	Stores        []MemoryStoreOption `json:"stores,omitempty"`
	File          string              `json:"file"`
	Entries       []IndexEntry        `json:"entries"`
	Omitted       int                 `json:"omitted"`
	SharedRules   *SharedRulesLink    `json:"sharedRules,omitempty"`
	Unread        []MemoryUnread      `json:"unread,omitempty"`
}

type MemoryUnread struct {
	Code           string `json:"code"`
	Project        string `json:"project"`
	Files          int    `json:"files,omitempty"`
	RefusedFiles   int    `json:"refusedFiles,omitempty"`
	File           string `json:"file,omitempty"`
	RecordsLeftOut bool   `json:"recordsLeftOut"`
	Text           string `json:"text"`
}

type IndexEntry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Line  string `json:"line"`
}

type MemoryRecall struct {
	SchemaVersion int            `json:"schemaVersion"`
	Query         string         `json:"query"`
	Results       []RecallResult `json:"results"`
	Omitted       int            `json:"omitted"`
	Unread        []MemoryUnread `json:"unread,omitempty"`
}

type RecallResult struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Kind       string    `json:"kind"`
	Status     string    `json:"status"`
	Summary    string    `json:"summary"`
	File       string    `json:"file"`
	RecordedAt time.Time `json:"recordedAt"`
}

type MemoryDue struct {
	SchemaVersion int       `json:"schemaVersion"`
	ReadAt        time.Time `json:"readAt"`
	Items         []DueItem `json:"items"`
	Omitted       int       `json:"omitted"`
}

type DueItem struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	State   string     `json:"state"`
	Label   string     `json:"label"`
	Trigger string     `json:"trigger"`
	FiredAt *time.Time `json:"firedAt,omitempty"`
	Actions []string   `json:"actions"`
}

type MemoryDecisions struct {
	SchemaVersion int            `json:"schemaVersion"`
	Items         []DecisionItem `json:"items"`
	Omitted       int            `json:"omitted"`
	Unread        []MemoryUnread `json:"unread,omitempty"`
}

type DecisionItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	DecidedAt time.Time `json:"decidedAt"`
}

type MemoryRecord struct {
	SchemaVersion int         `json:"schemaVersion"`
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	Status        string      `json:"status"`
	Title         string      `json:"title"`
	Claim         string      `json:"claim"`
	Words         string      `json:"words,omitempty"`
	SharedRules   bool        `json:"sharedRules,omitempty"`
	Provenance    Provenance  `json:"provenance"`
	Supersedes    []RecordRef `json:"supersedes"`
	SupersededBy  []RecordRef `json:"supersededBy"`
	Related       []RecordRef `json:"related"`
}

type Provenance struct {
	Source     string    `json:"source"`
	RecordedAt time.Time `json:"recordedAt"`
	By         string    `json:"by"`
	File       string    `json:"file"`
	Digest     string    `json:"digest"`
}

type RecordRef struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
}

type WorkPart struct {
	Availability      string     `json:"availability"`
	Usage             string     `json:"usage"`
	PullRequests      string     `json:"pullRequests"`
	QuietAfterSeconds int64      `json:"quietAfterSeconds,omitempty"`
	Items             []WorkItem `json:"items"`
}

type WorkItem struct {
	Loop         string     `json:"loop"`
	Group        string     `json:"group,omitempty"`
	GroupLabel   string     `json:"groupLabel,omitempty"`
	LastActiveAt *time.Time `json:"lastActiveAt,omitempty"`
	Quiet        bool       `json:"quiet,omitempty"`
	Lanes        []WorkLane `json:"lanes"`
	Omitted      int        `json:"omitted"`
}

type WorkLane struct {
	OrganizeKey string      `json:"organizeKey,omitempty"`
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Name        string      `json:"name"`
	Harness     string      `json:"harness"`
	State       string      `json:"state"`
	Phrase      string      `json:"phrase"`
	Outcome     string      `json:"outcome,omitempty"`
	ErrorClass  string      `json:"errorClass,omitempty"`
	StartedAt   *time.Time  `json:"startedAt,omitempty"`
	SettledAt   *time.Time  `json:"settledAt,omitempty"`
	LastAt      *time.Time  `json:"lastAt,omitempty"`
	LastBasis   string      `json:"lastBasis,omitempty"`
	Stale       bool        `json:"stale,omitempty"`
	Quiet       bool        `json:"quiet,omitempty"`
	Reason      string      `json:"reason,omitempty"`
	SessionID   string      `json:"sessionId,omitempty"`
	SessionHome string      `json:"sessionHome,omitempty"`
	Resume      *LaneResume `json:"resume,omitempty"`
}

type LaneResume struct {
	Command string `json:"command"`
	Note    string `json:"note,omitempty"`
}

type WorkBackend interface {
	WorkLane(ctx context.Context, loop, lane string) (json.RawMessage, error)
	WorkReport(ctx context.Context, loop, lane string) (json.RawMessage, error)
}

type LaneFile struct {
	State  string `json:"state"`
	File   string `json:"file"`
	Bytes  int64  `json:"bytes,omitempty"`
	Digest string `json:"digest,omitempty"`
}

type LaneCheckpointMeta struct {
	AtTurnBoundary    bool       `json:"atTurnBoundary"`
	BoundaryReason    string     `json:"boundaryReason,omitempty"`
	SuggestCheckpoint bool       `json:"suggestCheckpoint,omitempty"`
	SuggestReason     string     `json:"suggestReason,omitempty"`
	ReserveStatus     string     `json:"reserveStatus,omitempty"`
	ReservePercent    int        `json:"reservePercent,omitempty"`
	LastCheckpointID  string     `json:"lastCheckpointId,omitempty"`
	LastCheckpointAt  *time.Time `json:"lastCheckpointAt,omitempty"`
}

type LaneDoc struct {
	SchemaVersion int                 `json:"schemaVersion"`
	ReadAt        time.Time           `json:"readAt"`
	Loop          string              `json:"loop"`
	Lane          WorkLane            `json:"lane"`
	Brief         LaneFile            `json:"brief"`
	Report        LaneFile            `json:"report"`
	Transcript    LaneFile            `json:"transcript"`
	Checkpoint    *LaneCheckpointMeta `json:"checkpoint,omitempty"`
}

type LaneReport struct {
	SchemaVersion int       `json:"schemaVersion"`
	ReadAt        time.Time `json:"readAt"`
	Loop          string    `json:"loop"`
	Lane          string    `json:"lane"`
	File          string    `json:"file"`
	Bytes         int64     `json:"bytes"`
	Truncated     bool      `json:"truncated"`
	Text          string    `json:"text"`
}

type WorkNewPrepareRequest struct {
	Kind   string `json:"kind,omitempty"`
	Parent string `json:"parent"`
	ID     string `json:"id,omitempty"`
	Repo   string `json:"repo"`
	Base   string `json:"base,omitempty"`
	Branch string `json:"branch"`
	Route  string `json:"route,omitempty"`
	Brief  string `json:"brief"`
}

type WorkNewConfirmRequest struct {
	Action               string `json:"action,omitempty"`
	ConfirmStrongerRoute bool   `json:"confirmStrongerRoute,omitempty"`
}

type WorkCaps struct {
	Running   int `json:"running"`
	MaxActive int `json:"maxActive"`
	Today     int `json:"today"`
	MaxPerDay int `json:"maxPerDay"`
}

type WorkNewPreview struct {
	Action               string       `json:"action"`
	Key                  string       `json:"key"`
	Title                string       `json:"title"`
	Lines                [][]TextPart `json:"lines"`
	Confirm              string       `json:"confirm"`
	Form                 string       `json:"form"`
	ExpiresAt            time.Time    `json:"expiresAt"`
	Kind                 string       `json:"kind"`
	Parent               string       `json:"parent"`
	ParentName           string       `json:"parentName"`
	ID                   string       `json:"id"`
	Route                string       `json:"route"`
	RouteModel           string       `json:"routeModel,omitempty"`
	RouteEffort          string       `json:"routeEffort,omitempty"`
	RouteSource          string       `json:"routeSource"`
	Branch               string       `json:"branch"`
	Base                 string       `json:"base"`
	BriefDigest          string       `json:"briefDigest"`
	Caps                 WorkCaps     `json:"caps"`
	StrongerRoute        bool         `json:"strongerRoute"`
	StrongerRouteWarning string       `json:"strongerRouteWarning,omitempty"`
	Warnings             []string     `json:"warnings,omitempty"`
}

type WorkNewResult struct {
	Outcome string    `json:"outcome"`
	Text    string    `json:"text"`
	Field   string    `json:"field,omitempty"`
	Retry   bool      `json:"retry,omitempty"`
	Lane    *WorkLane `json:"lane,omitempty"`
}

type WorkNewRepository struct {
	Path           string   `json:"path"`
	Name           string   `json:"name"`
	DefaultBase    string   `json:"defaultBase"`
	Current        string   `json:"current,omitempty"`
	Bases          []string `json:"bases"`
	BasesTruncated bool     `json:"basesTruncated,omitempty"`
	Unreadable     string   `json:"unreadable,omitempty"`
}

type WorkNewLaneCaps struct {
	Enabled   bool `json:"enabled"`
	Running   int  `json:"running"`
	MaxActive int  `json:"maxActive"`
	Today     int  `json:"today"`
	MaxPerDay int  `json:"maxPerDay"`
}

type WorkNewOptions struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Parent        string              `json:"parent"`
	Repositories  []WorkNewRepository `json:"repositories"`
	Lanes         *WorkNewLaneCaps    `json:"lanes,omitempty"`
	Hold          string              `json:"hold,omitempty"`
}

type WorkNewReply struct {
	SchemaVersion int             `json:"schemaVersion"`
	Preview       *WorkNewPreview `json:"preview,omitempty"`
	Result        *WorkNewResult  `json:"result,omitempty"`
}

type WorkNewCoordinatorRoute struct {
	ID      string `json:"id"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
	Account string `json:"account,omitempty"`
}

type WorkNewCoordinatorModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type WorkNewCoordinatorAccount struct {
	ID            string                    `json:"id"`
	Name          string                    `json:"name"`
	Provider      string                    `json:"provider"`
	Models        []WorkNewCoordinatorModel `json:"models"`
	DefaultModel  string                    `json:"defaultModel"`
	Efforts       []string                  `json:"efforts"`
	DefaultEffort string                    `json:"defaultEffort"`
}

type WorkNewCoordinatorUnavailableAccount struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type WorkNewCoordinatorPeer struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type WorkNewCoordinatorProject struct {
	Path         string   `json:"path"`
	Slug         string   `json:"slug"`
	Agreement    string   `json:"agreement"`
	Preset       string   `json:"preset,omitempty"`
	Coordinators []string `json:"coordinators"`
}

type WorkNewCoordinatorCaps struct {
	Today     int `json:"today"`
	MaxPerDay int `json:"maxPerDay"`
}

type WorkNewCoordinatorOptions struct {
	SchemaVersion       int                                    `json:"schemaVersion"`
	Projects            []WorkNewCoordinatorProject            `json:"projects"`
	Routes              []WorkNewCoordinatorRoute              `json:"routes"`
	Accounts            []WorkNewCoordinatorAccount            `json:"accounts,omitzero"`
	UnavailableAccounts []WorkNewCoordinatorUnavailableAccount `json:"unavailableAccounts,omitzero"`
	Peers               []WorkNewCoordinatorPeer               `json:"peers"`
	Telegram            bool                                   `json:"telegram"`
	Report              string                                 `json:"report"`
	Presets             []string                               `json:"presets"`
	Launches            WorkNewCoordinatorCaps                 `json:"launches"`
	Hold                string                                 `json:"hold,omitempty"`
}

type WorkNewCoordinatorPrepareRequest struct {
	Project    string   `json:"project"`
	Route      string   `json:"route"`
	Account    string   `json:"account,omitempty"`
	Model      string   `json:"model,omitempty"`
	Effort     string   `json:"effort,omitempty"`
	Agreement  string   `json:"agreement"`
	Goal       string   `json:"goal"`
	Lanes      bool     `json:"lanes"`
	TalksTo    []string `json:"talksTo"`
	Report     string   `json:"report"`
	Toolchains []string `json:"toolchains"`
	Slice      string   `json:"slice"`
}

type WorkNewCoordinatorConfirmRequest struct {
	Action string `json:"action"`
}

type WorkNewCoordinatorPreview struct {
	Action       string                 `json:"action"`
	Title        string                 `json:"title"`
	Lines        [][]TextPart           `json:"lines"`
	FirstMessage string                 `json:"firstMessage"`
	Confirm      string                 `json:"confirm"`
	Form         string                 `json:"form"`
	ExpiresAt    time.Time              `json:"expiresAt"`
	Loop         string                 `json:"loop"`
	Name         string                 `json:"name"`
	Project      string                 `json:"project"`
	Route        string                 `json:"route"`
	Account      string                 `json:"account,omitempty"`
	Model        string                 `json:"model,omitempty"`
	Effort       string                 `json:"effort,omitempty"`
	Base         string                 `json:"base"`
	BaseCommit   string                 `json:"baseCommit"`
	BaseAt       time.Time              `json:"baseAt"`
	Worktree     string                 `json:"worktree"`
	Commands     []string               `json:"commands"`
	CommandPaths []string               `json:"commandPaths"`
	Writable     []string               `json:"writable"`
	Agreement    string                 `json:"agreement"`
	Report       string                 `json:"report"`
	TalksTo      []string               `json:"talksTo"`
	Lanes        bool                   `json:"lanes"`
	Launches     WorkNewCoordinatorCaps `json:"launches"`
}

type WorkNewCoordinatorResult struct {
	Outcome string `json:"outcome"`
	Text    string `json:"text"`
	Field   string `json:"field,omitempty"`
	Retry   bool   `json:"retry,omitempty"`
	Loop    string `json:"loop,omitempty"`
}

type WorkNewCoordinatorReply struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Preview       *WorkNewCoordinatorPreview `json:"preview,omitempty"`
	Result        *WorkNewCoordinatorResult  `json:"result,omitempty"`
}

type WorkPermissionOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type WorkEvent struct {
	Version    int                    `json:"version"`
	Seq        int64                  `json:"seq"`
	At         time.Time              `json:"at"`
	Provider   string                 `json:"provider"`
	TurnID     string                 `json:"turnId,omitempty"`
	Kind       string                 `json:"kind"`
	Text       string                 `json:"text,omitempty"`
	ToolCallID string                 `json:"toolCallId,omitempty"`
	ToolName   string                 `json:"toolName,omitempty"`
	ToolKind   string                 `json:"toolKind,omitempty"`
	Status     string                 `json:"status,omitempty"`
	Summary    string                 `json:"summary,omitempty"`
	Payload    string                 `json:"payload,omitempty"`
	IsError    bool                   `json:"isError,omitempty"`
	StopReason string                 `json:"stopReason,omitempty"`
	RequestID  string                 `json:"requestId,omitempty"`
	Risk       string                 `json:"risk,omitempty"`
	Options    []WorkPermissionOption `json:"options,omitempty"`
	Digest     string                 `json:"digest,omitempty"`
	Decision   string                 `json:"decision,omitempty"`
	OptionID   string                 `json:"optionId,omitempty"`
	By         string                 `json:"by,omitempty"`
	Reason     string                 `json:"reason,omitempty"`
	Raw        string                 `json:"raw,omitempty"`
}

type WorkPendingItem struct {
	RequestID  string                 `json:"requestId"`
	Kind       string                 `json:"kind"`
	Seq        int64                  `json:"seq"`
	At         time.Time              `json:"at"`
	ToolCallID string                 `json:"toolCallId,omitempty"`
	ToolName   string                 `json:"toolName,omitempty"`
	ToolKind   string                 `json:"toolKind,omitempty"`
	Summary    string                 `json:"summary"`
	Risk       string                 `json:"risk"`
	Options    []WorkPermissionOption `json:"options,omitempty"`
	Digest     string                 `json:"digest"`
}

type LaneEventsDoc struct {
	SchemaVersion int               `json:"schemaVersion"`
	ReadAt        time.Time         `json:"readAt"`
	Loop          string            `json:"loop"`
	Lane          string            `json:"lane"`
	EventsVersion int               `json:"eventsVersion"`
	Events        []WorkEvent       `json:"events"`
	LastSeq       int64             `json:"lastSeq"`
	HasMore       bool              `json:"hasMore"`
	Pending       []WorkPendingItem `json:"pending"`
}

type WorkActionPrepareRequest struct {
	Action    string `json:"action"`
	RequestID string `json:"requestId,omitempty"`
	OptionID  string `json:"optionId,omitempty"`
	Text      string `json:"text,omitempty"`
}

type WorkActionConfirmRequest struct {
	Action     string          `json:"action"`
	Form       string          `json:"form"`
	Challenge  string          `json:"challenge,omitempty"`
	Credential json.RawMessage `json:"credential,omitempty"`
}

type WorkActionPreview struct {
	Action    string    `json:"action"`
	Loop      string    `json:"loop"`
	Lane      string    `json:"lane"`
	RequestID string    `json:"requestId,omitempty"`
	OptionID  string    `json:"optionId,omitempty"`
	Risk      string    `json:"risk,omitempty"`
	Elevated  bool      `json:"elevated,omitempty"`
	Summary   string    `json:"summary"`
	Digest    string    `json:"digest"`
	Form      string    `json:"form"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type WorkActionResult struct {
	Outcome string `json:"outcome"`
	Text    string `json:"text"`
	Retry   bool   `json:"retry,omitempty"`
	Seq     int64  `json:"seq,omitempty"`
}

type WorkActionReply struct {
	Preview   *WorkActionPreview `json:"preview,omitempty"`
	Result    *WorkActionResult  `json:"result,omitempty"`
	Form      string             `json:"form,omitempty"`
	Passkey   bool               `json:"passkey,omitempty"`
	Challenge string             `json:"challenge,omitempty"`
	Options   any                `json:"options,omitempty"`
}

type LaneHeader struct {
	Provider          string     `json:"provider"`
	ProviderName      string     `json:"providerName"`
	Route             string     `json:"route,omitempty"`
	Model             string     `json:"model,omitempty"`
	Effort            string     `json:"effort,omitempty"`
	AccountID         string     `json:"accountId,omitempty"`
	AccountLabel      string     `json:"accountLabel,omitempty"`
	QuotaState        string     `json:"quotaState"`
	QuotaText         string     `json:"quotaText,omitempty"`
	Freshness         string     `json:"freshness,omitempty"`
	ObservedAt        *time.Time `json:"observedAt,omitempty"`
	ReservePercent    int        `json:"reservePercent,omitempty"`
	ReserveStatus     string     `json:"reserveStatus"`
	SuggestCheckpoint bool       `json:"suggestCheckpoint,omitempty"`
	SuggestReason     string     `json:"suggestReason,omitempty"`
	Windows           []Window   `json:"windows"`
}

type LanePRChecks struct {
	Summary      string `json:"summary"`
	Completeness string `json:"completeness,omitempty"`
	Passed       int    `json:"passed"`
	Failed       int    `json:"failed"`
	Running      int    `json:"running"`
	Unknown      int    `json:"unknown"`
	Total        int    `json:"total"`
}

type LanePR struct {
	Status         string        `json:"status"`
	Repo           string        `json:"repo,omitempty"`
	Number         int           `json:"number,omitempty"`
	URL            string        `json:"url,omitempty"`
	PRState        string        `json:"prState,omitempty"`
	Draft          *bool         `json:"draft,omitempty"`
	Mergeable      string        `json:"mergeable,omitempty"`
	MergeState     string        `json:"mergeState,omitempty"`
	ReviewDecision string        `json:"reviewDecision,omitempty"`
	Freshness      string        `json:"freshness,omitempty"`
	ObservedAt     *time.Time    `json:"observedAt,omitempty"`
	Checks         *LanePRChecks `json:"checks,omitempty"`
}

type LaneDiffFile struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Binary    bool   `json:"binary,omitempty"`
}

type LaneDiffDoc struct {
	SchemaVersion  int            `json:"schemaVersion"`
	ReadAt         time.Time      `json:"readAt"`
	Loop           string         `json:"loop"`
	Lane           string         `json:"lane"`
	Header         LaneHeader     `json:"header"`
	Branch         string         `json:"branch"`
	Detached       bool           `json:"detached,omitempty"`
	Base           string         `json:"base"`
	BaseResolved   bool           `json:"baseResolved"`
	Ahead          int            `json:"ahead"`
	Behind         int            `json:"behind"`
	Dirty          bool           `json:"dirty"`
	StagedFiles    int            `json:"stagedFiles"`
	UnstagedFiles  int            `json:"unstagedFiles"`
	UntrackedFiles int            `json:"untrackedFiles"`
	Files          []LaneDiffFile `json:"files"`
	OmittedFiles   int            `json:"omittedFiles,omitempty"`
	FilesTruncated bool           `json:"filesTruncated,omitempty"`
	Diff           string         `json:"diff"`
	DiffBytes      int            `json:"diffBytes"`
	DiffLines      int            `json:"diffLines"`
	Truncated      bool           `json:"truncated"`
	DiffError      string         `json:"diffError,omitempty"`
	PR             LanePR         `json:"pr"`
}

type WorkCheckpointTurnBoundary struct {
	Clean              bool   `json:"clean"`
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastEventSeq       int64  `json:"lastEventSeq"`
	LastTurnStopReason string `json:"lastTurnStopReason,omitempty"`
	EventCount         int    `json:"eventCount"`
}

type WorkCheckpointRouteSummary struct {
	Route        string `json:"route"`
	Source       string `json:"source,omitempty"`
	Provider     string `json:"provider,omitempty"`
	ProviderName string `json:"providerName,omitempty"`
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	AccountID    string `json:"accountId,omitempty"`
	AccountLabel string `json:"accountLabel,omitempty"`
}

type WorkCheckpointEventSummary struct {
	Seq     int64     `json:"seq"`
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Summary string    `json:"summary"`
}

type WorkCheckpointDiffSummary struct {
	Available      bool           `json:"available"`
	Branch         string         `json:"branch,omitempty"`
	Base           string         `json:"base,omitempty"`
	Ahead          int            `json:"ahead"`
	Behind         int            `json:"behind"`
	Dirty          bool           `json:"dirty"`
	StagedFiles    int            `json:"stagedFiles"`
	UnstagedFiles  int            `json:"unstagedFiles"`
	UntrackedFiles int            `json:"untrackedFiles"`
	Additions      int            `json:"additions"`
	Deletions      int            `json:"deletions"`
	Files          []LaneDiffFile `json:"files"`
	OmittedFiles   int            `json:"omittedFiles,omitempty"`
	Error          string         `json:"error,omitempty"`
}

type WorkCheckpointCortexPointer struct {
	Configured bool   `json:"configured"`
	Project    string `json:"project,omitempty"`
	IndexFile  string `json:"indexFile,omitempty"`
	RecallHint string `json:"recallHint,omitempty"`
}

type WorkCheckpointPacket struct {
	Version      int                          `json:"version"`
	ID           string                       `json:"id"`
	CreatedAt    time.Time                    `json:"createdAt"`
	Loop         string                       `json:"loop"`
	Lane         string                       `json:"lane"`
	Source       WorkCheckpointRouteSummary   `json:"source"`
	Destination  WorkCheckpointRouteSummary   `json:"destination"`
	Note         string                       `json:"note,omitempty"`
	TurnBoundary WorkCheckpointTurnBoundary   `json:"turnBoundary"`
	RecentEvents []WorkCheckpointEventSummary `json:"recentEvents"`
	Diff         WorkCheckpointDiffSummary    `json:"diff"`
	Cortex       WorkCheckpointCortexPointer  `json:"cortex"`
	CarryOver    []string                     `json:"carryOver"`
	SummaryText  string                       `json:"summaryText"`
	Digest       string                       `json:"digest"`
}

type WorkCheckpointPrepareRequest struct {
	Route           string `json:"route"`
	Note            string `json:"note,omitempty"`
	SpawnSuccessor  bool   `json:"spawnSuccessor,omitempty"`
	SuccessorID     string `json:"successorId,omitempty"`
	SuccessorBranch string `json:"successorBranch,omitempty"`
}

type WorkCheckpointConfirmRequest struct {
	Form                 string          `json:"form"`
	ConfirmStrongerRoute bool            `json:"confirmStrongerRoute,omitempty"`
	Challenge            string          `json:"challenge,omitempty"`
	Credential           json.RawMessage `json:"credential,omitempty"`
}

type WorkCheckpointPreview struct {
	Action               string               `json:"action"`
	Loop                 string               `json:"loop"`
	Lane                 string               `json:"lane"`
	Elevated             bool                 `json:"elevated"`
	Summary              string               `json:"summary"`
	Digest               string               `json:"digest"`
	Form                 string               `json:"form"`
	ExpiresAt            time.Time            `json:"expiresAt"`
	SpawnSuccessor       bool                 `json:"spawnSuccessor,omitempty"`
	SuccessorID          string               `json:"successorId,omitempty"`
	SuccessorBranch      string               `json:"successorBranch,omitempty"`
	StrongerRoute        bool                 `json:"strongerRoute,omitempty"`
	StrongerRouteWarning string               `json:"strongerRouteWarning,omitempty"`
	Packet               WorkCheckpointPacket `json:"packet"`
}

type WorkCheckpointResult struct {
	Outcome       string    `json:"outcome"`
	Text          string    `json:"text"`
	Retry         bool      `json:"retry,omitempty"`
	CheckpointID  string    `json:"checkpointId,omitempty"`
	Digest        string    `json:"digest,omitempty"`
	Seq           int64     `json:"seq,omitempty"`
	Status        string    `json:"status,omitempty"`
	SuccessorLane *WorkLane `json:"successorLane,omitempty"`
}

type WorkCheckpointReply struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Preview       *WorkCheckpointPreview `json:"preview,omitempty"`
	Result        *WorkCheckpointResult  `json:"result,omitempty"`
	Form          string                 `json:"form,omitempty"`
	Passkey       bool                   `json:"passkey,omitempty"`
	Challenge     string                 `json:"challenge,omitempty"`
	Options       any                    `json:"options,omitempty"`
}

type SchedulesBackend interface {
	Schedules(ctx context.Context, identifiers bool) (json.RawMessage, error)
}

type ScheduleCaps struct {
	MaxConcurrent     int  `json:"maxConcurrent"`
	MinSpacingMinutes int  `json:"minSpacingMinutes"`
	MaxPerDay         int  `json:"maxPerDay"`
	RunningOnDevice   bool `json:"runningOnDevice"`
}

type ScheduleTrigger struct {
	Kind     string     `json:"kind"`
	Cron     string     `json:"cron,omitempty"`
	Timezone string     `json:"timezone,omitempty"`
	Every    string     `json:"every,omitempty"`
	Anchor   *time.Time `json:"anchor,omitempty"`
	Summary  string     `json:"summary"`
}

type ScheduleTarget struct {
	Route        string `json:"route,omitempty"`
	Provider     string `json:"provider,omitempty"`
	ProviderName string `json:"providerName,omitempty"`
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	Workdir      string `json:"workdir,omitempty"`
	PromptFile   string `json:"promptFile,omitempty"`
	Loop         string `json:"loop,omitempty"`
}

type ScheduleRun struct {
	ID                string     `json:"id,omitempty"`
	Kind              string     `json:"kind"`
	State             string     `json:"state"`
	Reason            string     `json:"reason,omitempty"`
	Slot              *time.Time `json:"slot,omitempty"`
	RecordedAt        time.Time  `json:"recordedAt"`
	StartedAt         *time.Time `json:"startedAt,omitempty"`
	EndedAt           *time.Time `json:"endedAt,omitempty"`
	ExitCode          *int       `json:"exitCode,omitempty"`
	ErrorClass        string     `json:"errorClass,omitempty"`
	ReconciledOutcome string     `json:"reconciledOutcome,omitempty"`
}

type ScheduleHold struct {
	State        string     `json:"state"`
	Reason       string     `json:"reason,omitempty"`
	OccurrenceID string     `json:"occurrenceId,omitempty"`
	RecordedAt   *time.Time `json:"recordedAt,omitempty"`
	Action       string     `json:"action,omitempty"`
}

type ScheduleItemCaps struct {
	RunsLast24h int  `json:"runsLast24h"`
	MaxPerDay   int  `json:"maxPerDay"`
	AtDailyCap  bool `json:"atDailyCap"`
}

type ScheduleItem struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Enabled         bool             `json:"enabled"`
	State           string           `json:"state"`
	Revision        string           `json:"revision"`
	CurrentRevision string           `json:"currentRevision,omitempty"`
	EnabledRevision string           `json:"enabledRevision,omitempty"`
	RevisionChanged bool             `json:"revisionChanged,omitempty"`
	EnabledAt       *time.Time       `json:"enabledAt,omitempty"`
	CreatedAt       time.Time        `json:"createdAt"`
	Missed          string           `json:"missed"`
	Timeout         string           `json:"timeout"`
	Trigger         ScheduleTrigger  `json:"trigger"`
	NextRunAt       *time.Time       `json:"nextRunAt,omitempty"`
	NextRunBasis    string           `json:"nextRunBasis"`
	NextRuns        []time.Time      `json:"nextRuns,omitempty"`
	LastRun         *ScheduleRun     `json:"lastRun,omitempty"`
	Active          *ScheduleRun     `json:"active,omitempty"`
	Hold            *ScheduleHold    `json:"hold,omitempty"`
	Caps            ScheduleItemCaps `json:"caps"`
	Target          ScheduleTarget   `json:"target"`
	DefinitionError string           `json:"definitionError,omitempty"`
	Can             []string         `json:"can"`
}

type SchedulesDoc struct {
	SchemaVersion int            `json:"schemaVersion"`
	ReadAt        time.Time      `json:"readAt"`
	Identifiers   bool           `json:"identifiers"`
	Executor      string         `json:"executor"`
	LastPass      *time.Time     `json:"lastPass,omitempty"`
	Caps          ScheduleCaps   `json:"caps"`
	Schedules     []ScheduleItem `json:"schedules"`
	Omitted       int            `json:"omitted"`
}

type ScheduleActionRequest struct {
	Action   string `json:"action"`
	ID       string `json:"id"`
	Revision string `json:"revision,omitempty"`
}

type ScheduleAddRoute struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	ProviderName string `json:"providerName"`
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	Account      string `json:"account,omitempty"`
}

type ScheduleAddUnavailableRoute struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type ScheduleAddFolder struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type ScheduleAddLimits struct {
	NameLength        int      `json:"nameLength"`
	PromptBytes       int      `json:"promptBytes"`
	MinTimeout        string   `json:"minTimeout"`
	MaxTimeout        string   `json:"maxTimeout"`
	DefaultTimeout    string   `json:"defaultTimeout"`
	Missed            []string `json:"missed"`
	DefaultMissed     string   `json:"defaultMissed"`
	MinSpacingMinutes int      `json:"minSpacingMinutes"`
	MaxPerDay         int      `json:"maxPerDay"`
	MaxConcurrent     int      `json:"maxConcurrent"`
	MaxSchedules      int      `json:"maxSchedules"`
}

type ScheduleAddExecutor struct {
	State    string     `json:"state"`
	LastPass *time.Time `json:"lastPass,omitempty"`
	Text     string     `json:"text"`
	Command  string     `json:"command"`
}

type ScheduleAddProblem struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type ScheduleAddOptions struct {
	SchemaVersion     int                           `json:"schemaVersion"`
	Routes            []ScheduleAddRoute            `json:"routes"`
	UnavailableRoutes []ScheduleAddUnavailableRoute `json:"unavailableRoutes"`
	Folders           []ScheduleAddFolder           `json:"folders"`
	Limits            ScheduleAddLimits             `json:"limits"`
	Executor          *ScheduleAddExecutor          `json:"executor,omitempty"`
	Problem           *ScheduleAddProblem           `json:"problem,omitempty"`
}

type ScheduleAddTrigger struct {
	Kind     string     `json:"kind"`
	Cron     string     `json:"cron,omitempty"`
	Timezone string     `json:"timezone,omitempty"`
	Every    string     `json:"every,omitempty"`
	Anchor   *time.Time `json:"anchor,omitempty"`
}

type ScheduleAddPrepareRequest struct {
	Name       string             `json:"name"`
	Route      string             `json:"route"`
	Workdir    string             `json:"workdir"`
	PromptText string             `json:"promptText,omitempty"`
	PromptFile string             `json:"promptFile,omitempty"`
	Trigger    ScheduleAddTrigger `json:"trigger"`
	Missed     string             `json:"missed,omitempty"`
	Timeout    string             `json:"timeout,omitempty"`
}

type ScheduleAddConfirmRequest struct {
	Action string `json:"action"`
	ID     string `json:"id"`
}

type ScheduleAddPrompt struct {
	Source string `json:"source"`
	Text   string `json:"text,omitempty"`
	File   string `json:"file"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type ScheduleAddCaps struct {
	MaxConcurrent     int `json:"maxConcurrent"`
	MinSpacingMinutes int `json:"minSpacingMinutes"`
	MaxPerDay         int `json:"maxPerDay"`
}

type ScheduleAddPreview struct {
	Action    string              `json:"action"`
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Lines     [][]TextPart        `json:"lines"`
	Caveats   []int               `json:"caveats,omitempty"`
	Confirm   string              `json:"confirm"`
	Form      string              `json:"form"`
	ExpiresAt time.Time           `json:"expiresAt"`
	Name      string              `json:"name"`
	Route     ScheduleAddRoute    `json:"route"`
	Workdir   string              `json:"workdir"`
	Prompt    ScheduleAddPrompt   `json:"prompt"`
	Trigger   ScheduleTrigger     `json:"trigger"`
	NextRuns  []time.Time         `json:"nextRuns"`
	Missed    string              `json:"missed"`
	Timeout   string              `json:"timeout"`
	Caps      ScheduleAddCaps     `json:"caps"`
	Revision  string              `json:"revision"`
	Enabled   bool                `json:"enabled"`
	Executor  ScheduleAddExecutor `json:"executor"`
}

type ScheduleAddResult struct {
	Outcome  string               `json:"outcome"`
	Code     string               `json:"code"`
	Text     string               `json:"text"`
	Field    string               `json:"field,omitempty"`
	Retry    bool                 `json:"retry,omitempty"`
	ID       string               `json:"id,omitempty"`
	Revision string               `json:"revision,omitempty"`
	Executor *ScheduleAddExecutor `json:"executor,omitempty"`
}

type ScheduleAddReply struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Preview       *ScheduleAddPreview `json:"preview,omitempty"`
	Result        *ScheduleAddResult  `json:"result,omitempty"`
}

type SettingsBackend interface {
	Settings(ctx context.Context, identifiers bool) (json.RawMessage, error)
}

type NotificationMenuState struct {
	Notifying     bool       `json:"notifying"`
	LastRunningAt *time.Time `json:"lastRunningAt,omitempty"`
}

type NotificationKind struct {
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Enabled   bool   `json:"enabled"`
	DefaultOn bool   `json:"defaultOn"`
}

type NotificationChannel struct {
	Name    string   `json:"name"`
	Preset  string   `json:"preset"`
	Scheme  string   `json:"scheme,omitempty"`
	Scope   string   `json:"scope"`
	Loop    string   `json:"loop,omitempty"`
	Mode    string   `json:"mode,omitempty"`
	Enabled bool     `json:"enabled"`
	Events  []string `json:"events"`
}

type NotificationSummary struct {
	Browser  bool                  `json:"browser"`
	Quiet    bool                  `json:"quiet"`
	Menu     NotificationMenuState `json:"menu"`
	Kinds    []NotificationKind    `json:"kinds"`
	Channels []NotificationChannel `json:"channels"`
	Omitted  int                   `json:"omitted,omitempty"`
	Problem  string                `json:"problem,omitempty"`
}

type IdentifiersSettings struct {
	Shown           bool     `json:"shown"`
	DefaultShown    bool     `json:"defaultShown"`
	CanRequest      bool     `json:"canRequest"`
	QueryParam      string   `json:"queryParam,omitempty"`
	AppliesTo       []string `json:"appliesTo"`
	WithheldSummary string   `json:"withheldSummary"`
}

type SettingsDoc struct {
	SchemaVersion int                 `json:"schemaVersion"`
	ReadAt        time.Time           `json:"readAt"`
	Remote        bool                `json:"remote,omitempty"`
	CanEdit       bool                `json:"canEdit"`
	Host          HostNotice          `json:"host"`
	Notifications NotificationSummary `json:"notifications"`
	Identifiers   IdentifiersSettings `json:"identifiers"`
	MenuLogin     *MenuLoginSettings  `json:"menuLogin,omitempty"`
}

type MenuLoginSettings struct {
	Offered      bool   `json:"offered"`
	StartAtLogin bool   `json:"startAtLogin"`
	Asked        bool   `json:"asked"`
	Problem      string `json:"problem,omitempty"`
	CanTurnOff   bool   `json:"canTurnOff,omitempty"`
}

type SettingsActionRequest struct {
	Action  string `json:"action"`
	Kind    string `json:"kind,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

type RoutesBackend interface {
	Routes(ctx context.Context, identifiers bool) (json.RawMessage, error)
}

type RouteTimingChange struct {
	At      *time.Time `json:"at,omitempty"`
	By      string     `json:"by,omitempty"`
	Action  string     `json:"action,omitempty"`
	Summary string     `json:"summary,omitempty"`
}

type RouteTimingSwitch struct {
	State   string              `json:"state"`
	Off     bool                `json:"off"`
	Can     []string            `json:"can"`
	History []RouteTimingChange `json:"history"`
}

type StandardRoute struct {
	Rank         int      `json:"rank"`
	ID           string   `json:"id,omitempty"`
	Provider     string   `json:"provider"`
	ProviderName string   `json:"providerName"`
	Model        string   `json:"model"`
	Effort       string   `json:"effort,omitempty"`
	Group        string   `json:"group,omitempty"`
	Enter        string   `json:"enter"`
	Account      string   `json:"account,omitempty"`
	AccountLabel string   `json:"accountLabel,omitempty"`
	ProbeModel   string   `json:"probeModel,omitempty"`
	SwitchAt     *float64 `json:"switchAt,omitempty"`
	Disabled     bool     `json:"disabled"`
	StartsLane   *bool    `json:"startsLane,omitempty"`
}

type StandardRoutes struct {
	State             string          `json:"state"`
	Revision          string          `json:"revision,omitempty"`
	Problem           string          `json:"problem,omitempty"`
	DefaultRouteOrder bool            `json:"defaultRouteOrder"`
	Routes            []StandardRoute `json:"routes"`
	Followers         []string        `json:"followers"`
	Can               []string        `json:"can"`
	CanReason         string          `json:"canReason,omitempty"`
}

type LoopRouteRow struct {
	Rank         int      `json:"rank"`
	ID           string   `json:"id,omitempty"`
	Provider     string   `json:"provider"`
	ProviderName string   `json:"providerName"`
	Model        string   `json:"model,omitempty"`
	Effort       string   `json:"effort,omitempty"`
	Group        string   `json:"group,omitempty"`
	Enter        string   `json:"enter"`
	Source       string   `json:"source"`
	SwitchAt     *float64 `json:"switchAt,omitempty"`
	Current      bool     `json:"current"`
	NotInList    bool     `json:"notInList,omitempty"`
	Disabled     bool     `json:"disabled"`
	Healthy      bool     `json:"healthy"`
	StartsLane   *bool    `json:"startsLane,omitempty"`
}

type LoopSendAllowance struct {
	Configured bool  `json:"configured"`
	Used       int64 `json:"used"`
	Max        int64 `json:"max,omitempty"`
	Remaining  int64 `json:"remaining,omitempty"`
	Unreadable bool  `json:"unreadable,omitempty"`
}

type LoopTimingView struct {
	Switch            string              `json:"switch"`
	Own               string              `json:"own"`
	Active            bool                `json:"active"`
	ReservePercent    float64             `json:"reservePercent"`
	Reserve           string              `json:"reserve"`
	Changes           []RouteTimingChange `json:"changes"`
	ChangesUnreadable bool                `json:"changesUnreadable,omitempty"`
}

type SkippedRoute struct {
	ID     string `json:"id,omitempty"`
	Reason string `json:"reason"`
}

type LoopRoutes struct {
	Key                   string             `json:"key"`
	Name                  string             `json:"name"`
	Mode                  string             `json:"mode"`
	Revision              string             `json:"revision,omitempty"`
	Problem               string             `json:"problem,omitempty"`
	ListUnreadable        bool               `json:"listUnreadable,omitempty"`
	Handoff               string             `json:"handoff"`
	AllowsNewConversation bool               `json:"allowsNewConversation"`
	Current               string             `json:"current,omitempty"`
	First                 *LoopRouteRow      `json:"first,omitempty"`
	Routes                []LoopRouteRow     `json:"routes"`
	Skipped               []SkippedRoute     `json:"skipped"`
	Warnings              []string           `json:"warnings"`
	SendAllowance         *LoopSendAllowance `json:"sendAllowance,omitempty"`
	Timing                *LoopTimingView    `json:"timing,omitempty"`
	Can                   []string           `json:"can"`
	CanReason             string             `json:"canReason,omitempty"`
	AddReason             string             `json:"addReason,omitempty"`
}

type RouteAddAccount struct {
	Account      string   `json:"account"`
	Label        string   `json:"label"`
	Provider     string   `json:"provider"`
	ProviderName string   `json:"providerName"`
	Selection    string   `json:"selection"`
	Enter        []string `json:"enter"`
	Limit        string   `json:"limit,omitempty"`
}

type RouteAddEfforts struct {
	Provider string      `json:"provider"`
	Efforts  []string    `json:"efforts"`
	Models   []MoveModel `json:"models,omitempty"`
}

type RoutesDoc struct {
	SchemaVersion int               `json:"schemaVersion"`
	ReadAt        time.Time         `json:"readAt"`
	Identifiers   bool              `json:"identifiers"`
	TimingSwitch  RouteTimingSwitch `json:"timingSwitch"`
	Standard      StandardRoutes    `json:"standard"`
	AddAccounts   []RouteAddAccount `json:"addAccounts,omitempty"`
	AddOmitted    int               `json:"addAccountsOmitted,omitempty"`
	AddEfforts    []RouteAddEfforts `json:"addEfforts,omitempty"`
	Loops         []LoopRoutes      `json:"loops"`
	Omitted       int               `json:"omitted"`
}

type RoutePlanRung struct {
	ID            string   `json:"id,omitempty"`
	Rank          int      `json:"rank"`
	Primary       bool     `json:"primary"`
	Provider      string   `json:"provider"`
	AccountHandle string   `json:"accountHandle,omitempty"`
	AccountLabel  string   `json:"accountLabel,omitempty"`
	Group         string   `json:"group,omitempty"`
	Model         string   `json:"model,omitempty"`
	Effort        string   `json:"effort,omitempty"`
	Takeover      string   `json:"takeover"`
	Health        string   `json:"health"`
	Disabled      bool     `json:"disabled,omitempty"`
	SwitchAt      float64  `json:"switchAt,omitempty"`
	UsedPercent   *float64 `json:"usedPercent,omitempty"`
	Badge         string   `json:"badge"`
	BadgeTone     string   `json:"badgeTone"`
	BadgeLabel    string   `json:"badgeLabel"`
	Reachable     bool     `json:"reachable"`
	SkipReason    string   `json:"skipReason,omitempty"`
}

type RoutePlanArmed struct {
	State       string     `json:"state"`
	Label       string     `json:"label"`
	ReadyCount  int        `json:"readyCount"`
	TotalCount  int        `json:"totalCount"`
	BackupCount int        `json:"backupCount"`
	NeedsAction int        `json:"needsAction"`
	Reason      string     `json:"reason"`
	ResumesAt   *time.Time `json:"resumesAt,omitempty"`
}

type RoutePlanSimStep struct {
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	FromRank int    `json:"fromRank"`
	ToRank   int    `json:"toRank"`
	Action   string `json:"action"`
	Reason   string `json:"reason"`
	Label    string `json:"label"`
}

type RoutePlanSimulation struct {
	LimitedRanks []int              `json:"limitedRanks"`
	LimitedIDs   []string           `json:"limitedIds"`
	Steps        []RoutePlanSimStep `json:"steps"`
	Outcome      string             `json:"outcome"`
	WinnerID     string             `json:"winnerId,omitempty"`
	WinnerRank   int                `json:"winnerRank,omitempty"`
	ReturnsAt    *time.Time         `json:"returnsAt,omitempty"`
	Verdict      string             `json:"verdict"`
	FixHint      string             `json:"fixHint,omitempty"`
}

type RoutePlanResult struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Scope         string               `json:"scope"`
	LoopKey       string               `json:"loopKey,omitempty"`
	LoopName      string               `json:"loopName,omitempty"`
	UsesStandard  bool                 `json:"usesStandard,omitempty"`
	Revision      string               `json:"revision,omitempty"`
	Triggers      string               `json:"triggers"`
	Ladder        []RoutePlanRung      `json:"ladder"`
	Armed         RoutePlanArmed       `json:"armed"`
	Simulation    *RoutePlanSimulation `json:"simulation,omitempty"`
}

type RoutesPreviewDoc struct {
	SchemaVersion int             `json:"schemaVersion"`
	ReadAt        time.Time       `json:"readAt"`
	Identifiers   bool            `json:"identifiers"`
	Plan          RoutePlanResult `json:"plan"`
}

type RouteActionRequest struct {
	Action           string             `json:"action"`
	Loop             string             `json:"loop,omitempty"`
	ID               string             `json:"id,omitempty"`
	To               int                `json:"to,omitempty"`
	Order            []string           `json:"order,omitempty"`
	Disabled         []string           `json:"disabled,omitempty"`
	SwitchAt         map[string]float64 `json:"switchAt,omitempty"`
	ExpectedRevision string             `json:"expectedRevision,omitempty"`
	Allowance        *int64             `json:"allowance,omitempty"`
	Reserve          *int64             `json:"reserve,omitempty"`
	Account          string             `json:"account,omitempty"`
	Model            string             `json:"model,omitempty"`
	Effort           string             `json:"effort,omitempty"`
	Limit            string             `json:"limit,omitempty"`
	Behavior         string             `json:"behavior,omitempty"`
	NewConversation  bool               `json:"newConversation,omitempty"`
	At               int                `json:"at,omitempty"`
}

type ApprovalItem struct {
	Kind             string     `json:"kind"`
	Subkind          string     `json:"subkind"`
	ID               string     `json:"id,omitempty"`
	Key              string     `json:"key,omitempty"`
	Loop             string     `json:"loop"`
	Digest           string     `json:"digest"`
	Principal        string     `json:"principal,omitempty"`
	Generation       uint64     `json:"generation,omitempty"`
	Summary          string     `json:"summary"`
	ActionNote       string     `json:"actionNote,omitempty"`
	CreatedAt        *time.Time `json:"createdAt,omitempty"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	Grants           bool       `json:"grants"`
	RequiresPresence bool       `json:"requiresPresence"`
	Actions          []string   `json:"actions"`
	TargetLoop       string     `json:"targetLoop,omitempty"`
	TargetProvider   string     `json:"targetProvider,omitempty"`
	TargetThread     string     `json:"targetThread,omitempty"`
	RequestedBy      string     `json:"requestedBy,omitempty"`
	ArchiveNote      string     `json:"archiveNote,omitempty"`
}

type ApprovalsDoc struct {
	SchemaVersion     int            `json:"schemaVersion"`
	ReadAt            time.Time      `json:"readAt"`
	CanApprove        bool           `json:"canApprove"`
	CanGrant          bool           `json:"canGrant"`
	PresenceAvailable bool           `json:"presenceAvailable"`
	PresenceReason    string         `json:"presenceReason,omitempty"`
	Items             []ApprovalItem `json:"items"`
	Omitted           int            `json:"omitted,omitempty"`
}

type ApprovalRequest struct {
	Kind   string `json:"kind"`
	Action string `json:"action"`
	ID     string `json:"id,omitempty"`
	Key    string `json:"key,omitempty"`
	Digest string `json:"digest,omitempty"`
}
