package portal

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mrsimpson/agentic-office/hub/portal/web"

	"connectrpc.com/connect/v2"

	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	userv1 "github.com/mrsimpson/agentic-office/hub/identity/userapi"
	sessionlistv1 "github.com/mrsimpson/agentic-office/hub/session/listapi"
	"github.com/mrsimpson/agentic-office/hub/session/listapi/sessionlistv1connect"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// user is the user of a session, as the auth API knows it (WhoAmI).
type user struct {
	ParticipantID string
	Name          string
	SystemAdmin   bool
	Human         bool
	Memberships   []*identityv1.TenantMembership
}

func userOf(w *identityv1.WhoAmIResponse) *user {
	name := w.GetDisplayName()
	if name == "" {
		name = w.GetParticipantId()
	}
	return &user{ParticipantID: w.GetParticipantId(), Name: name, SystemAdmin: w.GetSystemAdmin(), Human: w.GetKind() == identityv1.ActorKind_ACTOR_KIND_HUMAN, Memberships: w.GetMemberships()}
}

// membership returns the active membership of the user in a tenant.
func (u *user) membership(tenant string) (*identityv1.TenantMembership, bool) {
	for _, m := range u.Memberships {
		if m.GetTenantId() == tenant {
			return m, true
		}
	}
	return nil, false
}

func roleName(m *identityv1.TenantMembership) string {
	if m.GetTenantAdmin() {
		return "tenant admin"
	}
	return "member"
}

// navLink and navGroup are the navigation of the frame.
type navLink struct {
	Href, Label string
	On          bool
}

type navGroup struct {
	// Group is the title of the group. For the open tenant it is the display name of the tenant.
	Group string
	// Tenant is true for the group of the open tenant.
	Tenant bool
	// Role is the role of the user in the tenant that the group names; empty for other groups.
	Role  string
	Links []navLink
}

// nav returns the navigation for the user: the pages of the open tenant (the wiki, the sessions and,
// for a tenant admin, the members), the other tenants to switch to, and the administration for a
// system admin. It shows only what the key may see (dec-web-portal). The open tenant is not a link
// of the switch: its wiki is the first link of its group. tenantName is the display name of the open
// tenant; the group is titled with it, or with the ID of the tenant if the name is empty.
func (u *user) nav(active, tenant, tenantName string) []navGroup {
	link := func(href, label string) navLink { return navLink{Href: href, Label: label, On: href == active} }
	var out []navGroup
	m, open := u.membership(tenant)
	if open {
		if tenantName == "" {
			tenantName = tenant
		}
		g := navGroup{Group: tenantName, Tenant: true, Role: roleName(m), Links: []navLink{link(web.TenantPath(tenant), "Wiki"), link(web.SessionsPath(tenant), "Sessions")}}
		if m.GetTenantAdmin() {
			g.Links = append(g.Links, link(web.MembersPath(tenant), "Members"))
		}
		out = append(out, g)
	}
	title := "Tenants"
	if open {
		title = "Switch tenant"
	}
	sw := navGroup{Group: title}
	for _, ms := range u.Memberships {
		if !open || ms.GetTenantId() != tenant {
			sw.Links = append(sw.Links, link(web.TenantPath(ms.GetTenantId()), ms.GetTenantId()))
		}
	}
	if len(sw.Links) > 0 {
		out = append(out, sw)
	}
	if u.SystemAdmin {
		out = append(out, navGroup{Group: "Administration", Links: []navLink{link(web.KeysPath, "Users and keys"),
			link(web.TenantsPath, "Tenants"), link(web.AdminsPath, "System admins")}})
	}
	return out
}

// tenantRow is a tenant of the user on the start page.
type tenantRow struct {
	TenantId, Role, Href string
}

// home is the start page of the portal: the tenants of the user. A user with one tenant and no administration
// goes straight to it.
func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	c, ok := h.client(w, r)
	if !ok {
		return
	}
	if len(c.me.Memberships) == 1 && !c.me.SystemAdmin {
		http.Redirect(w, r, web.TenantPath(c.me.Memberships[0].GetTenantId()), http.StatusSeeOther)
		return
	}
	var rows []tenantRow
	for _, m := range c.me.Memberships {
		rows = append(rows, tenantRow{TenantId: m.GetTenantId(), Role: roleName(m), Href: web.TenantPath(m.GetTenantId())})
	}
	h.page(w, c.me, web.HomePath, "", map[string]any{"Title": "Your tenants", "Section": "Portal", "Mode": "home",
		"Tenants": rows, "SystemAdmin": c.me.SystemAdmin})
}

// memberRow is an active member of a tenant.
type memberRow struct {
	UserId, Role, Since string
}

// tenant serves the pages of one tenant. Only a member sees them; for everybody else the tenant
// does not exist, as in the interfaces.
func (h *Handler) tenant(w http.ResponseWriter, r *http.Request, escaped, page string) {
	c, ok := h.client(w, r)
	if !ok {
		return
	}
	tenant, err := url.PathUnescape(escaped)
	m, member := c.me.membership(tenant)
	if err != nil || !member {
		h.fail(w, http.StatusNotFound, "Not found", "There is no such tenant for you.")
		return
	}
	if escapedSession, ok := strings.CutPrefix(page, "s/"); ok {
		h.session(w, r, c, tenant, escapedSession)
		return
	}
	if strings.HasPrefix(page, "wiki/") {
		h.wiki(w, r, c, tenant, page[len("wiki"):])
		return
	}
	switch page {
	case "":
		h.wiki(w, r, c, tenant, "") // the start page of a tenant is the home of its wiki
	case "sessions":
		// The sessions that the user may see (if-session-list), with the tenant of the page.
		ck, _ := r.Cookie(web.CookieName)
		list := sessionlistv1connect.NewSessionListServiceClient(connect.NewClient(h.opts.Hub, auth.StaticToken(ck.Value), auth.Tenant(tenant)))
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		res, err := list.ListSessions(ctx, &sessionlistv1.ListSessionsRequest{IncludeDeleted: r.URL.Query().Get("deleted") == "1"})
		if err != nil {
			h.denied(w, err)
			return
		}
		h.page(w, c.me, web.SessionsPath(tenant), tenant, map[string]any{"Title": "Sessions", "Section": tenant, "Mode": "sessions",
			"Tenant": tenant, "Sessions": sessionRows(tenant, res.GetSessions()),
			"ShowDeleted": r.URL.Query().Get("deleted") == "1", "SessionsHref": web.SessionsPath(tenant)})
	case "members":
		if !m.GetTenantAdmin() {
			h.fail(w, http.StatusForbidden, "Not allowed", "Only a tenant admin sees the members of the tenant.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		res, err := c.users.ListMemberships(ctx, &userv1.ListMembershipsRequest{TenantId: tenant})
		if err != nil {
			h.denied(w, err)
			return
		}
		var rows []memberRow
		now := time.Now()
		for _, ms := range res.GetMemberships() {
			if ms.GetValidUntil() != nil && !now.Before(ms.GetValidUntil().AsTime()) {
				continue
			}
			role := "member"
			if ms.GetRole() == userv1.Role_ROLE_TENANT_ADMIN {
				role = "tenant admin"
			}
			rows = append(rows, memberRow{UserId: ms.GetUserId(), Role: role, Since: ms.GetValidFrom().AsTime().UTC().Format("2006-01-02")})
		}
		h.page(w, c.me, web.MembersPath(tenant), tenant, map[string]any{"Title": "Members", "Section": tenant, "Mode": "members",
			"Members": rows})
	default:
		h.fail(w, http.StatusNotFound, "Not found", "There is no such page.")
	}
}

// sessionRow is a session in the list of a tenant.
type sessionRow struct {
	SessionId, Href, Started, Ended string
	// Title is the title of an imported conversation, or empty.
	Title string
	// Original is the original period of an imported conversation, or empty.
	Original          string
	Running, Imported bool
	Deleted, Trimmed  bool
	Participants      []participantChip
}

type participantChip struct {
	ParticipantId, Name string
	Agent, Imported     bool
	// Guest is set for a guest of the session (dec-guest-access).
	Guest bool
}

// sessionRows turns the sessions of the list into rows. Times are UTC.
func sessionRows(tenant string, ss []*sessionlistv1.Session) []sessionRow {
	const layout = "2006-01-02 15:04"
	var rows []sessionRow
	for _, s := range ss {
		row := sessionRow{SessionId: s.GetSessionId(), Title: s.GetTitle(), Href: web.SessionPath(tenant, s.GetSessionId()), Started: s.GetStartedAt().AsTime().UTC().Format(layout),
			Running: s.GetEndedAt() == nil, Imported: s.GetImported(),
			Deleted: s.GetDeleted(), Trimmed: s.GetTrimmedAfterEventId() != 0}
		if !row.Running {
			row.Ended = s.GetEndedAt().AsTime().UTC().Format(layout)
		}
		if from, to := s.GetOriginalStartedAt(), s.GetOriginalEndedAt(); from != nil && to != nil {
			row.Original = from.AsTime().UTC().Format(layout) + " to " + to.AsTime().UTC().Format(layout)
		}
		for _, p := range s.GetParticipants() {
			row.Participants = append(row.Participants, participantChip{ParticipantId: p.GetParticipantId(), Name: p.GetDisplayName(),
				Agent: p.GetKind() == sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT, Imported: p.GetImported(), Guest: p.GetGuest()})
		}
		rows = append(rows, row)
	}
	return rows
}
