# Building Block View

The diagram shows every dependency between building blocks: an arrow is an interface that a
block lists in `requires`, pointing to the provider. The architecture test enforces exactly these
dependencies in the code (`concept-module-boundaries`). Every building block and every interface
has its own path; no two share one. Interfaces that only external actors use (CLI, MCP, stage
view, audio input) are in chapter 3.

At the top level the system has three parts. The **office hub** manages sessions, the records of
the team (decisions, minutes and notes), the tasks, the slide decks, the wiki and the stage. The **participant client** runs on the computer of every participant,
human or agent. The **skills** carry the conventions of the office to every agent.

## Overview

```arc42
:::diagram
id: bb-overview
view: building-block
notation: mermaid
roots: bb-office-hub, bb-participant-client, bb-skills
aliases: bb_skills=bb-skills, bb_office_hub=bb-office-hub, bb_participant_client=bb-participant-client
:::
```

```mermaid
flowchart LR
    bb_skills[Skills]
    bb_office_hub[Office hub]
    bb_participant_client[Participant client]
    bb_participant_client -->|if-session-commands| bb_office_hub
    bb_participant_client -->|if-session-import| bb_office_hub
    bb_participant_client -->|if-session-activity| bb_office_hub
    bb_participant_client -->|if-guest-commands| bb_office_hub
    bb_participant_client -->|if-session-list| bb_office_hub
    bb_participant_client -->|if-decision-api| bb_office_hub
    bb_participant_client -->|if-minutes-api| bb_office_hub
    bb_participant_client -->|if-note-api| bb_office_hub
    bb_participant_client -->|if-ingest-api| bb_office_hub
    bb_participant_client -->|if-task-api| bb_office_hub
    bb_participant_client -->|if-slides-api| bb_office_hub
    bb_participant_client -->|if-document-api| bb_office_hub
    bb_participant_client -->|if-archive-read| bb_office_hub
    bb_participant_client -->|if-artifact-changes| bb_office_hub
    bb_participant_client -->|if-git-access| bb_office_hub
    bb_participant_client -->|if-auth-api| bb_office_hub
    bb_participant_client -->|if-user-api| bb_office_hub
    bb_participant_client -->|if-tenant-api| bb_office_hub
    bb_participant_client -->|if-session-stream| bb_office_hub
    bb_participant_client -->|if-office-memory-skill| bb_skills
```

## Office hub

The central, headless part. It holds the state of the team and of running meetings, offers
deterministic tools and renders the stage. It is the gateway to the archive. It contains no LLM.

```arc42
:::building-block
id: bb-office-hub
title: Office hub
technology: Go (monorepo)
implements: concept-event-log, concept-participant-model, concept-module-boundaries
path: hub
:::
```

White box: the parts of the office hub and how they use each other. An arrow to a part that
realizes an interface of the office hub points to that part.

```arc42
:::diagram
id: bb-office-hub-whitebox
view: building-block
notation: mermaid
roots: bb-office-hub
aliases: bb_office_hub=bb-office-hub, bb_portal=bb-portal, bb_archive=bb-archive, bb_artifacts=bb-artifacts, bb_documents=bb-documents, bb_git_access=bb-git-access, bb_identity=bb-identity, bb_records=bb-records, bb_session_service=bb-session-service, bb_slides=bb-slides, bb_stage=bb-stage, bb_tasks=bb-tasks, bb_tenants=bb-tenants, bb_wiki=bb-wiki
:::
```

```mermaid
flowchart LR
    subgraph bb_office_hub [Office hub]
        bb_portal[Portal]
        bb_archive[Archive]
        bb_artifacts[Artifacts]
        bb_documents[Documents]
        bb_git_access[Git access]
        bb_identity[Identity]
        bb_records[Records]
        bb_session_service[Meeting session]
        bb_slides[Slides]
        bb_stage[Stage]
        bb_tasks[Tasks]
        bb_tenants[Tenants]
        bb_wiki[Wiki]
    end
    bb_portal -->|if-auth-api| bb_identity
    bb_portal -->|if-tenant-api| bb_tenants
    bb_portal -->|if-user-api| bb_identity
    bb_portal -->|if-session-list| bb_session_service
    bb_portal -->|if-session-stream| bb_session_service
    bb_portal -->|if-minutes-api| bb_records
    bb_portal -->|if-decision-api| bb_records
    bb_portal -->|if-note-api| bb_records
    bb_portal -->|if-task-api| bb_tasks
    bb_portal -->|if-session-commands| bb_session_service
    bb_portal -->|if-archive-read| bb_archive
    bb_portal -->|if-wiki-api| bb_wiki
    bb_documents -->|if-archive-storage| bb_archive
    bb_documents -->|if-session-notice| bb_session_service
    bb_documents -->|if-token-check| bb_identity
    bb_records -->|if-archive-storage| bb_archive
    bb_records -->|if-archive-watch| bb_archive
    bb_records -->|if-token-check| bb_identity
    bb_session_service -->|if-archive-storage| bb_archive
    bb_session_service -->|if-minutes-api| bb_records
    bb_session_service -->|if-token-check| bb_identity
    bb_slides -->|if-archive-storage| bb_archive
    bb_slides -->|if-session-notice| bb_session_service
    bb_slides -->|if-token-check| bb_identity
    bb_stage -->|if-session-stream| bb_session_service
    bb_stage -->|if-session-activity| bb_session_service
    bb_stage -->|if-session-commands| bb_session_service
    bb_stage -->|if-guest-commands| bb_session_service
    bb_session_service -->|if-guest-invitation| bb_identity
    bb_stage -->|if-artifact-render| bb_artifacts
    bb_portal -->|if-artifact-render| bb_artifacts
    bb_artifacts -->|if-records-render| bb_records
    bb_artifacts -->|if-slides-render| bb_slides
    bb_artifacts -->|if-tasks-render| bb_tasks
    bb_artifacts -->|if-documents-render| bb_documents
    bb_stage -->|if-auth-api| bb_identity
    bb_stage -->|if-archive-read| bb_archive
    bb_stage -->|if-archive-watch| bb_archive
    bb_tasks -->|if-archive-storage| bb_archive
    bb_tasks -->|if-archive-watch| bb_archive
    bb_identity -->|if-archive-storage| bb_archive
    bb_tasks -->|if-token-check| bb_identity
    bb_tenants -->|if-archive-storage| bb_archive
    bb_tenants -->|if-tenant-roster| bb_identity
    bb_tenants -->|if-token-check| bb_identity
    bb_git_access -->|if-archive-repository| bb_archive
    bb_git_access -->|if-artifact-check| bb_artifacts
    bb_artifacts -->|if-records-check| bb_records
    bb_artifacts -->|if-slides-check| bb_slides
    bb_artifacts -->|if-tasks-check| bb_tasks
    bb_artifacts -->|if-documents-check| bb_documents
    bb_artifacts -->|if-records-describe| bb_records
    bb_artifacts -->|if-slides-describe| bb_slides
    bb_artifacts -->|if-tasks-describe| bb_tasks
    bb_artifacts -->|if-documents-describe| bb_documents
    bb_git_access -->|if-token-check| bb_identity
    bb_wiki -->|if-archive-storage| bb_archive
    bb_wiki -->|if-archive-watch| bb_archive
    bb_wiki -->|if-artifact-check| bb_artifacts
    bb_wiki -->|if-token-check| bb_identity
    bb_portal -->|if-slides-api| bb_slides
    bb_portal -->|if-document-api| bb_documents
    bb_records -->|if-session-release| bb_session_service
    bb_records -->|if-documents-render| bb_documents
    bb_documents -->|if-session-release| bb_session_service
    bb_slides -->|if-session-release| bb_session_service
    bb_archive -->|if-token-check| bb_identity
    bb_stage -->|if-archive-read| bb_archive
```

### Session commands

The synchronous way to act in a session: join and leave, say something, correct the text of a sentence or mark a
sentence off the record, pause, raise a hand, update the minutes, focus an artifact, end the session. Each
successful call creates exactly one event in the log, and each call carries an ID created by the
client, so a repeated call has no extra effect and a client may always repeat after a drop.

A correction (`dec-utterance-correction`) is open to every participant of a running session, human
or agent. It adds an event with the author and keeps the original. The hub refuses it for an
utterance that is off the record, for an event that is no utterance, and after the end of the
session. A mark off the record that comes later hides the original and its corrections.

The same interface carries the release of an ended session (`concept-session-release`): release
and object. Only a human member who took part in the session may call them, also after leaving; an agent
or a guest is refused. A release is refused while the staged files quote sentences off the record; the
refusal names the places, never the sentences, and carries a token over the quotes it found. A
human must confirm the quotes found, with the token of the refusal; the release goes through only
if a new search finds the same quotes. An ended session takes only the events that
`dec-session-end-milestone` names.

An ended session that is not released also takes the trim, the delete and the restore
(`dec-session-trim-delete`), from every human member who took part and from every tenant admin.

The interface also tells the readers of a session (`concept-multi-tenancy`) its release: the
status and deadline, the staged files, whether the caller may release or object now, and, once
released, the release commit and the staged files that the release kept back. Every other member
of the tenant gets only the release commit of a released session.

The same interface lets everyone who may read a session check its log (`dec-merkle-log`): it hands
out signed tree heads, proofs and the public key of the hub. It owns no log types. The events, the tree
heads and the code that verifies them belong to the session stream, which owns the event log.

After a restart, a peer offers its copy of a session log through this interface
(`dec-restore-from-peers`). The hub accepts a copy only if it verifies and extends its own log. A
copy that is not longer has no effect, and a copy that does not verify or forks fails, so a peer
can never rewrite history.

```arc42
:::interface
id: if-session-commands
title: Session commands
provider: bb-office-hub
x-realized-by: bb-session-service
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/session/commandsapi
:::
```

### Session stream

Delivers the event log of a session from a cursor onwards, then live. It is the one basis for the
local replication, the stage and the portal, so every reader sees the same log. Only the readers of
the session get it (`concept-multi-tenancy`); for anybody else the session does not exist. After a
drop, the subscriber reconnects with its last event ID. A one-time request for the events after a
cursor serves a participant that finds a gap in its copy, or that follows the session without a
file system (`dec-events-from-cursor`). With its last event, the stream sends a tree head signed by
the hub over everything up to it, so a subscriber always holds a signed head over its whole copy
(`dec-signed-head-in-stream`). A cursor beyond the end of the log means that the hub lost events;
the subscriber then offers its copy.

The live stream ends with the session. The events that an ended session takes
(`dec-session-end-milestone`) come only with a one-time request for the events after a cursor.

The interface owns the event log: the event types, the signed tree head and the code that builds
and verifies the Merkle tree (`dec-merkle-log`). The other interfaces return events and tree heads
of these types. The stored form of a session log is the same as the local one
(`dec-yaml-git-storage`), so every reader can rebuild a log and check it against its tree head
with this interface alone.

```arc42
:::interface
id: if-session-stream
title: Session stream (replication from a cursor)
provider: bb-office-hub
x-realized-by: bb-session-service
protocol: Connect RPC, server streaming (dec-connect-rpc)
path: hub/session/streamapi
:::
```

### Session import

Imports a whole conversation that happened outside the office as a new session
(`dec-session-import`): a meeting in another tool, a chat, or a conversation with an agent. It
takes the source, the participants and the utterances in order, in one call or in pages. Each page
carries an ID created by the client, so a repeated page has no extra effect.

The import only fills the log. The meeting session writes its events like those of live commands,
so the log keeps one writer, and the other interfaces treat an imported session like any other
once the import is complete. The first event marks the session as imported, so nobody mistakes it
for a live one. Until the import is complete, only the participant who started it may add pages.

The participant who imported a session can extend it with a longer version of the same
conversation, until the session ends: the conversation went on, or the import stopped halfway.
Such a page names the imported utterances it builds on, by their number and a digest. The hub takes
it only if both match what the session holds, so the conversation of the caller starts with every
imported utterance, unchanged and in the same order. The new participants and utterances follow
the last event of the session.

The speakers of an imported conversation are not registered participants: the hub cannot check who
they are. So their IDs are marked as imported and never match a registered participant. The
signature of the hub proves which participant imported the log and that it has not changed since;
it does not prove that the speakers said what the log says.

```arc42
:::interface
id: if-session-import
title: Session import
provider: bb-office-hub
x-realized-by: bb-session-service
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/session/importapi
:::
```

### Session activity

What a participant is doing right now, for the people in the meeting (`dec-agent-activity`): an
agent works, which tool it calls, waits, or ended its turn with a reply that nobody heard. A
participant reports its own activity; the stage watches the activities of its session.

The activity is short-lived and is no event of the log. The hub keeps only the latest activity of
each participant and never stores, archives or replicates it. A report lives a short
time unless the participant renews it, and it ends when the participant leaves or the session
ends. A report names a tool by a short name only, never by its arguments, because arguments can
carry sentences that are off the record.

```arc42
:::interface
id: if-session-activity
title: Session activity
provider: bb-office-hub
x-realized-by: bb-session-service
protocol: Connect RPC, unary and server streaming (dec-connect-rpc); in-process for the stage
path: hub/session/activityapi
:::
```

### Session list

The sessions of a tenant that the caller may read (`concept-multi-tenancy`), the newest first: the
name, the start, the end or that the session runs, the participants, and whether it was imported.
A system admin is no member of a tenant and sees none. The list covers running sessions and ended
sessions that only the archive holds; it reads a stored log only after it verified it against its
signed tree head. A deleted session is left out unless the caller asks for it (`dec-session-trim-delete`). The events
of one session come from the session stream.

```arc42
:::interface
id: if-session-list
title: Session list
provider: bb-office-hub
x-realized-by: bb-session-service
protocol: Connect RPC, unary (dec-connect-rpc); in-process for the portal
path: hub/session/listapi
:::
```

### Guest commands

The only interface that a guest token opens (`dec-guest-access`). A guest waits for the admission of
a human member, joins, leaves, submits a text or voice utterance and the end of a turn, pauses and
resumes the own capture, raises a hand, marks an own sentence off the record, and asks for a stage
link for the own session and, once admitted, for a client code. It has no command that reads the log, the artifacts or the tenant, and no
command that changes an artifact. The meeting session checks the admission, the end and the removal
of a guest in every call. A guest who was removed, or whose session has ended, gets a refusal.

```arc42
:::interface
id: if-guest-commands
title: Guest commands
provider: bb-office-hub
x-realized-by: bb-session-service
protocol: Connect RPC (dec-connect-rpc)
path: hub/session/guestapi
:::
```

### Auth API

Proves who a caller is: the client signs a challenge from the hub with its private key and gets a
short-lived access token that is bound to its key. The answer names the participant and the
display name of the participant, which the client uses as the author of commits
(`dec-artifact-sync`). The interface also creates the links
for the stage, with the identity of the caller or read-only on request, the one-time links of the portal (`dec-web-portal`) and, for a guest, the swap of the code of an invitation for a token that is bound to one session (`dec-guest-access`). A member of a tenant can also ask for a token as a team agent of that tenant; the request names the
confirmed version of its definition (`concept-identity`). The calls of the meeting session, the records, the tasks and the slides name a
tenant, and Identity checks that the caller is a member of it. The auth and user APIs name
no tenant, because they work across tenants.

```arc42
:::interface
id: if-auth-api
title: Auth API
provider: bb-office-hub
x-realized-by: bb-identity
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/identity/api
:::
```

### User API

Manages users in two steps, because a user is global and a membership belongs to a tenant. First
the user and its keys are registered at the hub. Then the user is assigned to tenants with a role,
and system admins are named. A system admin may do everything, a tenant admin only the memberships
of their own tenant and the keys of the team agents of their tenant (`dec-team-agents`), and
everyone else only their own keys. Every change is checked against the
rules in `concept-multi-tenancy` and refused if it breaks one. A user ID is never used again.

```arc42
:::interface
id: if-user-api
title: User API
provider: bb-office-hub
x-realized-by: bb-identity
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/identity/userapi
:::
```

### Tenant API

Creates, lists and removes tenants; only a system admin may. Creating a tenant gives it its own
repository and names its first tenant admin. The same interface manages the team agents of a
tenant (`dec-team-agents`): a tenant admin creates, renews and removes a team agent, and every member
lists the team agents of the tenant. These calls name the tenant. The definition is a file and is
changed like every file of the tenant. Every member also lists the agent templates that the hub
ships, and a tenant admin may assign one when they create a team agent: the hub then writes the
definition of the template for the new agent (`dec-agent-templates`). A tenant admin renews an existing team agent the same way: the hub writes the definition of a
template again, and the display name can change. Only a definition that differs from the template is written. The same interface sets, shows and removes the theme of a
tenant (`dec-tenant-theme`): a tenant admin uploads one archive that holds a map of design tokens
with typed values and the font files, and every member shows the theme. The hub checks the archive
at every upload and rejects a theme that fails a check. The commands are idempotent.

```arc42
:::interface
id: if-tenant-api
title: Tenant API
provider: bb-office-hub
x-realized-by: bb-tenants
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/tenant/api
:::
```

### Decisions

Records decisions and lists them in order, by session and from a cursor. A decision keeps its
author and whether the author is a human or an agent. Commands are idempotent
(`dec-idempotent-commands`). A decision of a session waits for its release
(`concept-session-release`); a released decision never changes. A list pages by number, so a reader
who follows it learns of a record that is released after newer ones from the archive changes
(`if-artifact-changes`).

A decision has the sections of an Architecture Decision Record after Michael Nygard. Its text is the
decision itself, in one sentence. A title, a context (the reason), consequences and the earlier
decisions that it replaces are optional additions; a decision without them stays valid and readers
that do not know them ignore them. The hub stores no status: every recorded decision counts as
accepted, and a released decision never changes. That a decision is superseded follows from a later
decision that replaces it; the hub works this out when it answers and never stores it. A decision
may replace only a released decision that is older than itself, and the hub refuses any other
reference. The records check holds the rules of the fields once, for the records part and for a push.

```arc42
:::interface
id: if-decision-api
title: Decisions
provider: bb-office-hub
x-realized-by: bb-records
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/records/decision/api
:::
```

### Minutes

The minutes of a session. While the session runs, participants write the running minutes through
the session commands. When the session ends, the meeting session stores the last version through
this interface (`rs-session-ends`); clients never create minutes here. This write does not ask the
meeting session back, so the meeting session and the records part never call each other in a loop.
The minutes wait for the release of the session (`concept-session-release`).

```arc42
:::interface
id: if-minutes-api
title: Minutes
provider: bb-office-hub
x-realized-by: bb-records
protocol: Connect RPC, unary (dec-connect-rpc); in-process for the meeting session
path: hub/records/minutes/api
:::
```

### Notes

Adds free notes, with or without a session, and lists them like the decisions. A note is Markdown
text with optional tags. It keeps its author, whether the author is a human or an agent, the time
and the session, if any. A note is a memory: once it is released, it never changes; a correction is
a new note that refers to the old one. A note of a session waits for its release
(`concept-session-release`). Notes are sources of the wiki (`concept-wiki`).

```arc42
:::interface
id: if-note-api
title: Notes
provider: bb-office-hub
x-realized-by: bb-records
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/records/note/api
:::
```

### Ingest state

Sets and reads the ingested date of a released session, or of a released source without a session
(`dec-ingest-state`): the time up to which an agent read its sources and found nothing more to add
to the pages. The date can change, and it can be cleared; a cleared date reads as none. The ingest
state is no record and no source. Every participant of the tenant may set it, and the hub records
who did. The hub refuses a session that is not released, a date in the future, and a source that
belongs to a session. Every caller gets the same answer for a session that is not released as for
one that does not exist.

```arc42
:::interface
id: if-ingest-api
title: Ingest state
provider: bb-office-hub
x-realized-by: bb-records
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/records/ingest/api
:::
```

### Tasks

Creates and changes tasks and lists them by status, assignee and session. A task keeps its author,
whether the author is a human or an agent, and who changed it last. Commands are idempotent
(`dec-idempotent-commands`). Tasks are not held (`concept-session-release`).

Every task is a local draft of the hub (`dec-yaml-git-storage`). A sync with the task tool of the
team would replace the draft by the synced task. So that this step does not change the contract, a
task is named by a stable, opaque reference that names where the task lives; clients keep it and
pass it back. OPEN: how a synced task replaces its draft, and which side is the truth.

```arc42
:::interface
id: if-task-api
title: Tasks
provider: bb-office-hub
x-realized-by: bb-tasks
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/tasks/api
:::
```

### Slides

Creates and changes slide decks: Markdown files in the Slidev format (`dec-slides-slidev`). The path
is the identity of a deck, as for a document. A change names the version that its author read, and
the hub refuses it when another change came first. The caller is the author of the change. The hub
refuses a deck that it cannot show as written and says why. A new deck of a session waits for its
release (`concept-session-release`); a change of a released deck is not held. Commands are
idempotent (`dec-idempotent-commands`).

```arc42
:::interface
id: if-slides-api
title: Slides
provider: bb-office-hub
x-realized-by: bb-slides
protocol: Connect RPC, unary (dec-connect-rpc); in-process for the stage
path: hub/slides/api
:::
```

### Documents

Creates and changes text documents: Markdown files (`dec-artifacts`). The path is the identity of a
document. A change names the version that its author read, and the hub refuses it when another
change came first, so two authors never overwrite each other unnoticed. The caller is the author of
the change. A call may name a session; the hub then tells the meeting session, which logs it. A new
document of a session waits for its release (`concept-session-release`); a change of a released
document is not held. A document may carry the front matter of a page (`concept-wiki`); the hub
refuses a write with invalid front matter, with the reasons. Every write answers with the hints of
the document; a hint never refuses the write.

```arc42
:::interface
id: if-document-api
title: Documents
provider: bb-office-hub
x-realized-by: bb-documents
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/documents/api
:::
```

### Wiki

The view of the wiki of a tenant (`concept-wiki`), for the portal. It reads only. It lists the
index of the artifacts with their title, summary and tags, filtered by a tag; one artifact with its
links, its backlinks, the sources it cites and the documents that cite it; the links and cited
sources that lead nowhere; the ingest queue, which holds the released sources that no ingested
date covers (`dec-ingest-state`); and a search by words, best first. For a source, it tells whether
the source is in the queue and which ingested date covers it. The view holds released artifacts
only: a stub is not in the index, the search or the queue, but a link to a stub leads somewhere. It follows every write
and push, and it may show a change a moment after the write returned.

Every member of the tenant reads the whole view, because every member may read every released
artifact. A stage link cannot use it.

```arc42
:::interface
id: if-wiki-api
title: Wiki
provider: bb-office-hub
x-realized-by: bb-wiki
protocol: Connect RPC, unary (dec-connect-rpc)
path: hub/wiki/api
:::
```

### Portal

A browser view for every user of the hub (`dec-web-portal`), in the design of the stage
(`dec-ui-base`). It exists to browse the wiki of a tenant and to check that what the office knows
is ingested; reading the minutes is its key interaction. The start page of a tenant is the home of
its wiki: the size of the ingest queue, the number of broken links, the minutes in the queue, the
tags, the pages and the search. The sessions of the tenant are a page of their own;
an ended session is a read-only archive. The navigation offers the wiki, the sessions, the members
(tenant admins only), a switch to the other tenants of the user and, for a system admin, the
administration. It shows what the key of the user may see:

- every member of a tenant: the sessions that the member may read (`concept-multi-tenancy`),
  read-only, with their transcript and their artifacts; the released artifacts of the tenant; and
  the wiki of the tenant (`if-wiki-api`);
- a tenant admin, in addition: every session and the members of the tenant;
- a system admin, in addition: the users with their keys, the tenants and the system admins, with
  the forms to register users and keys and to revoke keys.

The page of a session shows one view at a time: the minutes, the decisions and tasks, the notes,
the transcript or the release. The minutes come first. Next to them, a side panel says whether the
minutes are in the wiki (they are not before the release of the session), whether an agent has
ingested them, which documents cite them, and what the session produced. A short action bar holds
the release and the objection, and a menu with trim and delete. The release view shows its readers the release
(`concept-session-release`): the status, the deadline, the staged artifacts and the artifacts that
the release kept back. There, a human member who took part releases, confirms quotes off the record,
objects, and discards a kept artifact. A refusal because of quotes stands above the views, so no
view hides it.

```arc42
:::interface
id: if-portal-web
title: Portal
provider: bb-office-hub
x-realized-by: bb-portal
protocol: HTTPS (browser)
path: hub/portal/web
:::
```

### Portal part

Renders the portal on the server. It has no logic and no state of its own: every page asks the
interfaces of the hub with the access token of the user and shows what it gets, so the portal has
exactly the rights of the key (`dec-web-portal`). The wiki interface decides what is in the wiki and
where a link leads; the portal only turns links between artifacts into links between its pages. It
shows the content of an artifact as the artifact render gives it (`if-artifact-render`) and adds no
style of its own to it. Next to the rendered view it always offers the source of the file as
written, also when the render refuses the file.
The pages have the look of the tenant of the page, and the navigation names the tenant by its
display name (`dec-tenant-theme`). The portal reads both through `if-tenant-theme`, and only after
it knows that the user is a member of the tenant. A page without a tenant, and a page of a tenant
without a theme, has the built-in neutral look.

```arc42
:::building-block
id: bb-portal
title: Portal
technology: Go, rendered by the hub
parent: bb-office-hub
requires: if-auth-api, if-user-api, if-tenant-api, if-tenant-theme, if-session-list, if-session-stream, if-session-commands, if-minutes-api, if-decision-api, if-note-api, if-task-api, if-slides-api, if-document-api, if-archive-read, if-wiki-api, if-artifact-render
implements: concept-session-release
path: hub/portal
:::
```

### Stage view

A browser view of one session, opened by a link, in the design of the portal (`dec-ui-base`). The
page follows the session through a stream of its regions. The minutes come first, as the first of
the artifacts of the session. Next to them, one block lists what needs a human (raised hands and
replies that an agent gave only in its own chat) and takes no space when nothing does. A list shows
what the agents do. The conversation is one list in the order of the log: typed text is a line, and
the sentences that people spoke between two typed lines are one run that shows only who spoke and opens
on a click, so that the spoken text can be checked. Opened by a read-only stage link, the page is read-only: it has no message box and no button that changes the
session. Opened with an identity, as a member or as a guest, it has a message box that sends a typed
remark as that participant (`dec-stage-input`). It can also read one artifact of the session at a time, for the own focus of the
browser; that read changes nothing in the session. The page has the look of the tenant of its
stage link and shows the display name of that tenant; the stage reads both through
`if-tenant-theme`. For a guest, it shows the content of the staged artifacts of the session only
(`dec-guest-access`). It also answers the address of an invitation link: a page where the guest
gives a name, waits for the admission and, once admitted, types or copies the command that joins
with the client. The style sheet and the fonts of a theme come at addresses that need no token
and name no tenant (`dec-tenant-theme`). A page without a tenant, such as an error page, and a page
of a tenant without a theme have the built-in neutral look.

```arc42
:::interface
id: if-stage-web
title: Stage view
provider: bb-office-hub
x-realized-by: bb-stage
protocol: HTTPS (browser)
path: hub/stage/web
:::
```

### Health check

A plain address for container platforms and load balancers. It needs no token, reads no state and
has no side effects. It answers through the same secure connection as the rest of the hub, so it
shows that the hub serves requests, not only that its port is open. A second address, also
without a token, tells the version of the running hub.

```arc42
:::interface
id: if-health
title: Health check
provider: bb-office-hub
protocol: HTTPS
path: hub/health
:::
```

### Meeting session

Manages sessions and their participants. It accepts utterances from the ears and actions from
participants, and writes everything to one append-only event log per session. It also takes
imported conversations (`if-session-import`) and writes them into the log of a new session, so a
session log has one writer in every case. Next to the log, it keeps the short-lived activities of
the participants (`if-session-activity`). It also keeps the waiting room of a session: the names of
the guests who wait for an admission. A human member in the session invites, admits and removes
guests through the session commands (`dec-guest-access`). It ends a session when its last human
member leaves (`dec-end-with-last-member`). A team agent is in a session at most once: a second
join is refused with "already joined" (`dec-team-agents`). Subscribers receive the log from a
cursor onwards. It lists the sessions that a caller may see (`if-session-list`). Events are merged
by time only: the participant model already says who spoke.

It writes the logs to the archive and restores them at start (`dec-session-persistence`,
`dec-restore-from-peers`). It owns the release status of every session and decides when a session
is released or held (`concept-session-release`); the archive moves the files. It keeps the
deadlines in the staging area, so a deadline that passed while the hub was down, and a release that
a restart cut off, are done at start.

```arc42
:::building-block
id: bb-session-service
title: Meeting session
technology: Go / connect-go
parent: bb-office-hub
implements: concept-event-log, concept-participant-model, concept-identity, concept-session-release
requires: if-minutes-api, if-token-check, if-archive-storage, if-guest-invitation
path: hub/session
:::
```

#### Session release

Tells the parts of the hub that write artifacts for a session whether the session is released,
and whether a participant took part in it (`concept-session-release`).

```arc42
:::interface
id: if-session-release
title: Session release
provider: bb-session-service
protocol: In-process Go call
path: hub/session/release
:::
```

#### Session notice

Lets a part of the hub that writes artifacts tell the session about it. The session logs the
change for the participant who wrote. It accepts the same participants as the session release.

```arc42
:::interface
id: if-session-notice
title: Session notice
provider: bb-session-service
protocol: In-process Go call
path: hub/session/notice
:::
```

### Records

The memory of the team: decisions, minutes and notes (`dec-records-per-type`). Each type has its
own interface and its own types, and each record keeps who wrote it and whether that was a human
or an agent. Decisions, minutes and notes are the sources of the wiki (`concept-wiki`). Tasks have
their own part of the hub. Every new record is one commit in the archive
(`dec-yaml-git-storage`). A command returns only after its commit, so a record that a client got
back is stored. The part also keeps the ingest state of each released session and of each source
without a session (`dec-ingest-state`). Only the part changes it; no push may write it.

```arc42
:::building-block
id: bb-records
title: Records (decisions, minutes, notes)
technology: Go / YAML and Markdown in the archive
parent: bb-office-hub
path: hub/records
requires: if-token-check, if-archive-storage, if-archive-watch, if-session-release, if-documents-render
implements: concept-wiki, concept-session-release
:::
```

#### Records check

The check of the record types (decision, minutes, note) and of the ingest state, for the artifact
check (`if-artifact-check`). It checks the files of these types and recognizes their stubs. It also
tells which of its files no push may write.

```arc42
:::interface
id: if-records-check
title: Records check
provider: bb-records
protocol: In-process Go call
path: hub/records/check
:::
```

#### Records description

The description of a record for the wiki, for the artifact check (`if-artifact-check`): its title,
summary, tags and links, its session and the time that it carries. An ingest state is described by
its target and its ingested date only.

```arc42
:::interface
id: if-records-describe
title: Records description
provider: bb-records
protocol: In-process Go call
path: hub/records/describe
:::
```

#### Records render

The rendering of a record for the artifact render (`if-artifact-render`): an HTML fragment of a decision, minutes or note, and the style rules of its classes (`dec-artifact-rendering`).

```arc42
:::interface
id: if-records-render
title: Records render
provider: bb-records
protocol: In-process Go call
path: hub/records/render
:::
```

### Tasks part

Keeps the tasks of the team behind the task interface (`dec-records-per-type`). Every change is
one commit, so the archive keeps the history of every task, and a command returns only after its
commit. A sync with the task tool of the team would belong to this block, and only the hub would
hold the credentials of that tool.

```arc42
:::building-block
id: bb-tasks
title: Tasks
technology: Go / YAML in the archive
parent: bb-office-hub
path: hub/tasks
requires: if-token-check, if-archive-storage, if-archive-watch
:::
```

#### Tasks check

The check of a task, for the artifact check (`if-artifact-check`).

```arc42
:::interface
id: if-tasks-check
title: Tasks check
provider: bb-tasks
protocol: In-process Go call
path: hub/tasks/check
:::
```

#### Tasks description

The description of a task for the wiki, for the artifact check (`if-artifact-check`): its title, and its description as the summary.

```arc42
:::interface
id: if-tasks-describe
title: Tasks description
provider: bb-tasks
protocol: In-process Go call
path: hub/tasks/describe
:::
```

#### Tasks render

The rendering of a task for the artifact render (`if-artifact-render`): an HTML fragment of a task, and the style rules of its classes (`dec-artifact-rendering`).

```arc42
:::interface
id: if-tasks-render
title: Tasks render
provider: bb-tasks
protocol: In-process Go call
path: hub/tasks/render
:::
```

### Documents part

Stores each text document as one Markdown file in the archive, with one commit per change. It
checks the base version of a change and tells the meeting session when a call names a session.
Documents are the pages of the wiki (`concept-wiki`). The part owns the schema of the front matter
of a page and gives the hints of a document.

```arc42
:::building-block
id: bb-documents
title: Documents
technology: Go / Markdown in the archive
parent: bb-office-hub
requires: if-token-check, if-archive-storage, if-session-notice, if-session-release
path: hub/documents
implements: concept-wiki, concept-session-release
:::
```

#### Documents check

The check of a document that names the schema of documents, and the recognition of its stub, for
the artifact check (`if-artifact-check`). A second call gives the hints of a document
(`concept-wiki`): every relative link that leads to no file in the state that the document belongs
to.

```arc42
:::interface
id: if-documents-check
title: Documents check
provider: bb-documents
protocol: In-process Go call
path: hub/documents/check
:::
```

#### Documents description

The description of a document for the wiki, for the artifact check (`if-artifact-check`): its title, summary, tags, links and cited sources.

```arc42
:::interface
id: if-documents-describe
title: Documents description
provider: bb-documents
protocol: In-process Go call
path: hub/documents/describe
:::
```

#### Documents render

The rendering of a document for the artifact render (`if-artifact-render`): an HTML fragment of Markdown without raw HTML, and the style rules of its classes (`dec-artifact-rendering`). A Markdown file that names no schema is rendered here too, as the documents part describes it.

```arc42
:::interface
id: if-documents-render
title: Documents render
provider: bb-documents
protocol: In-process Go call
path: hub/documents/render
:::
```

### Slides part

Keeps slide decks behind the slides interface (`dec-records-per-type`). A deck is one Markdown
file in the Slidev format, stored in one commit (`dec-slides-slidev`). The part reads a defined
subset of the format in Go and runs no Slidev, no Node and no browser. It owns the schema, the check
and the description of its type and renders a deck as an HTML fragment. The rendering is
deterministic (`con-no-intelligence`) and the output is not stored: whoever shows a deck asks the
render for it. The part keeps no deck in memory.

The check of business plans by calculation (consistency, unit economics, completeness) is a
different type with its own interface when it is built.

```arc42
:::building-block
id: bb-slides
title: Slides
technology: Go / Markdown in the Slidev format in the archive
parent: bb-office-hub
path: hub/slides
requires: if-token-check, if-archive-storage, if-session-notice, if-session-release
implements: concept-session-release
:::
```

#### Slides check

The check of a slide deck, and the recognition of its stub, for the artifact check (`if-artifact-check`).
It names in plain words what the hub does not support, such as HTML, scripts, Vue components, images
and unknown layouts.

```arc42
:::interface
id: if-slides-check
title: Slides check
provider: bb-slides
protocol: In-process Go call
path: hub/slides/check
:::
```

#### Slides description

The description of a slide deck for the wiki, for the artifact check (`if-artifact-check`): its title, and the titles of its slides as the summary.

```arc42
:::interface
id: if-slides-describe
title: Slides description
provider: bb-slides
protocol: In-process Go call
path: hub/slides/describe
:::
```

#### Slides render

The render of a slide deck as an HTML fragment, for the stage, the portal and the wiki. The fragment
is made of classes only: no inline style, no script and no link to a resource outside it. The render
refuses a deck that the check refuses, so what it shows is what the hub accepts. The style sheet of
the fragment comes with it.

```arc42
:::interface
id: if-slides-render
title: Slides render
provider: bb-slides
protocol: In-process Go call
path: hub/slides/render
:::
```

### Archive

The storage that all parts of the hub use (`dec-records-per-type`): local Git repositories on the
hub host with one commit for every change of a caller (`dec-yaml-git-storage`). The archive does
not know the content: the caller decides the files and their content. The push to a remote is
mocked.

The archive keeps one repository for the hub itself (users, tenants, memberships and system admins)
and three for each tenant:

- **Artifacts.** Git access serves it (`dec-artifact-sync`). The archive and a push both move its
  branch main in one atomic step. The archive is the one place that learns about every change of
  main, whatever its source, and it tells the clients and the parts that follow the tenant.
- **Session logs.** Only the meeting session uses it. The logs hold the original of sentences off
  the record (`dec-off-the-record`), so no interface for participants reaches them.
- **Staging.** One area for each session that is not released (`dec-staging-repository`). Git
  access does not serve it.

The archive owns the release transition (`concept-session-release`, `if-archive-storage`). It knows
stubs only by path and version, never by type or content.

```arc42
:::building-block
id: bb-archive
title: Archive
technology: Go / local Git repository
parent: bb-office-hub
implements: concept-session-release
requires: if-token-check
path: hub/archive
:::
```

#### Archive read

Reads artifacts by their path (`dec-artifacts`): one file with its content and its version, or
the files of a directory. The caller needs the access token of a participant. A stage link cannot
use it, because the link is shown on the shared screen (`bb-stage`). Only Markdown and YAML files
can be read. The session logs cannot be read here.

A staged path shows its content, marked as staged, only to the readers of its session and to the
stage of that session; everyone else reads its stub (`concept-session-release`).

```arc42
:::interface
id: if-archive-read
title: Archive read
provider: bb-archive
protocol: Connect RPC, unary (dec-connect-rpc); in-process for the stage
path: hub/archive/api
:::
```

#### Archive storage

The in-process interface of the archive. A caller writes a set of files as one commit, reads the
files of the current commit, and lists every name that ever lay in a directory, so that a part
never gives again a number that a removed file had. Each repository has its own commit queue, so
one tenant does not hold up another. The repositories of a tenant are created with the tenant and
stay when the tenant is removed.

For the staging repository (`concept-session-release`), the contract is:

- Every session that is not released has one area with its files, its readers and the state of
  its release; a path belongs to one area only.
- Every change of an area is recorded, and so is every stub with the version that was written.
- The release of an area is atomic and repeatable: one commit with the human who released, or the
  hub, as its author and the authors of the files as co-authors; a release that a restart cut off
  is completed, never done twice.
- The release never replaces a file that is not the recorded stub. It reports such a path as a
  conflict and keeps the staged file with the readers of the session.
- A kept file can be discarded; the area goes with its last one. The caller decides who may.

```arc42
:::interface
id: if-archive-storage
title: Archive storage
provider: bb-archive
protocol: In-process Go call
path: hub/archive/storage
:::
```

#### Archive repository

The in-process interface that lets Git access use the repository of a tenant: it says where Git
finds the repository, and it tells the archive that a push moved the branch main, so that the
archive can report the change. Git access writes no file through it.

```arc42
:::interface
id: if-archive-repository
title: Archive repository
provider: bb-archive
protocol: In-process Go call
path: hub/archive/repository
:::
```

#### Archive changes

A participant follows the changes of the artifacts of a tenant. The call needs the access token of
a participant who belongs to the tenant, and it may name path prefixes. The stream first confirms
that the follower is registered. Then the hub sends one event for each change of the branch main:
the artifacts that were created, changed or removed, with their new versions. An event holds no
content, and the stream has no position and no replay. A client that connects, or connects again,
first updates its clone through Git access and then follows. A change that the archive wrote and a
change that came by a push give the same event.

```arc42
:::interface
id: if-artifact-changes
title: Archive changes
provider: bb-archive
protocol: Connect RPC, server stream (dec-connect-rpc)
path: hub/archive/changes
:::
```

#### Archive watch

The in-process interface for the parts of the hub that keep files of the archive, or a view
derived from them. A part gets the same changes of the artifact repository of its tenant that a
participant gets through the changes stream, whether a commit of the archive or a push made them,
and reloads the files that changed; it never overwrites a file that a push put there first. A part
can follow the staging repository the same way, without the state of the areas. It needs no token,
and a slow part never holds up a commit.

```arc42
:::interface
id: if-archive-watch
title: Archive watch
provider: bb-archive
protocol: In-process Go call
path: hub/archive/watch
:::
```

### Git access

Serves the artifact repository of every tenant over the Git protocol, so that participants fetch
the artifacts of their tenant and push changes with plain Git (`dec-artifact-sync`). It has no
records of its own and no layer that translates Git; Git does the work and this part sets the
rules:

- A gate: before Git reads anything, it checks the access token and the membership in the tenant
  of the address, and it finds the repository through the archive.
- Rules for every push, which Git runs before it accepts the push: the author of every new commit
  is the participant of the token; only the branch main changes and no history is rewritten; only
  artifact files and the definitions of team agents change; no agent changes a definition, which
  Git access knows from the token check; every file with a schema is valid against the schema
  that it names; no push changes, removes or writes a stub (`concept-session-release`); and no
  push changes, removes or writes a file that only the hub writes, such as an ingest state
  (`dec-ingest-state`). Git access knows no schema and no stub: it asks the artifacts part. A
  refused push shows its reason.
- Hints: it shows the participant the hints of each file that a push adds or changes
  (`concept-wiki`).
- After an accepted push, it tells the archive that main moved.

Git alone decides whether a push builds on the current state: a push on an old base is refused,
and the participant fetches first. This is the base version of the interfaces of the types.

```arc42
:::building-block
id: bb-git-access
title: Git access
technology: Go / Git (smart HTTP)
parent: bb-office-hub
requires: if-token-check, if-archive-repository, if-artifact-check
implements: concept-multi-tenancy, concept-session-release, concept-wiki
path: hub/gitaccess
:::
```

#### Git protocol

The repository of a tenant under one fixed address of the hub. Any Git client can fetch and push.
The participant authenticates with a short-lived access token, which its client renews for Git.
Only participants of the tenant get access, and they read and push the main branch and nothing
else. The author of a commit is the participant, in the same form as the commits of the hub.

```arc42
:::interface
id: if-git-access
title: Git access
provider: bb-git-access
protocol: Git over HTTPS (smart protocol), access token as password
path: hub/gitaccess/web
:::
```

### Artifacts

Knows which part of the hub owns which schema and passes each request about a file to that part.
It owns no schema, because a schema belongs to its type (`dec-artifacts`). It finds the owner by
the name of the schema that the file names. A file that names no schema is plain text, and a file
that names a schema that no part owns is invalid. A new type needs a check and a description in
its own part and a line in this part.

```arc42
:::building-block
id: bb-artifacts
title: Artifacts
technology: Go
parent: bb-office-hub
requires: if-records-check, if-slides-check, if-tasks-check, if-documents-check, if-tenants-check, if-records-describe, if-slides-describe, if-tasks-describe, if-documents-describe, if-records-render, if-slides-render, if-tasks-render, if-documents-render
implements: concept-module-boundaries
path: hub/artifacts
:::
```

#### Artifact check

One interface for all types. Each part that owns a type owns the schemas of its types, and the same
check serves its own interface and a push, so every rule exists once. A check takes the path, the
content and the name of the schema and answers valid, or invalid with the reasons in plain words.
For a file, this interface offers the check, the recognition of a stub
(`concept-session-release`), the hints for the file in a given state (`concept-wiki`), and the
description for the wiki, which each part derives the same way it checks the file: the schema,
title, summary, tags, links and sources, whether the file is a source and whether it is a stub,
the session and the time of a source, and the target and the ingested date of an ingest state.
Each request goes to the part that owns the schema of the file; a document without a schema goes
to the documents part. The artifacts part reads no field of a type itself. The owner of a schema may
also keep its files from agents, as Tenants does for the definition of a team agent
(`dec-team-agents`); Git access asks this for the old and the new state of every path that an agent
pushes. The owner of a schema may keep its files from every push, because only the hub writes them,
as the records part does for the ingest state (`dec-ingest-state`); Git access asks this for the old
and the new state of every path that a push changes.

```arc42
:::interface
id: if-artifact-check
title: Artifact check
provider: bb-artifacts
protocol: In-process Go call
path: hub/artifacts/check
:::
```

#### Artifact render

One interface for all types that turns the content of an artifact into the same HTML on the stage, in the portal and in the wiki (`dec-artifact-rendering`). A request takes the path, the content and the name of the schema, and may take two more things: the targets of relative links, as a map from the target path to the address that a link gets, and the title of the page that shows the artifact. The answer is an HTML fragment, or a refusal in plain words when the content is larger than the display limit that this interface owns. The limit is about display only: a larger file is still stored, checked, synced with Git and read by agents as any other file, and a surface may offer it as plain text or a download. The fragment has no script, no inline style and no raw HTML of the author. A relative link that the map names leads to its address; any other relative link shows only its text, and an absolute link or a link to a place on the page stays as it is. A first heading that repeats the title of the page is left out. The interface also gives the style sheet of the fragments, which each part that owns a type writes for its own classes. A caller serves the sheet from its own address. Each request goes to the part that owns the schema, like a check; a Markdown file without a schema goes to the documents part, and a file of another kind shows as its text. The artifacts part reads no field of a type itself. The stage and the portal decide who may see a file, and what a link does, before they call it.

```arc42
:::interface
id: if-artifact-render
title: Artifact render
provider: bb-artifacts
protocol: In-process Go call
path: hub/artifacts/render
:::
```

### Wiki part

Keeps the view of the wiki of each tenant (`concept-wiki`) and offers it through the wiki
interface. It is read-only: it writes and commits nothing, and it can rebuild the view from the
archive at any time. It follows only the artifact repository (`if-archive-watch`), never the
staging repository, and it leaves stubs out (`concept-session-release`). It reads no field of a
type: the artifact check describes each file for it. It keeps the ingested date of each target
apart from the index and the search, and the ingested dates decide the ingest queue
(`dec-ingest-state`). The search needs no model (`con-no-intelligence`). It checks the token of
every call.

```arc42
:::building-block
id: bb-wiki
title: Wiki
technology: Go
parent: bb-office-hub
requires: if-token-check, if-archive-storage, if-archive-watch, if-artifact-check
implements: concept-wiki, concept-session-release
path: hub/wiki
:::
```

### Stage

One web page per session, shown in the meeting by screen share. It shows the artifact in focus,
the other artifacts as tabs, the transcript, and who is captured or paused, with the raised hands
and what each agent is doing (`if-session-activity`) in the same list. The minutes are the first artifact of every session and stay in focus until
someone focuses another artifact. Until there are minutes, the stage asks for an agent that takes
them. It marks an imported session with its source and never shows it as live. It is a view of
what happens inside a session and has no logic of its own. It builds the view from the session log
and from the staging area of its own session, which it reads again when it changes
(`if-archive-watch`), so the stage lists staged artifacts without a notice of the part that wrote
them. It reads an artifact straight from the archive (`if-archive-read`) and renders it by its
schema through the artifact render (`if-artifact-render`, `dec-artifact-rendering`), never a path that
another session staged. It adds no style of its own to the content. A deck is a file of the archive
like any other; the stage asks for its fragment the same way. A staged artifact of its own session shows its content; any other staged artifact
shows as its stub (`concept-session-release`).

A viewer can open another artifact of the session in the own browser by its tab. That changes
only this browser: the focus of the session stays, and nobody else's view changes. While a
browser shows its own artifact, the tab of the shared focus pulses when the session focuses
another artifact, and a click on it follows the session again. The read-only stage link stays read-only.

```arc42
:::building-block
id: bb-stage
title: Stage
technology: Go, rendered by the hub / server-sent events
parent: bb-office-hub
requires: if-session-stream, if-session-activity, if-session-commands, if-guest-commands, if-auth-api, if-archive-read, if-archive-watch, if-tenant-theme, if-artifact-render
implements: concept-transparency, concept-session-release
path: hub/stage
:::
```

### Identity

Knows all users (participants), their public keys, their tenant memberships and the system admins
in one place for the whole hub, and keeps them in the hub repository through the archive. It is
the only writer there and checks every change. Each user, human or agent, is its own actor with
its own key pair, except a team agent that runs with a token. The client creates the key pair locally and sends only the public key. A user can
be a member of several tenants, with a role in each, and can also be a system admin. A new public
key is registered by hand when we meet the person. A team agent is a user that
belongs to one tenant (`dec-team-agents`); Identity creates it when the tenant admin asks Tenants to, and
issues a token as the agent to every member of that tenant. It has no key unless a tenant admin
registers one for it, for a run without a human: it then authenticates as any user does and works in
its tenant as a member who is no tenant admin. Its token carries the version of the definition that the member confirmed. Identity issues short-lived access tokens and
creates links for the stage, with the identity of the caller or read-only on request, and the codes of invitations for the meeting session (`if-guest-invitation`). The token check tells the other parts of the hub who the
caller is, whether they are a system admin and which tenants they belong to with which role, or that they are the guest of one session (`dec-guest-access`). For
a token as a team agent, it also names the agent launcher and the version of the definition, and it tells that the participant is an agent, so that other parts can refuse what no agent may do.

```arc42
:::building-block
id: bb-identity
title: Identity
technology: Go
parent: bb-office-hub
implements: concept-identity
requires: if-archive-storage
path: hub/identity
:::
```

#### Token check

Other parts of the hub check access tokens here and learn which participant a token belongs to.

```arc42
:::interface
id: if-token-check
title: Token check
provider: bb-identity
protocol: In-process Go call
path: hub/identity/tokencheck
:::
```

#### Guest invitation

The in-process interface through which the meeting session asks Identity for the code of an
invitation to one session, and for a stage link and a client code for an admitted guest
(`dec-guest-access`). Identity checks nothing about the session: the
meeting session has checked that the caller is a human member in it. Identity keeps the code, swaps
it once for a guest token that is bound to the session, and lets that token pass only to the guest
commands.

```arc42
:::interface
id: if-guest-invitation
title: Guest invitation
provider: bb-identity
protocol: In-process Go call
path: hub/identity/invitation
:::
```

#### Tenant roster

Identity keeps the tenant records next to the users and memberships, so it can check that a
membership belongs to a tenant that exists. Tenants uses this in-process interface to create a
tenant together with its first tenant admin, to end a tenant with all its memberships, and to list
tenants. A tenant ID is never used again. Tenants also creates, renames and ends the team agents of a tenant
through it.

```arc42
:::interface
id: if-tenant-roster
title: Tenant roster
provider: bb-identity
protocol: In-process Go call
path: hub/identity/roster
:::
```

### Tenants

Knows the tenants and their members. A tenant is the unit of separation: its sessions, records,
tasks and slides live only in the git repository of the tenant and are visible only to its members.
Only a system admin creates, lists and removes tenants. Tenants does not keep the tenant records or
the memberships: Identity owns them and Tenants asks Identity through the tenant roster. Creating
a tenant also creates its repository (`if-archive-storage`). Tenants owns the schema of the definition of a team agent
(`dec-team-agents`) and the agent templates that the hub ships (`dec-agent-templates`): it checks
every template against the schema when the hub starts, and it writes the definition of a template
into the repository of the tenant when an admin assigns it or renews an agent with it. A definition is a file of the tenant that names its schema and its version: the
role, the wake strategy and the tools the agent may use, never a secret and never anything that
depends on one computer or one hub. It is configuration, not an artifact. Members change it with Git like every
file, and Tenants checks it like the owner of any schema (`if-tenants-check`). The wiki does not
show a definition, and no agent changes it. Synchronisation with
remotes is not part of this stage.

Tenants also owns the theme of a tenant (`dec-tenant-theme`). It checks the theme archive at every
upload, stores the accepted theme in the hub repository (`if-archive-storage`), not in the
repository of the tenant, and loads the stored themes when the hub starts. It writes the style
sheet from the accepted values itself; no text of the archive reaches a style sheet unchecked.
The stage and the portal read the themes through `if-tenant-theme`. Tenants gets the display name
of the tenant from Identity through the tenant roster; it keeps no copy.

```arc42
:::building-block
id: bb-tenants
title: Tenants
technology: Go
parent: bb-office-hub
implements: concept-multi-tenancy
requires: if-token-check, if-tenant-roster, if-archive-storage
path: hub/tenant
:::
```

#### Tenant theme

The in-process interface through which the stage and the portal read the theme of a tenant. A
reader asks for the theme of a tenant, to render a page of that tenant, and for a theme by the
hash of its content, to serve the style sheet and the fonts at an address that holds the hash and
no tenant. A reader also asks for the display name of an active tenant, which it shows whether or
not the tenant has a theme. A theme gives its name, its hash, the display name of the tenant, the style sheet and the font
files. The style sheet is written from the accepted values, so a reader serves it as it is. A
tenant without a theme, an ended tenant and an unknown hash answer "none", and the reader links no
theme. A hash finds the theme of an active tenant.

```arc42
:::interface
id: if-tenant-theme
title: Tenant theme
provider: bb-tenants
protocol: In-process Go call
path: hub/tenant/theme
:::
```

#### Tenants check

Checks the definition of a team agent against its schema, in the form of the check of every other
owner of a schema. A definition lies at one path for each agent, names its schema and the version
of the schema, and has a role, the names of the tools the agent may use and its wake strategy. Any
other field is invalid, so a definition holds no command, no address and no credential. The
artifacts part passes the check of such a file here. The owner also tells the artifacts part that
no agent may change its files, and that the wiki has nothing to show of them.

```arc42
:::interface
id: if-tenants-check
title: Tenants check
provider: bb-tenants
protocol: In-process Go call
path: hub/tenant/check
:::
```

## Participant client

Runs locally on every participant's computer and is the same for humans and agents. It contains
the CLI, the MCP server, the log replicator, the artifact sync, the agent runner and, optionally, the ears and the voice. Unlike the
hub, the client may contain models (`dec-models-in-client`): the speech model of the ears, and a
decision model that the user brings for the agent runner.

```arc42
:::building-block
id: bb-participant-client
title: Participant client
technology: Go (one binary)
implements: concept-participant-model, concept-read-file-write-tools, concept-module-boundaries
path: client
:::
```

White box: the parts of the participant client and how they use each other. An arrow to a part that
realizes an interface of the participant client points to that part.

```arc42
:::diagram
id: bb-participant-client-whitebox
view: building-block
notation: mermaid
roots: bb-participant-client
aliases: bb_participant_client=bb-participant-client, bb_agent_runner=bb-agent-runner, bb_cli=bb-cli, bb_client_core=bb-client-core, bb_ears=bb-ears, bb_mcp=bb-mcp, bb_replicator=bb-replicator, bb_sync=bb-sync, bb_updater=bb-updater, bb_voice=bb-voice
:::
```

```mermaid
flowchart LR
    subgraph bb_participant_client [Participant client]
        bb_agent_runner[Agent runner]
        bb_cli[office CLI]
        bb_client_core[Client core]
        bb_ears[Ears]
        bb_mcp[MCP server]
        bb_replicator[Log replicator]
        bb_sync[Artifact sync]
        bb_updater[Client updater]
        bb_voice[Voice]
    end
    bb_agent_runner -->|if-client-core| bb_client_core
    bb_agent_runner -->|if-replication| bb_replicator
    bb_agent_runner -->|if-local-log| bb_replicator
    bb_cli -->|if-client-core| bb_client_core
    bb_cli -->|if-replication| bb_replicator
    bb_cli -->|if-local-log| bb_replicator
    bb_client_core -->|if-local-log| bb_replicator
    bb_ears -->|if-client-core| bb_client_core
    bb_mcp -->|if-client-core| bb_client_core
    bb_mcp -->|if-replication| bb_replicator
    bb_mcp -->|if-sync| bb_sync
    bb_cli -->|if-sync| bb_sync
    bb_cli -->|if-update| bb_updater
    bb_sync -->|if-client-core| bb_client_core
    bb_voice -->|if-local-log| bb_replicator
```

### CLI

Shell commands with machine-readable output. A command passes the hints of the hub and its
refusals of a release on unchanged; a hint never makes a command fail.

```arc42
:::interface
id: if-cli
title: office CLI
provider: bb-participant-client
x-realized-by: bb-cli
protocol: Shell / stdout
path: client/cli/commands
:::
```

### MCP tools

The office as tools for an agent, with the same features as the CLI: join and leave a meeting,
raise a hand, update the minutes, focus an artifact, render slides, record decisions, add notes,
change or remove the records of a session before its release, set and read the ingested date of
a session or a source, create and update tasks, import a session. The names say what an agent does, not how the hub works. A tool passes the hints of the
hub and its refusals of a release on unchanged. Release and objection act only for the human of
the agent (`concept-session-release`).

```arc42
:::interface
id: if-mcp
title: MCP tools
provider: bb-participant-client
x-realized-by: bb-mcp
protocol: MCP (stdio)
path: client/mcp/tools
:::
```

### Local session log

An append-only file with one line per event. Every line carries the event type and the event ID in
a form that ordinary tools read without conversion (`tail -f`, `grep`, `jq`). The line form
belongs to the session stream, so the session log in the archive has the same lines. Next to the
log, the replicator keeps the latest tree head that the hub signed over it
(`dec-signed-head-in-stream`). The parts of the client that follow the log (the CLI, the client
core and the agent runner) read it through this interface, as an agent does with `tail -f`.

```arc42
:::interface
id: if-local-log
title: Local session log
provider: bb-participant-client
x-realized-by: bb-replicator
protocol: JSONL file (append-only)
path: client/replicator/locallog
:::
```

### Audio input

The participant's local audio device (a headset, or loudspeakers with a voice print).

```arc42
:::interface
id: if-audio-in
title: Audio input
provider: bb-participant-client
x-realized-by: bb-ears
protocol: Local audio device
path: client/ears/audio
:::
```

### Audio output

The participant's local audio device, reached through a speech program of the device (`dec-voice-out`).

```arc42
:::interface
id: if-audio-out
title: Audio output
provider: bb-participant-client
x-realized-by: bb-voice
protocol: Local speech program (text in, sound out)
path: client/voice/audio
:::
```

### Agent Client Protocol (client side)

The participant client is the client of the Agent Client Protocol (ACP) for an agent harness, for
example Claude Code through its ACP adapter, opencode or Kiro. The contract is the published
protocol; the agent runner takes the client side and the harness the agent side
(`dec-agent-runner-acp`). The runner hands the harness the office tools, which run with the key of
the agent. It answers the requests of the harness for permission to use a tool by a rule of the
user (`dec-agent-runner-delivery`) and offers it no access to its file system or terminal.

```arc42
:::interface
id: if-acp-client
title: Agent Client Protocol (client side)
provider: bb-participant-client
x-realized-by: bb-agent-runner
protocol: ACP, JSON-RPC over stdio (agentclientprotocol.com)
path: client/agentrunner/acpclient
:::
```

### Forwarding judge

The contract for a forwarding judge that the user brings (`dec-byo-decision-model`), used by the
wake strategy `llm`: the runner forwards its question to a model or program that judges. After
each utterance of another participant, and when that participant ends the turn, the runner sends
the context and the new utterances that the agent has not got yet
(`dec-wake-check-per-utterance`). The judge answers with structured output: whether the agent
should act now, whom the speaker addressed, whether a block of topics has ended, and a short reason
for the log of the runner.

The judge may be a chat endpoint or a command, so a user can bring a hosted model, a local model or
a script. The contract owns the request, the answer and its schema.

```arc42
:::interface
id: if-forwarding-judge
title: Forwarding judge
provider: bb-participant-client
x-realized-by: bb-agent-runner
protocol: OpenAI-compatible chat completions with JSON schema, or JSON on stdin and stdout of a command
path: client/agentrunner/forwardingjudge
:::
```

### Decision model

The contract for a decision model that the user brings (`dec-byo-decision-model`), used by the
wake strategy `decision-model`: the System One API, which TypeSafe Jev offers and Cloudflare Clef
states to be compatible with. After each utterance of another participant, and when that
participant ends the turn, the runner sends the state of the meeting and three questions: should
the agent act now, has a block of topics ended, and whom did the speaker address. The model
answers with probabilities, and a threshold of the user turns them into yes or no. The answer has
no reason, so the runner logs the probabilities. The contract owns the request, the state, the
questions and the answer.

```arc42
:::interface
id: if-decision-model
title: Decision model
provider: bb-participant-client
x-realized-by: bb-agent-runner
protocol: System One API, JSON over HTTPS with a bearer key
path: client/agentrunner/systemone
:::
```

### Client core

The shared core of the CLI, the MCP server and the ears ("one core, two adapters",
`dec-cli-and-mcp`). It holds the configuration of a participant, authenticates with Identity,
creates the command IDs and calls the interfaces of the office hub. It reads the import format
of conversations and sends a conversation to the session import in pages
(`dec-import-format`), so the CLI and the MCP server import in the same way. It lists the sessions
that the participant may see (`if-session-list`). It asks Identity for a token as a team agent and
reads the definitions of team agents and names the confirmed version when it asks for the token (`dec-team-agents`). The adapters add only their own way of talking
to a human or an agent.

```arc42
:::building-block
id: bb-client-core
title: Client core
technology: Go
parent: bb-participant-client
path: client/core
requires: if-session-commands, if-session-stream, if-session-import, if-session-list, if-session-activity, if-guest-commands, if-auth-api, if-user-api, if-tenant-api, if-decision-api, if-minutes-api, if-note-api, if-task-api, if-slides-api, if-local-log, if-document-api, if-archive-read, if-ingest-api
:::
```

#### Client core API

The in-process interface of the client core for the adapters: configuration, an authenticated
client of the office hub with the commands of a participant (among them the calls of a tenant admin
for the theme of the tenant), the activities and the waiting room of a session as they change,
command IDs, and the shapes of input
and output that the CLI and the MCP server share. The wiring of the participant client hands the
client core to the adapters, so they know only this contract.

```arc42
:::interface
id: if-client-core
title: Client core API
provider: bb-client-core
protocol: In-process Go call
path: client/core/api
:::
```

### office CLI

The main access for humans and for agents with a shell. It joins a meeting and starts the
replication (and the follow of the local clone, when it was started in a set-up directory), runs the agent runner, invites, admits and removes a guest of the running session, imports conversations, and covers slides, the stage,
decisions, minutes, notes and tasks. A tenant admin also sets, shows and removes the theme of the
tenant (`dec-tenant-theme`): the CLI sends a zip archive as it is, or zips a folder that holds
only a theme description and font files, and shows the refusals of the hub unchanged. The hub makes
all checks. It sets up, updates and follows the local clone of a tenant
(`dec-artifact-sync`) but runs no other Git command: commits and pushes are plain Git. It updates the
client itself on request (`dec-client-update`) and, at most once a day, points to a newer release with one
line on a terminal. For a human at a terminal, joining
shows the session and takes the keys of the member (`dec-gateway-cli`); for an agent and without a terminal it prints
the user's own utterances with their status.

The CLI reads the configuration files of the client (`concept-client-configuration`), merges them
with the environment and the command-line options and hands the result to the part that runs the
command. It can show the effective settings and where each comes from.

```arc42
:::building-block
id: bb-cli
title: office CLI
technology: Go, single binary
parent: bb-participant-client
requires: if-client-core, if-replication, if-local-log, if-session-commands, if-session-stream, if-auth-api, if-user-api, if-sync, if-update, if-portal-web
implements: concept-read-file-write-tools, concept-client-configuration
path: client/cli
:::
```

### MCP server

A local MCP server with the same features as the CLI. Joining a meeting starts the replication
and returns the path to the log file. When the MCP server was started in a set-up
directory, it also follows the changes of that clone. The replication and the follow live as long
as the MCP process.

```arc42
:::building-block
id: bb-mcp
title: MCP server
technology: Go / official MCP Go SDK
parent: bb-participant-client
requires: if-client-core, if-replication, if-session-commands, if-slides-api, if-sync
implements: concept-read-file-write-tools
path: client/mcp
:::
```

### Agent runner

Keeps an agent in the meeting (`dec-agent-runner-acp`). Agents work in turns
(`con-turn-based-agents`): after a turn they wait for a human. The runner does not wait. For one
session and one agent, it:

- gets its token: with the key of a personal agent, or, for a team agent, with the key of the
  agent launcher as a token as the agent (`dec-team-agents`); with the key of the team agent
  itself it joins as a personal agent does, and the agent has no agent launcher. It reads the definition of a team
  agent from the clone or from the archive, starts it only after the user has confirmed the
  definition, again when the definition has changed since, and names the confirmed version in the
  request for the token. The harness, the working directory and the credentials of a model
  always come from the computer of the agent launcher. The runner keeps the token of the agent
  fresh in a private file that it hands to the MCP server of the harness, so the harness gets the
  token of the agent and never the key of the agent launcher;
- joins the session as the agent and runs the log replicator in its own process, so it follows
  the local log of the agent;
- hands the harness the office memory skill (`if-office-memory-skill`, `dec-skills`);
- runs the startup command of the agent launcher, if there is one, before it starts the harness
  (`dec-agent-mcp-servers`);
- starts the harness by its kind (`dec-agent-harness-kinds`): the agent launcher names Kiro, opencode or
  Claude Code, and the runner has one entry for each kind with what that kind needs; it checks the
  version of the program first and refuses a version or a kind that it cannot confine;
- starts the agent harness in a sandbox (`dec-agent-sandbox`): the runner builds the policy of the
  sandbox from the working directory, the files it hands to the harness and the hosts that it
  needs, so the harness cannot reach more, and it refuses to start the harness when the sandbox is
  on and not available; the sandbox is a program that the office does not ship, and the runner
  checks for the named version before it starts anything;
- opens one ACP session with the harness, hands it the office tools as an MCP server with
  the key of the agent, together with the more MCP servers that the agent launcher configured, and sends a first prompt with the role of the agent, the meeting, how the
  agent takes part in the conversation unless its role says otherwise, and what only the runner
  knows: the session that everything from the meeting must name, and that tasks are not held;
- decides with one wake strategy, chosen by the user at start, when to wake the agent
  (`dec-agent-runner-delivery`): at each change of speaker, or when a forwarding judge or a
  decision model that the user brings says so (`dec-wake-check-per-utterance`,
  `dec-byo-decision-model`); when the model fails, it falls back to the change of speaker;
- when it wakes the agent, sends data only: what others said since its last delivery, with when
  and who said it and whether that participant is a human or an agent, and the hint of the ears
  that another voice may be in an utterance (`dec-overlap-hint`), but not the agent's
  own utterances or sentences off the record; a corrected sentence comes with its corrected text,
  marked with the author, and a correction of a sentence that the agent got before comes with the
  next delivery (`dec-utterance-correction`); nothing is lost and nothing is sent twice;
- reports what the agent is doing, so the stage can show it (`if-session-activity`): working
  and the short name of the tool it calls, waiting, or that its reply reached nobody;
- after the session ends, sends a last prompt and stops the harness.

The runner has a second mode for an agent that works outside a meeting, for example a curator of
the wiki (`dec-agent-task-mode`). The user gives one task and no session. The runner then joins no
session, runs no replicator, follows no log and uses no wake strategy. It gets the token as above,
hands the harness the skills, opens one ACP session with the office tools without a session,
sends one prompt with the role and the task, and stops the harness after the end of the turn. It
does not restart the harness. A failed turn or a harness that stops is an error of the run.

The runner never speaks for the agent and judges nothing itself: the agent decides whether it is
addressed and acts through the office tools. Whatever the harness writes as a reply is only
logged; if the agent did not speak, the runner asks it once whether the reply was meant for the
meeting (`dec-agent-runner-delivery`).

```arc42
:::building-block
id: bb-agent-runner
title: Agent runner
technology: Go / Agent Client Protocol
parent: bb-participant-client
requires: if-client-core, if-replication, if-local-log, if-session-stream, if-session-activity, if-office-memory-skill
implements: concept-read-file-write-tools, concept-participant-model
path: client/agentrunner
:::
```

### Log replicator

A local process that keeps a connection to the session stream and appends every event as one line
to a file, so a person or an agent can follow a session with ordinary tools. There is one file for
each session and participant, in a private runtime directory of the user, so several participants
on one machine do not collide and no other user can read the file. After a drop, it reconnects and
continues after the last complete line.

If the hub does not know its cursor, the hub has lost events (`dec-restore-from-peers`). The
replicator then offers the events the hub misses, with the signed tree head it keeps, and retries
until the hub has its cursor again, from its own copy or from another peer. Before it goes on, it
checks that the log of the hub up to the cursor has the same root hash as the local log. If not,
it stops with an error instead of continuing a copy that forks.

```arc42
:::building-block
id: bb-replicator
title: Log replicator
technology: Go / connect-go
parent: bb-participant-client
requires: if-session-stream, if-session-commands
implements: concept-event-log, concept-read-file-write-tools, concept-test-strategy
path: client/replicator
:::
```

#### Replication control

The in-process interface to start the replication of a session for a participant, to find a
running replicator and to stop it. The CLI runs the replicator as its own process; the MCP server
runs it inside its own process.

```arc42
:::interface
id: if-replication
title: Replication control
provider: bb-replicator
protocol: In-process Go call
path: client/replicator/control
:::
```

### Artifact sync

Keeps a clone of the tenant repository in a directory that the participant has set up on purpose
(`dec-artifact-sync`). It never syncs a directory by itself. It sets the clone up, updates its main
directory to the state of the hub and keeps it a mirror of it, and, while a client process runs in
that directory, follows the changes of the artifacts (`if-artifact-changes`). An update never
touches work that a participant has not committed, and it stops and reports instead of merging.
Participants and agents work beside the mirror and push with plain Git; the office CLI passes no
Git command on.

```arc42
:::building-block
id: bb-sync
title: Artifact sync
technology: Go / Git command line tool
parent: bb-participant-client
requires: if-client-core, if-git-access, if-artifact-changes
path: client/sync
:::
```

#### Sync control

The in-process interface to set up a directory, to update it once, to follow the changes until
the process ends, and to stop. The CLI runs the sync as its own process, like the replication.

```arc42
:::interface
id: if-sync
title: Sync control
provider: bb-sync
protocol: In-process Go call
path: client/sync/control
:::
```

### Client updater

Replaces the client by the newest release (`dec-client-update`). It trusts one thing: the signature
of the release manifest, which the release pipeline makes with a private key that never leaves the
pipeline and which the client checks against the public keys that it carries. The manifest names the
tag and the checksum of every archive of the release. Nothing is installed before the signature, the
checksum of the archive and a self-check of the new binary have passed. The old binary stays beside
the new one as a way back. The updater never asks for more rights than the user has.

It also answers a passive question for the CLI: is there a newer release? It asks the network at most
once a day, believes only a signed manifest, and stays silent on every failure.

```arc42
:::building-block
id: bb-updater
title: Client updater
technology: Go (standard library only)
parent: bb-participant-client
implements: concept-module-boundaries
path: client/update
:::
```

#### Client update

The in-process interface to plan an update, to apply it and to ask for a hint. The CLI shows the plan
to the user and applies it only after the user agreed. The signed manifest of a release is part of
this contract: it is the one file that ties a tag to its archives.

```arc42
:::interface
id: if-update
title: Client update
provider: bb-updater
protocol: In-process Go call
path: client/update/control
:::
```

### Ears

Only for humans with a microphone. Pipeline: microphone → voice activity detection → Whisper
(local) → utterances to the session. The ears need a headset or a voice print of the owner, and have no
echo cancellation (`con-own-voice-only`). With a voice print, they drop the speech of other
voices before Whisper and so allow loudspeakers (`dec-voice-print`). They also flag an utterance
when they suspect another voice in it (`dec-overlap-hint`). Raw audio never leaves the device. During a network drop,
the ears keep transcribing and queue the utterances locally. They send them in order once the
connection is back. The ears also end the turn of their participant: after a longer silence that
follows the last sentence, once per turn and never while paused. They choose their speech model by
language and speed (`dec-model-download`). They give Whisper the vocabulary of the project and the
names of the participants as a prompt (`dec-vocabulary-prompt`); the CLI reads the names from the
local log and passes them on. On request, the ears also build the vocabulary from the documents of
a project: a model for named-entity recognition finds persons, organisations and places, and simple
rules find other terms (`dec-ner-model`). Apart from a session, the ears also record a conversation
in the room: they name the owner by the voice print, tell the other voices apart on the device and
write the text as a file for the session import; nothing is sent (`dec-local-recording`).

```arc42
:::building-block
id: bb-ears
title: Ears
parent: bb-participant-client
technology: Go / whisper.cpp, including its voice activity detection; speaker model in plain Go
requires: if-client-core, if-session-stream
implements: concept-edge-transcription, concept-test-strategy
path: client/ears
:::
```


### Voice

Only for participants who ask for it (`--speak`). Pipeline: local session log → agent utterances →
queue → speech program of the device. It speaks the text of utterances of agents, one at a time, in
the order of the log. It speaks nothing from before the join, nothing off the record, and nothing
of humans: a human who speaks cuts the speech and drops what waits, because people get the floor.
It is separate from the ears, so a human without a microphone can listen too. While it speaks, the
ears of the same participant do not capture, so the loudspeaker does not feed the microphone. This is
a local signal and no pause event, so the stage shows nothing (`dec-voice-out`). Only text is
used: the hub and the network know nothing of the voice, and the text is what the owner may read in the
local log anyway.

```arc42
:::building-block
id: bb-voice
title: Voice
parent: bb-participant-client
technology: Go; speech program of the device (say, spd-say, espeak-ng or a command of the user)
requires: if-local-log, if-session-stream
implements: concept-speech-output
path: client/voice
:::
```


## Skills

The conventions of the office, written for agents, so every agent follows them in any harness
(`dec-skills`). Each skill says what it is for.

```arc42
:::building-block
id: bb-skills
title: Skills
technology: Markdown / Agent Skills format
path: skills
:::
```

### Office assistant skill

How an agent helps a human to use the office: connect to a hub, set up the tenant repository and
the agents, and run meetings.

```arc42
:::ignore H011 an agent reads a skill as a file; there is no interaction to show
:::
:::interface
id: if-office-assistant-skill
title: Office assistant skill
provider: bb-skills
protocol: Agent Skills
path: skills/office-assistant
:::
```

### Office memory skill

How an agent reads and writes the memory of the team, its wiki (`concept-wiki`): which artifacts
never change once released, how to find what the team knows, how to claim work in a session, how
to write a page with its front matter, and how to ingest, answer and lint. An ingest ends with the
ingested date of the session (`dec-ingest-state`). Agents read it but never change it.

```arc42
:::ignore H011 an agent reads a skill as a file and the runner only copies it; there is no interaction to show
:::
:::interface
id: if-office-memory-skill
title: Office memory skill
provider: bb-skills
protocol: Agent Skills
path: skills/office-memory
:::
```
