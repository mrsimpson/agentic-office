// Package tokencheck is the token check of identity (if-token-check): other building blocks of
// the server learn from it who makes a call, whether the caller is a system admin and in which
// tenants the caller is a member, with which role. The identity interceptor checks the access token of
// every call and puts the caller into the context of the call.
//
// Kinds tells the kind of any participant by its ID, without a call.
package tokencheck

import (
	"context"
	"time"
)

// Kind tells whether the caller is a human device or an agent.
type Kind int

const (
	KindUnknown Kind = iota
	KindHuman
	KindAgent
)

// Role is the role of a user in one tenant.
type Role int

const (
	RoleMember Role = iota + 1
	RoleTenantAdmin
)

// Membership is an active membership of the caller in one tenant.
type Membership struct {
	TenantID string
	Role     Role
}

// Caller is who makes a call, as the token check learned it from the token.
type Caller struct {
	ParticipantID string
	DisplayName   string
	Kind          Kind
	KeyID         string
	// SystemAdmin is set for a system admin. A system admin has no memberships.
	SystemAdmin bool
	// Tenants are the active memberships of the caller at the time of the call.
	Tenants []Membership
	// TenantID is the tenant of the call, set by the identity interceptor for the calls that
	// belong to a tenant. The caller is an active member of it, with TenantRole. A stage link
	// token has the tenant of its link and no role.
	TenantID   string
	TenantRole Role
	// TeamTenant is set for the token as a team agent (dec-team-agents): the tenant that the
	// agent belongs to. The participant is the agent, which is a member of this tenant only. It
	// has no key; KeyID is empty.
	TeamTenant string
	// AgentLauncher is the participant ID of the member who started the team agent, and
	// LauncherName is their display name. Both are empty for every other token.
	AgentLauncher string
	LauncherName  string
	// DefinitionVersion is the version of the definition that the agent launcher confirmed, as the
	// token as the team agent names it.
	DefinitionVersion string
	// AuthorName is the name under which what the caller writes is recorded, for example as the
	// author of a commit. It is empty when that is DisplayName. A team agent has one: its display
	// name with the version of the definition, while DisplayName is the name that views show.
	AuthorName string
	// StageSessionID is set for the token of a stage link. Such a token may only read the
	// session stream of this session. A stage link with an identity (dec-stage-input) also has
	// ParticipantID, DisplayName and Kind, and may send a text utterance in this session as that
	// participant; it has no memberships.
	StageSessionID string
	// GuestSessionID is set for a guest (dec-guest-access): for a guest token, which opens only
	// the guest commands, and for the token of the stage link of a guest. The guest is a human
	// participant of this session only: ParticipantID starts with "guest:", and the caller is a
	// member of no tenant. TenantID is the tenant of the session.
	GuestSessionID string
	// Expires is when the token expires.
	Expires time.Time
	// Done is closed when the token expires or its key is revoked.
	Done <-chan struct{}
}

// Author returns the name under which what the caller writes is recorded: AuthorName, else
// DisplayName, else the participant ID.
func (c Caller) Author() string {
	switch {
	case c.AuthorName != "":
		return c.AuthorName
	case c.DisplayName != "":
		return c.DisplayName
	}
	return c.ParticipantID
}

type callerKey struct{}

// WithCaller returns a context that carries the caller. Only the identity interceptor calls it.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFrom returns the caller of the call, if the token check found one.
func CallerFrom(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	return c, ok
}

// Member reports whether the caller is an active member of the tenant, and with which role.
func (c Caller) Member(tenantID string) (Role, bool) {
	for _, m := range c.Tenants {
		if m.TenantID == tenantID {
			return m.Role, true
		}
	}
	return 0, false
}

// Kinds tells whether a participant is a human or an agent, by the participant ID alone. A part
// that shows who wrote an artifact uses it, for example the wiki.
type Kinds interface {
	// KindOf returns the kind of the user with the participant ID, also of a user who was
	// removed. An ID that names no user has KindUnknown.
	KindOf(participantID string) Kind
}
