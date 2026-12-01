package session

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"path"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"go.yaml.in/yaml/v3"

	"github.com/mrsimpson/agentic-office/hub/archive/storage"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/logfile"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/merkle"
)

// ArchiveStateFile is the path of the state of the session logs in the archive (YAML). complete
// is true when the hub stopped after a last write of every session, so the archive holds every
// event and no peer needs to fill in. The hub sets it to false when it starts. No session name
// starts with "+" (see ArchiveName), so the file never collides with a session.
const ArchiveStateFile = "sessions/+state.yaml"

type archiveState struct {
	Complete bool `yaml:"complete"`
}

func marshalArchiveState(complete bool) []byte {
	b, err := yaml.Marshal(archiveState{Complete: complete})
	if err != nil {
		panic("session: marshal the archive state: " + err.Error())
	}
	return append([]byte("# Written by the meeting session of the office hub. complete is true when the hub stopped\n"+
		"# after a last write of every session.\n"), b...)
}

// pushLeaf adds the leaf hash of the next event to the tree.
func (st *state) pushLeaf(h []byte) {
	// A new leaf merges with every perfect subtree of the same size: one per trailing 1 bit of
	// the old size.
	r := h
	for i := len(st.leaves); i&1 == 1; i >>= 1 {
		r = merkle.NodeHash(st.frontier[len(st.frontier)-1], r)
		st.frontier = st.frontier[:len(st.frontier)-1]
	}
	st.frontier = append(st.frontier, r)
	st.leaves = append(st.leaves, h)
	st.head = nil
}

// root returns the root hash of the current log (RFC 9162): the perfect subtrees folded from
// the right.
func (st *state) root() []byte {
	if len(st.frontier) == 0 {
		return merkle.RootHash(nil)
	}
	r := st.frontier[len(st.frontier)-1]
	for i := len(st.frontier) - 2; i >= 0; i-- {
		r = merkle.NodeHash(st.frontier[i], r)
	}
	return r
}

// signedHead returns the signed tree head of the current log of a session. The caller holds
// st.mu. The head is computed once per size.
func (s *Service) signedHead(sid string, st *state) *sessionstreamv1.SignedTreeHead {
	if st.head == nil {
		n, root := uint64(len(st.leaves)), st.root()
		st.head = &sessionstreamv1.SignedTreeHead{SessionId: sid, Schema: st.schema, TreeSize: uint32(n), RootHash: root,
			Signature: ed25519.Sign(s.key, merkle.TreeHeadMessage(st.schema, sid, n, root)),
			PublicKey: s.key.Public().(ed25519.PublicKey)}
	}
	return st.head
}

// currentHead returns the signed head of the log of a session if the log still has n events,
// else nil.
func (s *Service) currentHead(sid string, n int) *sessionstreamv1.SignedTreeHead {
	st, err := s.lock(sid)
	if err != nil {
		return nil
	}
	defer st.mu.Unlock()
	if len(st.leaves) != n {
		return nil
	}
	return s.signedHead(sid, st)
}

// checkRestored fails while the hub waits for peers to fill in a restored session. The caller
// holds st.mu.
func (st *state) checkRestored() error {
	if !st.restoring {
		return nil
	}
	if st.broken != "" {
		return connect.NewError(connect.CodeDataLoss, "the stored log of the session does not verify ("+st.broken+
			"); a peer must offer its copy")
	}
	if !time.Now().Before(st.restoreUntil) {
		st.restoring = false
		return nil
	}
	return connect.NewError(connect.CodeUnavailable,
		"the hub restores the session after a restart and waits for a peer to fill in its copy; try again")
}

// sessionIDOf returns the session ID of a name in the paths of the archive (see ArchiveName).
func sessionIDOf(name string) string {
	if rest, ok := strings.CutPrefix(name, "="); ok {
		if b, err := base64.RawURLEncoding.DecodeString(rest); err == nil {
			return string(b)
		}
	}
	return name
}

// restore reads the sessions that have not ended and their signed tree heads back from the
// archive (dec-restore-from-peers, dec-session-eviction). It reads one session at a time, so the
// hub never holds the whole archive. A session that has ended stays in the archive: it is loaded
// and verified when a call needs it (loadStored). Every log that restore loads must verify
// against its head with the key of the hub before it is used. A log that verifies is the start of
// the session: its events keep their IDs, and the next write appends to the stored lines. A
// session that has not ended may have lost the events after the last write: unless the archive is
// complete (the hub stopped after a last write), commands wait up to RestoreWait for a peer to
// offer its copy (OfferLog). A log that does not verify is not used; its session takes no commands
// until a peer offers a copy.
func (s *Service) restore(ctx context.Context) error {
	a := s.arch
	paths, err := a.opts.Archive.List(ctx, "sessions")
	if err != nil {
		return fmt.Errorf("session: list the sessions in the archive: %w", err)
	}
	complete := false
	var names []string
	seen := map[string]bool{}
	for _, p := range paths {
		if p == ArchiveStateFile {
			files, err := a.opts.Archive.Read(ctx, p)
			if err != nil {
				return fmt.Errorf("session: read %s: %w", ArchiveStateFile, err)
			}
			var as archiveState
			if len(files) > 0 {
				if err := yaml.Unmarshal(files[0].Data, &as); err != nil {
					s.logf("restore: %s: %v; peers may fill in every session", ArchiveStateFile, err)
				}
			}
			complete = as.Complete
			continue
		}
		dir := path.Dir(p)
		if path.Dir(dir) != "sessions" || seen[dir] {
			continue
		}
		seen[dir] = true
		names = append(names, path.Base(dir))
	}
	until := time.Now().Add(a.opts.RestoreWait)
	var restored, waiting, broken, other, ended int
	for _, name := range names {
		files, err := a.opts.Archive.Read(ctx, "sessions/"+name)
		if err != nil {
			return fmt.Errorf("session: read session %s from the archive: %w", name, err)
		}
		var logData, headData []byte
		for _, f := range files {
			switch path.Base(f.Path) {
			case path.Base(ArchiveLogFile):
				logData = f.Data
			case path.Base(ArchiveTreeHeadFile):
				headData = f.Data
			}
		}
		if hasFinished(logData) {
			// Stays in the archive; the first call that needs it loads and verifies it.
			ended++
			continue
		}
		sid, st, err := s.restoreOne(name, logData, headData)
		if err != nil {
			s.logf("restore: session %q: %v; it takes no commands until a peer offers its copy", sid, err)
			st := newState(sessionstreamv1.Schema)
			st.loaded, st.restoring, st.broken = true, true, err.Error()
			s.sessions[sid] = st
			broken++
			continue
		}
		if st.schema != sessionstreamv1.Schema {
			other++
		}
		if st.schema != sessionstreamv1.Schema && !sessionstreamv1.MigratesToSchema(st.schema) {
			// Readable, but this hub never writes to it (dec-session-schema): no wait for peers.
			s.logf("restore: session %q: %s", sid, schemaMismatch(st.schema))
		} else if !st.ended && !complete && a.opts.RestoreWait > 0 {
			// Also a session of an older schema: its peers fill in, then the hub ends it with
			// the first write and migrates it (migrate).
			st.restoring, st.restoreUntil = true, until
			waiting++
		}
		s.sessions[sid] = st
		a.lines[sid] = &archivedLog{data: logData, count: len(st.leaves)}
		a.committed[sid] = len(st.leaves)
		restored++
	}
	s.logf("restore: %d sessions from the archive, %d wait up to %s for peers, %d do not verify, %d have another schema; "+
		"%d ended sessions stay in the archive", restored, waiting, a.opts.RestoreWait, broken, other, ended)
	if complete {
		// From now on the archive may miss events again until the next stop.
		if _, err := a.opts.Archive.Commit(ctx, storage.Change{Message: "Sessions: the hub started",
			Files: []storage.File{{Path: ArchiveStateFile, Data: marshalArchiveState(false)}}}); err != nil {
			return fmt.Errorf("session: write %s: %w", ArchiveStateFile, err)
		}
	}
	return nil
}

// hasFinished reports whether a stored log holds session.ended or import.completed: no peer
// follows it any more, and only the hub adds to it (the release, artifact notices and marks off
// the record after the end). A log that cannot be read has not finished: restore treats it like any
// other log and reports it.
func hasFinished(logData []byte) bool {
	evs, err := logfile.UnmarshalLines(logData)
	if err != nil {
		return false
	}
	for _, ev := range evs {
		if ev.GetSessionEnded() != nil || ev.GetImportCompleted() != nil {
			return true
		}
	}
	return false
}

// restoreOne verifies one stored session and loads it into the store and a new state.
func (s *Service) restoreOne(name string, logData, headData []byte) (string, *state, error) {
	st := newState(sessionstreamv1.Schema)
	sid, err := s.restoreInto(st, name, logData, headData)
	if err != nil {
		return sid, nil, err
	}
	return sid, st, nil
}

// restoreInto verifies one stored session and loads it into the store and into st, which must be
// empty. The session keeps the schema of its stored tree head (dec-session-schema).
func (s *Service) restoreInto(st *state, name string, logData, headData []byte) (string, error) {
	sid := sessionIDOf(name)
	if headData == nil || logData == nil {
		return sid, fmt.Errorf("the log or its tree head is missing")
	}
	head, err := logfile.UnmarshalTreeHead(headData)
	if err != nil {
		return sid, fmt.Errorf("read the tree head: %w", err)
	}
	if head.GetSessionId() != "" {
		sid = head.GetSessionId()
	}
	if ArchiveName(sid) != name {
		return sid, fmt.Errorf("the tree head is for session %q, not for %s", sid, name)
	}
	evs, err := logfile.UnmarshalLines(logData)
	if err != nil {
		return sid, fmt.Errorf("read the log: %w", err)
	}
	if err := s.verifyStored(evs, head); err != nil {
		return sid, err
	}
	st.schema = head.GetSchema()
	st.loaded = true
	for _, ev := range evs {
		stored, err := s.store.Append(sid, ev)
		if err != nil {
			return sid, err
		}
		if err := st.apply(stored); err != nil {
			return sid, err
		}
	}
	return sid, nil
}

// verifyStored checks a stored log against its stored tree head. A log of the schema of the hub
// verifies with merkle.VerifyEvents, its migrations included. A log of another schema is checked
// with the signature of its head and the leaves this hub computes: the hub serves and migrates it
// only if its leaves give the signed root hash, so every head and proof the hub signs for it
// later is right.
func (s *Service) verifyStored(evs []*sessionstreamv1.Event, head *sessionstreamv1.SignedTreeHead) error {
	key := s.key.Public().(ed25519.PublicKey)
	if head.GetSchema() == sessionstreamv1.Schema {
		return merkle.VerifyEvents(evs, head, key)
	}
	if err := merkle.VerifyTreeHeadSignature(head, key); err != nil {
		return err
	}
	if len(evs) != int(head.GetTreeSize()) {
		return fmt.Errorf("the log has %d events, the tree head %d", len(evs), head.GetTreeSize())
	}
	leaves, err := merkle.LeafHashes(head.GetSessionId(), evs)
	if err != nil {
		return err
	}
	if !bytes.Equal(merkle.RootHash(leaves), head.GetRootHash()) {
		return fmt.Errorf("the log has schema %q and does not give the root hash of its tree head "+
			"with the encoding of schema %q", head.GetSchema(), sessionstreamv1.Schema)
	}
	return nil
}

// OfferLog takes the missing events of a session from the copy of a peer
// (dec-restore-from-peers). See the contract in commands.proto.
//
// The copy must prove itself with a tree head signed by the hub key: the hub signs a head with
// every batch of the session stream, so a peer holds a head over its whole copy, also over the
// events the hub lost because it never wrote them to the archive. The hub checks the signature,
// that its own events up to after_event_id and the offered events give the root hash of that
// head, and that its own log and the copy are consistent (a consistency proof between its
// current head and the head of the copy). Only then it appends the events it misses, with their
// IDs. A copy that is not longer is a no-op.
func (s *Service) OfferLog(ctx context.Context, req *sessioncommandsv1.OfferLogRequest) (*sessioncommandsv1.OfferLogResponse, error) {
	sid := req.GetSessionId()
	if sid == "" {
		return nil, invalid("session_id is required")
	}
	caller, err := s.auth.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if caller.ParticipantID == "" || caller.StageSessionID != "" || caller.GuestSessionID != "" {
		return nil, connect.NewError(connect.CodePermissionDenied, "a stage link cannot offer a copy")
	}
	head := req.GetTreeHead()
	if head == nil {
		return nil, invalid("tree_head is required")
	}
	if head.GetSessionId() != sid {
		return nil, invalid("tree_head is for another session")
	}
	if err := merkle.VerifyTreeHeadSignature(head, s.key.Public().(ed25519.PublicKey)); err != nil {
		return nil, invalid("tree_head: " + err.Error())
	}
	m, after := int(head.GetTreeSize()), int(req.GetAfterEventId())
	if after > m {
		return nil, invalid("after_event_id is beyond tree_head.tree_size")
	}
	if len(req.GetEvents()) != m-after {
		return nil, invalid(fmt.Sprintf("want the events %d to %d, got %d events", after+1, m, len(req.GetEvents())))
	}

	st, err := s.lock(sid)
	if err != nil {
		return nil, err
	}
	defer st.mu.Unlock()
	// A copy has the schema of its session (dec-session-schema). A copy of an older schema is
	// taken only while the hub restores a session of that schema, so that the events that only
	// peers hold are not lost; the session migrates with the next write. A session whose stored
	// log does not verify takes the schema of the first copy that the hub can migrate.
	if st.broken != "" && len(st.leaves) == 0 && sessionstreamv1.MigratesToSchema(head.GetSchema()) {
		st.schema = head.GetSchema()
	}
	if head.GetSchema() != st.schema || (st.schema != sessionstreamv1.Schema && !st.restoring) {
		return nil, precondition("the copy has schema \"" + head.GetSchema() + "\", the session has schema \"" + st.schema +
			"\"; this hub has schema \"" + sessionstreamv1.Schema + "\" and takes a copy of an older schema only while it restores the session")
	}
	n := len(st.leaves)
	if after > n {
		return nil, connect.NewError(connect.CodeOutOfRange,
			fmt.Sprintf("after_event_id is beyond the last event of the hub (%d)", n))
	}
	leaves := make([][]byte, 0, m)
	leaves = append(leaves, st.leaves[:after]...)
	for i, ev := range req.GetEvents() {
		if ev.GetId() != uint32(after+i+1) {
			return nil, invalid(fmt.Sprintf("event at position %d has ID %d, not %d", i+1, ev.GetId(), after+i+1))
		}
		if ev.GetSessionId() != sid {
			return nil, invalid(fmt.Sprintf("event %d belongs to another session", ev.GetId()))
		}
		h, err := merkle.EventLeafHash(ev)
		if err != nil {
			return nil, invalid(err.Error())
		}
		leaves = append(leaves, h)
	}
	if !bytes.Equal(merkle.RootHash(leaves), head.GetRootHash()) {
		return nil, invalid("the events do not give the root hash of tree_head")
	}
	// The log of the hub and the copy must be consistent: the shorter one is a prefix of the
	// longer one. The proof is between the current head of the hub and the head of the copy.
	if n > 0 && m > 0 {
		own := s.signedHead(sid, st).GetRootHash()
		var err error
		if m >= n {
			err = merkle.VerifyConsistency(uint64(n), uint64(m), own, head.GetRootHash(), merkle.ConsistencyProof(leaves, n))
		} else {
			err = merkle.VerifyConsistency(uint64(m), uint64(n), head.GetRootHash(), own, merkle.ConsistencyProof(st.leaves, m))
		}
		if err != nil {
			return nil, precondition("the copy does not extend the log of the hub: " + err.Error())
		}
	}
	if m <= n {
		return &sessioncommandsv1.OfferLogResponse{TreeHead: s.signedHead(sid, st)}, nil
	}
	for _, ev := range req.GetEvents()[n-after:] {
		stored, err := s.store.Append(sid, ev)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, "append to session log: "+err.Error())
		}
		if err := st.apply(stored); err != nil {
			return nil, err
		}
		s.markDirty(sid, stored.GetType())
	}
	st.restoring, st.broken = false, ""
	s.logf("restore: session %q: %s filled in the events %d to %d", sid, caller.ParticipantID, n+1, m)
	return &sessioncommandsv1.OfferLogResponse{Accepted: true, TreeHead: s.signedHead(sid, st)}, nil
}
