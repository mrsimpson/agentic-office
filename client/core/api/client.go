package coreapi

import (
	"connectrpc.com/connect/v2"
	"context"
	"errors"
	"time"

	archivev1 "github.com/mrsimpson/agentic-office/hub/archive/api"
	documentv1 "github.com/mrsimpson/agentic-office/hub/documents/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	userv1 "github.com/mrsimpson/agentic-office/hub/identity/userapi"
	decisionv1 "github.com/mrsimpson/agentic-office/hub/records/decision/api"
	ingestv1 "github.com/mrsimpson/agentic-office/hub/records/ingest/api"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	notev1 "github.com/mrsimpson/agentic-office/hub/records/note/api"
	sessionactivityv1 "github.com/mrsimpson/agentic-office/hub/session/activityapi"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	"github.com/mrsimpson/agentic-office/hub/session/commandsapi/sessioncommandsv1connect"
	sessionlistv1 "github.com/mrsimpson/agentic-office/hub/session/listapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/sessionstreamv1connect"
	slidesv1 "github.com/mrsimpson/agentic-office/hub/slides/api"
	taskv1 "github.com/mrsimpson/agentic-office/hub/tasks/api"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
)

// Dial returns an authenticated client of the office hub for the key of cfg. It does not connect
// yet; the first call authenticates (rs-authenticate). It fails with ErrNoKey if the key file
// does not exist. The client core provides it; the wiring of the participant client hands it to
// the adapters.
type Dial func(cfg Config) (Client, error)

// ErrNoKey means that the key file does not exist.
var ErrNoKey = errors.New("no key file")

// ErrNoSession means that no session was given and none or several are joined.
var ErrNoSession = errors.New("no session")

// JoinOptions are the optional fields of a join.
type JoinOptions struct {
	// DisplayName is the name in this session. Empty means the registered name.
	DisplayName string
	// Captured is true if the participant's speech is transcribed (--mic).
	Captured bool
}

// Joined is the result of Join.
type Joined struct {
	SessionID     string
	ParticipantID string
	Paths         Paths
	Result        *sessioncommandsv1.CommandResult
}

// Client is an authenticated client of the office hub for one actor (one key). Every session
// command creates its own command ID and is repeated once if the token was rejected
// (dec-idempotent-commands).
type Client interface {
	// Config returns the configuration the client was dialled with.
	Config() Config
	// Connection returns the Connect client of the hub with the access token and the tenant of
	// this client. A caller that needs a service that this interface does not wrap builds its
	// own service client on it (for example if-artifact-changes).
	Connection() *connect.Client
	// KeyID returns the ID of the public key of the actor.
	KeyID() string
	// ParticipantID authenticates if needed and returns the participant of the key.
	ParticipantID(ctx context.Context) (string, error)
	// DisplayName authenticates if needed and returns the display name of the participant.
	DisplayName(ctx context.Context) (string, error)
	// AccessToken authenticates if needed and returns a valid access token. A token that is close
	// to its end is replaced first, so the caller can use the result at once.
	AccessToken(ctx context.Context) (string, error)
	// WriteTokenFile writes the current access token into a file that only the user reads, so that
	// a process without a key can use it through Config.TokenFile. The harness of a team agent gets
	// the token this way (dec-team-agents). The caller writes it again before the token ends.
	WriteTokenFile(ctx context.Context, path string) error

	// Commands returns the session commands client, for example for a replicator.
	Commands() sessioncommandsv1connect.SessionCommandsServiceClient
	// Stream returns the session stream client, for example for a replicator.
	Stream() sessionstreamv1connect.SessionStreamServiceClient

	// Join adds the participant of the key to a session. It keeps the join command ID in the
	// join state file and reuses it, so a restarted client is the same participant. It does not
	// start the replicator.
	Join(ctx context.Context, sessionID string, opts JoinOptions) (*Joined, error)
	// DefaultSession returns the only session that the participant has joined from this
	// machine, or ErrNoSession.
	DefaultSession(ctx context.Context) (string, error)
	// Leave removes the participant from the session and deletes its join state.
	Leave(ctx context.Context, sessionID string) (*sessioncommandsv1.LeaveResponse, error)
	// Say submits a typed utterance.
	Say(ctx context.Context, sessionID, text string) (*sessioncommandsv1.CommandResult, error)
	// SubmitUtterance submits an utterance with a command ID that the caller created. overlap is
	// the hint of the ears that another voice may be in the utterance (dec-overlap-hint); only a
	// voice utterance can carry it.
	SubmitUtterance(ctx context.Context, sessionID, cmdID, text string, modality sessionstreamv1.Modality,
		transcribedAt time.Time, overlap bool) (*sessioncommandsv1.CommandResult, error)
	MarkOffTheRecord(ctx context.Context, sessionID string, utteranceEventID uint32) (*sessioncommandsv1.CommandResult, error)
	// MarkOffTheRecordLast marks off the record the newest own sentence that is not off the
	// record yet, or fails with ErrNothingOffTheRecord. It reads the local log.
	MarkOffTheRecordLast(ctx context.Context, sessionID string) (*sessioncommandsv1.CommandResult, error)
	// CorrectUtterance replaces the text of an utterance of any participant that is not off the
	// record, for example a name that the ears heard wrongly. The original stays in the log; the
	// event names you as the author of the correction.
	CorrectUtterance(ctx context.Context, sessionID string, utteranceEventID uint32, text string) (*sessioncommandsv1.CommandResult, error)
	// TurnEnd submits a turn.end signal for participantID (empty: the caller).
	TurnEnd(ctx context.Context, sessionID, participantID string) (*sessioncommandsv1.CommandResult, error)
	// SubmitTurnEnd is TurnEnd with a command ID that the caller created.
	SubmitTurnEnd(ctx context.Context, sessionID, cmdID, participantID string) (*sessioncommandsv1.CommandResult, error)
	SilenceLong(ctx context.Context, sessionID string, d time.Duration) (*sessioncommandsv1.CommandResult, error)
	Addressed(ctx context.Context, sessionID, participantID string, utteranceEventID uint32) (*sessioncommandsv1.CommandResult, error)
	Pause(ctx context.Context, sessionID string) (*sessioncommandsv1.CommandResult, error)
	Resume(ctx context.Context, sessionID string) (*sessioncommandsv1.CommandResult, error)
	RaiseHand(ctx context.Context, sessionID, topic string) (*sessioncommandsv1.CommandResult, error)
	UpdateMinutes(ctx context.Context, sessionID, text string) (*sessioncommandsv1.CommandResult, error)
	FocusArtifact(ctx context.Context, sessionID, artifactID string) (*sessioncommandsv1.CommandResult, error)
	// EndSession ends the session for everyone. The answer carries the release status of the
	// session (concept-session-release).
	EndSession(ctx context.Context, sessionID string) (*sessioncommandsv1.EndSessionResponse, error)
	// ReleaseSession releases what an ended session staged. Only a human who took part may. While
	// a staged file quotes a sentence off the record word for word, the hub refuses with an error
	// that holds the places and a quote token (RefusalOf). acceptQuotes is such a token: with it,
	// the hub releases as long as the quotes have not changed.
	ReleaseSession(ctx context.Context, sessionID, acceptQuotes string) (*sessioncommandsv1.ReleaseSessionResponse, error)
	// ObjectToRelease holds the release of an ended session until a human releases it.
	ObjectToRelease(ctx context.Context, sessionID string) (*sessioncommandsv1.CommandResult, error)
	// Events returns the events after a cursor from the hub, and whether there are more.
	Events(ctx context.Context, sessionID string, after, limit uint32) ([]*sessionstreamv1.Event, bool, error)

	// Import imports a conversation as a new session (dec-session-import). sessionID may be
	// empty: then Import creates one. If sessionID names an imported session that exists,
	// Import extends it with the end of the conversation, which must start with every utterance
	// that the session holds.
	Import(ctx context.Context, sessionID string, conv *Conversation) (*Imported, error)

	// StageLink creates a link to the stage of a session (dec-stage-input). By default the link
	// carries the identity of the participant: it works once, and its page can send typed remarks.
	// With readOnly, the link carries no identity and its page cannot act.
	StageLink(ctx context.Context, sessionID string, readOnly bool) (*identityv1.CreateStageLinkResponse, error)
	// InviteGuest returns an invitation link for one guest of the session (dec-guest-access).
	// Only a human member who is in the session may invite, admit and remove.
	InviteGuest(ctx context.Context, sessionID string) (*sessioncommandsv1.InviteGuestResponse, error)
	// WaitingGuests returns the guests who wait for the admission. Only a human member who is in
	// the session sees them; everybody else gets none.
	WaitingGuests(ctx context.Context, sessionID string) ([]*sessionactivityv1.WaitingGuest, error)
	// WatchActivity calls fn with what the participants of a session do right now and with its
	// waiting room, at once and after every change. Neither is part of the session log. It
	// follows until ctx ends, and connects again after a drop.
	WatchActivity(ctx context.Context, sessionID string, fn func(SessionActivity)) error
	// AdmitGuest admits a guest who waits, by the ID of the guest.
	AdmitGuest(ctx context.Context, sessionID, guestID string) error
	// RemoveGuest sends a waiting guest away or removes an admitted one. The result is set when
	// the guest was in the session: the participant.left event.
	RemoveGuest(ctx context.Context, sessionID, guestID string) (*sessioncommandsv1.CommandResult, error)
	// CreateUser registers a user with a first key (if-user-api). Only a system admin may call it.
	CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.CreateUserResponse, error)
	// AddKey adds a key to a user: for itself, or for anyone as a system admin.
	AddKey(ctx context.Context, userID string, publicKey []byte) (string, error)
	// RevokeKey revokes a key by its key ID: an own key, or any key as a system admin.
	RevokeKey(ctx context.Context, keyID string) error

	// ListUsers returns all users, also the removed ones. Only a system admin may call it.
	ListUsers(ctx context.Context) ([]*userv1.User, error)
	// RemoveUser ends a user and its memberships. Only a system admin may call it.
	RemoveUser(ctx context.Context, userID string) error
	// SetSystemAdmin makes a human user a system admin, or takes the role away. Only a system
	// admin may call it.
	SetSystemAdmin(ctx context.Context, userID string, on bool) error
	// SetMembership adds a user to a tenant with a role, or changes the role. A system admin or the
	// tenant admin of the tenant may call it.
	SetMembership(ctx context.Context, tenantID, userID string, role userv1.Role) error
	// RemoveMembership ends the membership of a user in a tenant. Who may: as for SetMembership.
	RemoveMembership(ctx context.Context, tenantID, userID string) error
	// ListMemberships returns the memberships of a tenant, also the ended ones. A system admin or a
	// member of the tenant may call it.
	ListMemberships(ctx context.Context, tenantID string) ([]*userv1.Membership, error)

	// CreateTenant, RemoveTenant and ListTenants manage the tenants of the hub (if-tenant-api).
	// Only a system admin may call them.
	CreateTenant(ctx context.Context, tenantID, displayName, firstAdminUserID string) error
	RemoveTenant(ctx context.Context, tenantID string) error
	ListTenants(ctx context.Context) ([]*tenantv1.Tenant, error)
	// CreateTeamAgent, RemoveTeamAgent and ListTeamAgents manage the team agents of the tenant of
	// the client (dec-team-agents). A tenant admin creates and removes, every member lists.
	// CreateTeamAgent with a template also writes the definition of the template for the agent
	// (dec-agent-templates) and returns its version; template and displayName may be empty, but
	// not both displayName and template. ListAgentTemplates returns the templates that the hub ships.
	CreateTeamAgent(ctx context.Context, agentID, displayName, template string) (definitionVersion string, err error)
	ListAgentTemplates(ctx context.Context) ([]*tenantv1.AgentTemplate, error)
	// UpdateTeamAgent renews a team agent: a non-empty displayName changes its display name, and a
	// non-empty template writes the definition of that template again and returns its version
	// (dec-agent-templates). Only a tenant admin may; at least one of the two is required.
	UpdateTeamAgent(ctx context.Context, agentID, displayName, template string) (definitionVersion string, err error)
	RemoveTeamAgent(ctx context.Context, agentID string) error
	ListTeamAgents(ctx context.Context) ([]*tenantv1.TeamAgent, error)
	// SetTenantTheme sends the theme archive (a zip) of the tenant of the client; the hub checks it
	// and the check errors reach the caller unchanged. Only a tenant admin may.
	SetTenantTheme(ctx context.Context, zip []byte) (*tenantv1.SetTenantThemeResponse, error)
	// GetTenantTheme returns the theme of the tenant of the client; HasTheme is false without one.
	// Every member may.
	GetTenantTheme(ctx context.Context) (*tenantv1.GetTenantThemeResponse, error)
	// RemoveTenantTheme removes the theme of the tenant of the client; a tenant without a theme is
	// not an error. Only a tenant admin may.
	RemoveTenantTheme(ctx context.Context) error
	// AgentDefinition reads and checks the definition of a team agent of the tenant, the file
	// agents/<agent ID>.protected.yaml. A file that breaks the schema is an error with the reasons.
	AgentDefinition(ctx context.Context, agentID string) (*AgentDefinition, error)

	// CreateDeck creates a slide deck "slides/<name>.md" in the Slidev format. sessionID may be
	// empty; a deck that names a session waits for the release of the session, and only a
	// participant may name it. The hub refuses a deck that it cannot show, with the reasons.
	CreateDeck(ctx context.Context, path, content, sessionID string) (*slidesv1.CreateDeckResponse, error)
	// ChangeDeck replaces a deck. baseVersion is the version that the caller read; a stale one
	// fails with the code aborted and the error says the current version.
	ChangeDeck(ctx context.Context, path, content, baseVersion, sessionID string) (*slidesv1.ChangeDeckResponse, error)
	// RemoveDeck removes a staged deck before the release of its session. sessionID must be the
	// session of the deck; only a participant of it may.
	RemoveDeck(ctx context.Context, path, baseVersion, sessionID string) (*slidesv1.RemoveDeckResponse, error)

	// CreatePortalLink creates a link that opens the portal (dec-web-portal), at the pages of
	// tenant, or at the start page if tenant is empty. Every user may call it; tenant must be a
	// tenant of the user.
	CreatePortalLink(ctx context.Context, tenant string) (*identityv1.CreatePortalLinkResponse, error)

	// CreateDocument creates a text document "documents/<name>.md". sessionID may be empty: the
	// hub then puts artifact.created into the log of that session.
	CreateDocument(ctx context.Context, path, content, sessionID string) (*documentv1.CreateDocumentResponse, error)
	// ChangeDocument replaces a document. baseVersion is the version that the caller read; a stale
	// one fails with the code aborted and the error says the current version.
	ChangeDocument(ctx context.Context, path, content, baseVersion, sessionID string) (*documentv1.ChangeDocumentResponse, error)
	// RemoveDocument removes a staged document before the release of its session. sessionID must
	// be the session of the document; only a participant of it may.
	RemoveDocument(ctx context.Context, path, baseVersion, sessionID string) (*documentv1.RemoveDocumentResponse, error)
	// ReadFile reads a Markdown or YAML file of the archive with its version.
	ReadFile(ctx context.Context, path string) (*archivev1.File, error)
	// ListFiles lists the files of a directory of the archive.
	ListFiles(ctx context.Context, dir string) ([]*archivev1.FileInfo, error)

	// RecordDecision records a decision. text is the decision itself; sections holds the optional
	// parts of an Architecture Decision Record (the zero value sets none).
	RecordDecision(ctx context.Context, text, sessionID string, sections DecisionSections) (*decisionv1.RecordDecisionResponse, error)
	ListDecisions(ctx context.Context, after uint32, sessionID string, limit uint32) ([]*decisionv1.Decision, error)
	// AddNote adds a note in Markdown with optional tags. original says when the statement of the
	// note was made in an imported conversation; the zero time leaves it to the hub. ChangeNote
	// takes it the same way.
	AddNote(ctx context.Context, text, sessionID string, tags []string, original time.Time) (*notev1.AddNoteResponse, error)
	ListNotes(ctx context.Context, after uint32, sessionID string, limit uint32) ([]*notev1.Note, error)
	GetMinutes(ctx context.Context, sessionID string) (*minutesv1.Minutes, error)
	// SetIngestedDate sets the ingested date of a released session, or of a source without a
	// session (exactly one of sessionID and source), to until; the zero time clears it
	// (dec-ingest-state). GetIngestState reads it.
	SetIngestedDate(ctx context.Context, sessionID, source string, until time.Time) (*ingestv1.SetIngestedDateResponse, error)
	GetIngestState(ctx context.Context, sessionID, source string) (*ingestv1.IngestState, error)
	ListMinutes(ctx context.Context, after uint32, sessionID string, limit uint32) ([]*minutesv1.Minutes, error)
	// ChangeDecision, ChangeNote and ChangeMinutes change a staged record, and the Remove calls
	// remove one, before the release of its session. sessionID must be the session of the record;
	// only a participant of it may.
	// A change replaces text and all of sections: a part left empty clears the stored one.
	ChangeDecision(ctx context.Context, id uint32, sessionID, text string, sections DecisionSections) (*decisionv1.ChangeDecisionResponse, error)
	RemoveDecision(ctx context.Context, id uint32, sessionID string) (*decisionv1.RemoveDecisionResponse, error)
	ChangeNote(ctx context.Context, id uint32, sessionID, text string, tags []string, original time.Time) (*notev1.ChangeNoteResponse, error)
	RemoveNote(ctx context.Context, id uint32, sessionID string) (*notev1.RemoveNoteResponse, error)
	ChangeMinutes(ctx context.Context, id uint32, sessionID, text string) (*minutesv1.ChangeMinutesResponse, error)
	RemoveMinutes(ctx context.Context, id uint32, sessionID string) (*minutesv1.RemoveMinutesResponse, error)
	// ListSessions returns the sessions of the tenant that the participant may see, the newest
	// first (if-session-list): those it joined or imported, and all for a tenant admin.
	ListSessions(ctx context.Context) ([]*sessionlistv1.Session, error)

	CreateTask(ctx context.Context, d TaskDraft) (*taskv1.CreateTaskResponse, error)
	GetTask(ctx context.Context, ref string) (*taskv1.Task, error)
	ListTasks(ctx context.Context, f TaskFilter) ([]*taskv1.Task, string, error)
	UpdateTask(ctx context.Context, ref string, ch TaskChange) (*taskv1.UpdateTaskResponse, error)
}

// Activity is what one participant of a session does right now (dec-agent-activity).
type Activity struct {
	ParticipantID string
	// Working is true while the participant works; for an agent, while a turn runs.
	Working bool
	// Tool is the short name of the tool that a working participant calls, or empty.
	Tool string
	// UnspokenReply is true when an agent ended its turn with a reply that nobody in the meeting
	// heard.
	UnspokenReply bool
}

// SessionActivity is the short-lived state of a session next to its log: the activities of its
// participants and the guests in its waiting room (dec-guest-access). Only a human member who is
// in the session gets waiting guests.
type SessionActivity struct {
	Activities    []Activity
	WaitingGuests []*sessionactivityv1.WaitingGuest
}

// DecisionSections are the optional parts of a decision after Michael Nygard's Architecture
// Decision Record, next to its text (the decision itself). The limits are those of the decision
// interface (if-decision-api).
type DecisionSections struct {
	// Title is one line.
	Title string
	// Context is the reason for the decision, in Markdown.
	Context string
	// Consequences is what follows from the decision, in Markdown.
	Consequences string
	// Supersedes holds the IDs of the earlier, released decisions that this one replaces.
	Supersedes []uint32
}
