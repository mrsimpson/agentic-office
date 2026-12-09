package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	portalweb "github.com/mrsimpson/agentic-office/hub/portal/web"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
)

func cmdSay(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		text := strings.Join(args, " ")
		if strings.TrimSpace(text) == "" {
			return usagef("usage: office say <text>")
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.Say(e.ctx, sid, text)
		})
	}
}

func parseEventID(s string) (uint32, error) {
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil || n == 0 {
		return 0, usagef("%q is not an event ID", s)
	}
	return uint32(n), nil
}

func cmdOffTheRecord(e *env, fs *flag.FlagSet) func([]string) error {
	last := fs.Bool("last", false, "mark the last own sentence off the record, if it is not yet (read from the local log)")
	return func(args []string) error {
		if *last == (len(args) == 1) || len(args) > 1 {
			return usagef("usage: office utterance off-the-record <event-id> | --last")
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			if *last {
				return c.MarkOffTheRecordLast(e.ctx, sid)
			}
			id, err := parseEventID(args[0])
			if err != nil {
				return nil, err
			}
			return c.MarkOffTheRecord(e.ctx, sid, id)
		})
	}
}

func cmdCorrect(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the corrected text from this file (- for stdin)")
	return func(args []string) error {
		const usage = "usage: office utterance correct <event-id> <text> | --file <path>"
		if len(args) == 0 {
			return usagef(usage)
		}
		id, err := parseEventID(args[0])
		if err != nil {
			return err
		}
		text, err := e.readText(args[1:], *file)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return usagef(usage)
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.CorrectUtterance(e.ctx, sid, id, strings.TrimSpace(text))
		})
	}
}

func cmdTurnEnd(e *env, fs *flag.FlagSet) func([]string) error {
	who := fs.String("participant", "", "participant whose turn ended (default: you)")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.TurnEnd(e.ctx, sid, *who)
		})
	}
}

func cmdSilenceLong(e *env, fs *flag.FlagSet) func([]string) error {
	d := fs.Duration("duration", 0, "length of the silence, for example 10s")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		if *d <= 0 {
			return usagef("--duration is required")
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.SilenceLong(e.ctx, sid, *d)
		})
	}
}

func cmdAddressed(e *env, fs *flag.FlagSet) func([]string) error {
	who := fs.String("participant", "", "participant whose name was mentioned")
	utt := fs.Uint("utterance", 0, "event ID of the utterance that mentioned the name")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		if *who == "" || *utt == 0 {
			return usagef("--participant and --utterance are required")
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.Addressed(e.ctx, sid, *who, uint32(*utt))
		})
	}
}

func cmdRaiseHand(e *env, fs *flag.FlagSet) func([]string) error {
	topic := fs.String("topic", "", "what you want to say")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.RaiseHand(e.ctx, sid, *topic)
		})
	}
}

// readText returns the positional text or the content of file ("-" is stdin).
func (e *env) readText(args []string, file string) (string, error) {
	switch {
	case file != "" && len(args) > 0:
		return "", usagef("give the text or --file, not both")
	case file == "-":
		b, err := io.ReadAll(e.stdin)
		return string(b), err
	case file != "":
		b, err := os.ReadFile(file)
		return string(b), err
	}
	return strings.Join(args, " "), nil
}

func cmdMinutes(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the minutes from this file (- for stdin)")
	return func(args []string) error {
		text, err := e.readText(args, *file)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return usagef("usage: office minutes update <text> | --file F")
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.UpdateMinutes(e.ctx, sid, text)
		})
	}
}

func cmdStageFocus(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("usage: office stage focus <artifact-id>")
		}
		return e.sessionCommand(func(c coreapi.Client, sid string) (*sessioncommandsv1.CommandResult, error) {
			return c.FocusArtifact(e.ctx, sid, args[0])
		})
	}
}

// withPortalAddress adds the address of the portal page of the session in the tenant of the
// client to a stage link, as the parameter "portal". The stage shows it as a link and holds no
// knowledge of the portal. The address has no credential: the portal asks for its own sign-in.
// Without a tenant, the link stays as it is.
func (e *env) withPortalAddress(stageURL, sessionID string) string {
	u, err := url.Parse(stageURL)
	if e.cfg.Tenant == "" || err != nil {
		return stageURL
	}
	q := u.Query()
	q.Set("portal", portalweb.SessionPath(e.cfg.Tenant, sessionID))
	u.RawQuery = q.Encode()
	return u.String()
}

func cmdStageLink(e *env, fs *flag.FlagSet) func([]string) error {
	readOnly := fs.Bool("read-only", false, "a link without your identity: its page has no message box and cannot send anything")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid, err := e.sessionID(c)
		if err != nil {
			return err
		}
		res, err := c.StageLink(e.ctx, sid, *readOnly)
		if err != nil {
			return err
		}
		link := e.withPortalAddress(res.GetUrl(), sid)
		if e.json {
			e.printJSON(map[string]any{"url": link, "expiresAt": res.GetExpiresAt().AsTime().Format(time.RFC3339), "readOnly": *readOnly})
		} else {
			fmt.Fprintln(e.stdout, link)
		}
		return nil
	}
}

// cmdMeetingInvite is "office meeting invite": an invitation link for one guest (dec-guest-access).
func cmdMeetingInvite(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid, err := e.sessionID(c)
		if err != nil {
			return err
		}
		res, err := c.InviteGuest(e.ctx, sid)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"url": res.GetUrl(), "expiresAt": res.GetExpiresAt().AsTime().Format(time.RFC3339)})
			return nil
		}
		fmt.Fprintln(e.stdout, res.GetUrl())
		fmt.Fprintln(e.stderr, "Give this link to one guest. It works once and lets the guest ask to join; "+
			"you admit the guest by name with \"office meeting admit\".")
		return nil
	}
}

// cmdMeetingGuests is "office meeting guests": the guests who wait for the admission
// (dec-guest-access).
func cmdMeetingGuests(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid, err := e.sessionID(c)
		if err != nil {
			return err
		}
		gs, err := c.WaitingGuests(e.ctx, sid)
		if err != nil {
			return err
		}
		if e.json {
			out := []map[string]any{}
			for _, g := range gs {
				out = append(out, map[string]any{"guestId": g.GetGuestId(), "displayName": g.GetDisplayName(),
					"since": g.GetSince().AsTime().UTC().Format(time.RFC3339)})
			}
			e.printJSON(map[string]any{"waiting": out})
			return nil
		}
		for _, g := range gs {
			fmt.Fprintf(e.stdout, "%s\t%s\twaits since %s\n", g.GetGuestId(), g.GetDisplayName(), g.GetSince().AsTime().UTC().Format(time.RFC3339))
		}
		if len(gs) == 0 {
			fmt.Fprintln(e.stderr, "Nobody waits. Only a human member who is in the session sees the waiting room.")
		}
		return nil
	}
}

// guestID reads the ID of a guest from the arguments of "meeting admit" and "meeting remove".
func guestID(args []string, use string) (string, error) {
	if len(args) != 1 || !strings.HasPrefix(args[0], "guest:") {
		return "", usagef("usage: office %s; the ID of a guest starts with \"guest:\": \"office meeting guests\" and your stage show it", use)
	}
	return args[0], nil
}

// cmdMeetingAdmit is "office meeting admit": it admits a guest who waits (dec-guest-access).
func cmdMeetingAdmit(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		id, err := guestID(args, "meeting admit <guest ID>")
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid, err := e.sessionID(c)
		if err != nil {
			return err
		}
		if err := c.AdmitGuest(e.ctx, sid, id); err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"guestId": id, "admitted": true})
		} else {
			fmt.Fprintf(e.stdout, "admitted %s\n", id)
		}
		return nil
	}
}

// cmdMeetingRemove is "office meeting remove": it sends a waiting guest away or removes an
// admitted guest from the session (dec-guest-access).
func cmdMeetingRemove(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		id, err := guestID(args, "meeting remove <guest ID>")
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid, err := e.sessionID(c)
		if err != nil {
			return err
		}
		res, err := c.RemoveGuest(e.ctx, sid, id)
		if err != nil {
			return err
		}
		if e.json {
			out := map[string]any{"guestId": id, "removed": true}
			if res.GetEvent() != nil {
				out["event"], out["duplicate"] = eventJSON(res.GetEvent()), res.GetDuplicate()
			}
			e.printJSON(out)
			return nil
		}
		if res.GetEvent() != nil {
			fmt.Fprintf(e.stdout, "removed %s from the session (event %d)\n", id, res.GetEvent().GetId())
		} else {
			fmt.Fprintf(e.stdout, "sent %s away\n", id)
		}
		return nil
	}
}

// Slide decks (if-slides-api). A deck is a file in the Slidev format at "slides/<name>.md" in the
// archive. The text is a local file or stdin.

func (e *env) readDeck(path string) (string, error) {
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(e.stdin)
	} else {
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", usagef("the deck is empty")
	}
	return string(b), nil
}

func (e *env) printDeck(path, version string, staged, duplicate bool) {
	if e.json {
		e.printJSON(map[string]any{"path": path, "version": version, "staged": staged, "duplicate": duplicate})
		return
	}
	fmt.Fprintln(e.stdout, version)
}

func cmdSlidesCreate(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if len(args) != 2 {
			return usagef("usage: office slides create <slides/name.md> <deck.md | ->")
		}
		text, err := e.readDeck(args[1])
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.CreateDeck(e.ctx, args[0], text, e.session)
		if err != nil {
			return err
		}
		e.printDeck(res.GetDeck().GetPath(), res.GetDeck().GetVersion(), res.GetDeck().GetStaged(), res.GetDuplicate())
		return nil
	}
}

func cmdSlidesChange(e *env, fs *flag.FlagSet) func([]string) error {
	base := fs.String("base", "", "the version of the deck that you read (required)")
	return func(args []string) error {
		if len(args) != 2 || *base == "" {
			return usagef("usage: office slides change <slides/name.md> <deck.md | -> --base VERSION")
		}
		text, err := e.readDeck(args[1])
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.ChangeDeck(e.ctx, args[0], text, *base, e.session)
		if err != nil {
			return err
		}
		e.printDeck(res.GetDeck().GetPath(), res.GetDeck().GetVersion(), res.GetDeck().GetStaged(), res.GetDuplicate())
		return nil
	}
}

func cmdSlidesRemove(e *env, fs *flag.FlagSet) func([]string) error {
	base := fs.String("base", "", "the version of the deck that you read (required)")
	return func(args []string) error {
		if len(args) != 1 || *base == "" {
			return usagef("usage: office slides remove <slides/name.md> --base VERSION --session S")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.RemoveDeck(e.ctx, args[0], *base, e.session)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"path": args[0], "duplicate": res.GetDuplicate()})
		} else {
			fmt.Fprintf(e.stdout, "%s removed\n", args[0])
		}
		return nil
	}
}

// recordJSON returns a record (a decision, minutes or a note) in the JSON form of its contract.
func recordJSON(m proto.Message) json.RawMessage { return coreapi.MessageJSON(m) }

// oneLine returns a text on one line, for the text output of lists.
func oneLine(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "\n", " ") }

// listLine is the text output of one record in a list: "#ID who: text". A staged record says so,
// and a stub (a staged record that the caller may not read) shows only its ID.
func listLine(id uint32, stub, staged bool, who, text string) string {
	switch {
	case stub:
		return fmt.Sprintf("#%d (waits for the release of its session)", id)
	case staged:
		return fmt.Sprintf("#%d %s (staged): %s", id, who, oneLine(text))
	}
	return fmt.Sprintf("#%d %s: %s", id, who, oneLine(text))
}

// readRecordText reads the text of a new record from the arguments or --file.
func (e *env) readRecordText(args []string, file, use string) (string, error) {
	text, err := e.readText(args, file)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		return "", usagef("usage: office %s <text> | --file F", use)
	}
	return text, nil
}

// listFlags adds the flags of the list commands: the cursor and the limit.
func listFlags(fs *flag.FlagSet, what string) (after, limit *uint) {
	after = fs.Uint("after", 0, "only "+what+" with an ID greater than this")
	limit = fs.Uint("limit", 0, "at most this many "+what+" (0: the hub's default)")
	return after, limit
}

// decisionFlags adds the flags of the optional parts of a decision (Nygard's Architecture Decision
// Record): --title, --context, --consequences, --supersedes, and --context-file and
// --consequences-file for long texts. The returned function reads them after the parse.
func decisionFlags(e *env, fs *flag.FlagSet) func() (coreapi.DecisionSections, error) {
	title := fs.String("title", "", "a short name of the decision on one line")
	context := fs.String("context", "", "why the team decided this, in Markdown")
	contextFile := fs.String("context-file", "", "read the context from this file (- for stdin)")
	consequences := fs.String("consequences", "", "what follows from the decision, in Markdown")
	consequencesFile := fs.String("consequences-file", "", "read the consequences from this file (- for stdin)")
	var supersedes stringList
	fs.Var(&supersedes, "supersedes", "ID of an earlier decision that this one replaces; repeat it or give IDs separated by commas")
	return func() (coreapi.DecisionSections, error) {
		var d coreapi.DecisionSections
		d.Title = *title
		var err error
		if d.Context, err = e.longText(*context, *contextFile, "context"); err != nil {
			return d, err
		}
		if d.Consequences, err = e.longText(*consequences, *consequencesFile, "consequences"); err != nil {
			return d, err
		}
		for _, v := range supersedes {
			for _, part := range strings.Split(v, ",") {
				n, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(part), "#"), 10, 32)
				if err != nil || n == 0 {
					return d, usagef("--supersedes: %q is not a decision ID", part)
				}
				d.Supersedes = append(d.Supersedes, uint32(n))
			}
		}
		return d, nil
	}
}

// longText returns a text from its flag or from its file flag, not both.
func (e *env) longText(value, file, name string) (string, error) {
	if value != "" && file != "" {
		return "", usagef("give --%s or --%s-file, not both", name, name)
	}
	if file == "" {
		return value, nil
	}
	return e.readText(nil, file)
}

func cmdDecisionRecord(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the text from this file (- for stdin)")
	sections := decisionFlags(e, fs)
	return func(args []string) error {
		text, err := e.readRecordText(args, *file, "decision record")
		if err != nil {
			return err
		}
		d, err := sections()
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		// Only an explicit --session links the decision to a session.
		res, err := c.RecordDecision(e.ctx, text, e.session, d)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"decision": recordJSON(res.GetDecision()), "duplicate": res.GetDuplicate()})
		} else {
			fmt.Fprintf(e.stdout, "decision %d\n", res.GetDecision().GetId())
		}
		return nil
	}
}

func cmdDecisionList(e *env, fs *flag.FlagSet) func([]string) error {
	after, limit := listFlags(fs, "decisions")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		ds, err := c.ListDecisions(e.ctx, uint32(*after), e.session, uint32(*limit))
		if err != nil {
			return err
		}
		if e.json {
			out := make([]any, len(ds))
			for i, d := range ds {
				out[i] = recordJSON(d)
			}
			e.printJSON(map[string]any{"decisions": out})
			return nil
		}
		for _, d := range ds {
			fmt.Fprintln(e.stdout, decisionLine(d))
		}
		return nil
	}
}

// decisionLine is the text output of one decision in a list: the line of every record, with the
// title before the text and the links to the decisions that it replaces or that replace it.
func decisionLine(d interface {
	GetId() uint32
	GetStub() bool
	GetStaged() bool
	GetAuthorParticipantId() string
	GetText() string
	GetTitle() string
	GetSupersedes() []uint32
	GetSupersededBy() []uint32
}) string {
	text := d.GetText()
	if d.GetTitle() != "" {
		text = d.GetTitle() + ": " + text
	}
	line := listLine(d.GetId(), d.GetStub(), d.GetStaged(), d.GetAuthorParticipantId(), text)
	if len(d.GetSupersedes()) > 0 {
		line += " [replaces " + idList(d.GetSupersedes()) + "]"
	}
	if len(d.GetSupersededBy()) > 0 {
		line += " [replaced by " + idList(d.GetSupersededBy()) + "]"
	}
	return line
}

// idList writes record IDs as "#3, #4".
func idList(ids []uint32) string {
	parts := make([]string, len(ids))
	for i, n := range ids {
		parts[i] = "#" + strconv.FormatUint(uint64(n), 10)
	}
	return strings.Join(parts, ", ")
}

// originalTimeUsage describes --original-time of "note add" and "note change".
const originalTimeUsage = "when the statement of the note was made in an imported conversation, in RFC 3339 " +
	"(for example 2026-03-02T09:00:00Z); it must lie in the original period of the session"

// originalTime reads the value of --original-time. An empty value is the zero time.
func originalTime(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return time.Time{}, usagef("--original-time %q is not a time in RFC 3339, for example 2026-03-02T09:00:00Z", v)
	}
	return t, nil
}

func cmdNoteAdd(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the text from this file (- for stdin)")
	var tags stringList
	fs.Var(&tags, "tag", "a tag of the note; repeat it for more tags")
	originalFlag := fs.String("original-time", "", originalTimeUsage)
	return func(args []string) error {
		text, err := e.readRecordText(args, *file, "note add")
		if err != nil {
			return err
		}
		original, err := originalTime(*originalFlag)
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		// Only an explicit --session links the note to a session.
		res, err := c.AddNote(e.ctx, text, e.session, tags, original)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"note": recordJSON(res.GetNote()), "duplicate": res.GetDuplicate()})
		} else {
			fmt.Fprintf(e.stdout, "note %d\n", res.GetNote().GetId())
		}
		return nil
	}
}

func cmdNoteList(e *env, fs *flag.FlagSet) func([]string) error {
	after, limit := listFlags(fs, "notes")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		ns, err := c.ListNotes(e.ctx, uint32(*after), e.session, uint32(*limit))
		if err != nil {
			return err
		}
		if e.json {
			out := make([]any, len(ns))
			for i, n := range ns {
				out[i] = recordJSON(n)
			}
			e.printJSON(map[string]any{"notes": out})
			return nil
		}
		for _, n := range ns {
			fmt.Fprintln(e.stdout, listLine(n.GetId(), n.GetStub(), n.GetStaged(), n.GetAuthorParticipantId(), n.GetText()))
		}
		return nil
	}
}

// cmdIngestSet sets or clears the ingested date of a session or of a source (dec-ingest-state).
func cmdIngestSet(e *env, fs *flag.FlagSet) func([]string) error {
	source := fs.String("source", "", "the path of a released source without a session, for example notes/000012.md")
	untilFlag := fs.String("until", "", "the time up to which you read the sources, in RFC 3339 (for example 2026-12-08T09:00:00Z)")
	clear := fs.Bool("clear", false, "remove the ingested date")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		if (e.session == "") == (*source == "") {
			return usagef("name either --session or --source")
		}
		if (*untilFlag == "") == !*clear {
			return usagef("give either --until or --clear")
		}
		var until time.Time
		if *untilFlag != "" {
			t, err := time.Parse(time.RFC3339Nano, *untilFlag)
			if err != nil {
				return usagef("--until %q is not a time in RFC 3339, for example 2026-12-08T09:00:00Z", *untilFlag)
			}
			until = t
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.SetIngestedDate(e.ctx, e.session, *source, until)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"state": coreapi.MessageJSON(res.GetState()), "unchanged": res.GetUnchanged()})
			return nil
		}
		fmt.Fprintln(e.stdout, ingestLine(res.GetState()))
		return nil
	}
}

// cmdIngestShow prints the ingested date of a session or of a source.
func cmdIngestShow(e *env, fs *flag.FlagSet) func([]string) error {
	source := fs.String("source", "", "the path of a source without a session, for example notes/000012.md")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		if (e.session == "") == (*source == "") {
			return usagef("name either --session or --source")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		st, err := c.GetIngestState(e.ctx, e.session, *source)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"state": coreapi.MessageJSON(st)})
			return nil
		}
		fmt.Fprintln(e.stdout, ingestLine(st))
		return nil
	}
}

// ingestState is what ingestLine needs of an ingest state of the client core.
type ingestState interface {
	GetSessionId() string
	GetSource() string
	GetIngestedUntil() *timestamppb.Timestamp
}

// ingestLine is the line of an ingest state: its target and its ingested date, or "none".
func ingestLine(st ingestState) string {
	target := "session " + st.GetSessionId()
	if st.GetSource() != "" {
		target = st.GetSource()
	}
	if st.GetIngestedUntil() == nil {
		return target + ": no ingested date"
	}
	return target + ": ingested until " + st.GetIngestedUntil().AsTime().UTC().Format(time.RFC3339)
}

// cmdMinutesShow prints the stored minutes of an ended session: the session given as argument,
// else --session, else the only session joined from this machine.
func cmdMinutesShow(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if len(args) > 1 {
			return usagef("usage: office minutes show [<session>]")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid := ""
		if len(args) == 1 {
			sid = args[0]
		} else if sid, err = e.sessionID(c); err != nil {
			return err
		}
		m, err := c.GetMinutes(e.ctx, sid)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"minutes": recordJSON(m)})
			return nil
		}
		text := m.GetText()
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		_, err = io.WriteString(e.stdout, text)
		return err
	}
}

func cmdMinutesList(e *env, fs *flag.FlagSet) func([]string) error {
	after, limit := listFlags(fs, "minutes")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		ms, err := c.ListMinutes(e.ctx, uint32(*after), e.session, uint32(*limit))
		if err != nil {
			return err
		}
		if e.json {
			out := make([]any, len(ms))
			for i, m := range ms {
				out[i] = recordJSON(m)
			}
			e.printJSON(map[string]any{"minutes": out})
			return nil
		}
		for _, m := range ms {
			fmt.Fprintln(e.stdout, listLine(m.GetId(), m.GetStub(), m.GetStaged(), m.GetSessionId()+" "+m.GetAuthorParticipantId(), m.GetText()))
		}
		return nil
	}
}

// cmdEvents reads the events after a cursor from the server (dec-events-from-cursor). It prints
// them in the line format of the local log, so the same filters work.
func cmdEvents(e *env, fs *flag.FlagSet) func([]string) error {
	after := fs.Uint("after", 0, "only events with an ID greater than this (the cursor)")
	limit := fs.Uint("limit", 0, "at most this many events (0: the server's default, at most 1000)")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		sid, err := e.sessionID(c)
		if err != nil {
			return err
		}
		evs, more, err := c.Events(e.ctx, sid, uint32(*after), uint32(*limit))
		if err != nil {
			return err
		}
		if e.json {
			out := make([]any, len(evs))
			for i, ev := range evs {
				out[i] = coreapi.EventJSON(ev)
			}
			e.printJSON(map[string]any{"events": out, "more": more})
			return nil
		}
		for _, ev := range evs {
			fmt.Fprintln(e.stdout, string(coreapi.EventJSON(ev)))
		}
		if more {
			fmt.Fprintln(e.stderr, "more events: read again with --after", evs[len(evs)-1].GetId())
		}
		return nil
	}
}

// Documents (if-document-api). The text is the positional text after the path, or --file.

func cmdDocumentCreate(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the content from this file (- for stdin)")
	return func(args []string) error {
		if len(args) < 1 {
			return usagef("usage: office document create <path> <text> | --file F")
		}
		text, err := e.readText(args[1:], *file)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return usagef("usage: office document create <path> <text> | --file F")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.CreateDocument(e.ctx, args[0], text, e.session)
		if err != nil {
			return err
		}
		return e.printDocument(res.GetDocument().GetPath(), res.GetDocument().GetVersion(), res.GetDocument().GetStaged(), res.GetDuplicate(), res.GetHints())
	}
}

func cmdDocumentChange(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the content from this file (- for stdin)")
	base := fs.String("base", "", "the version of the document that you read (required)")
	return func(args []string) error {
		if len(args) < 1 || *base == "" {
			return usagef("usage: office document change <path> --base VERSION <text> | --file F")
		}
		text, err := e.readText(args[1:], *file)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return usagef("usage: office document change <path> --base VERSION <text> | --file F")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.ChangeDocument(e.ctx, args[0], text, *base, e.session)
		if err != nil {
			return err
		}
		return e.printDocument(res.GetDocument().GetPath(), res.GetDocument().GetVersion(), res.GetDocument().GetStaged(), res.GetDuplicate(), res.GetHints())
	}
}

func cmdDocumentRemove(e *env, fs *flag.FlagSet) func([]string) error {
	base := fs.String("base", "", "the version of the document that you read (required)")
	return func(args []string) error {
		if len(args) != 1 || *base == "" {
			return usagef("usage: office document remove <path> --base VERSION --session S")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.RemoveDocument(e.ctx, args[0], *base, e.session)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"path": args[0], "duplicate": res.GetDuplicate()})
		} else {
			fmt.Fprintf(e.stdout, "%s removed\n", args[0])
		}
		return nil
	}
}

// printDocument prints the result of a create or a change: the version, or JSON. The hints of
// the hub, such as a link that leads nowhere, go to stderr as "hint:" lines, or into the field
// hints of the JSON.
func (e *env) printDocument(path, version string, staged, duplicate bool, hints []string) error {
	if e.json {
		e.printJSON(map[string]any{"path": path, "version": version, "staged": staged, "duplicate": duplicate, "hints": nonNil(hints)})
		return nil
	}
	fmt.Fprintln(e.stdout, version)
	for _, h := range hints {
		fmt.Fprintln(e.stderr, "hint: "+h)
	}
	return nil
}

// nonNil returns s, or an empty list for nil, so JSON shows [] and not null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func cmdDocumentGet(e *env, fs *flag.FlagSet) func([]string) error {
	out := fs.String("out", "", "write the content to this file (default: stdout)")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("usage: office document get <path> [--out FILE]")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		f, err := c.ReadFile(e.ctx, args[0])
		if err != nil {
			return err
		}
		switch {
		case *out != "":
			if err := os.WriteFile(*out, f.GetContent(), 0o600); err != nil {
				return err
			}
			if e.json {
				e.printJSON(map[string]any{"path": f.GetPath(), "version": f.GetVersion(), "file": *out})
			}
		case e.json:
			e.printJSON(map[string]any{"path": f.GetPath(), "version": f.GetVersion(), "staged": f.GetStaged(), "content": string(f.GetContent())})
		default:
			_, err = e.stdout.Write(f.GetContent())
			return err
		}
		return nil
	}
}

func cmdDocumentList(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		dir := "documents"
		switch len(args) {
		case 1:
			dir = args[0]
		case 0:
		default:
			return usagef("usage: office document list [<dir>]")
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		files, err := c.ListFiles(e.ctx, dir)
		if err != nil {
			return err
		}
		if e.json {
			list := make([]map[string]any, 0, len(files))
			for _, f := range files {
				list = append(list, map[string]any{"path": f.GetPath(), "version": f.GetVersion(), "staged": f.GetStaged()})
			}
			e.printJSON(map[string]any{"files": list})
			return nil
		}
		for _, f := range files {
			fmt.Fprintf(e.stdout, "%s\t%s\n", f.GetPath(), f.GetVersion())
		}
		return nil
	}
}

func cmdPortalLink(e *env, fs *flag.FlagSet) func([]string) error {
	open := fs.Bool("open", false, "open the link in the default browser")
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		tenant := e.cfg.Tenant
		res, err := c.CreatePortalLink(e.ctx, tenant)
		if connect.CodeOf(err) == connect.CodeNotFound && tenant != "" {
			return fmt.Errorf("you are not a member of the tenant %q: name another one with --tenant, or open the start page with --tenant \"\"", tenant)
		}
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"url": res.GetUrl(), "expiresAt": res.GetExpiresAt().AsTime().Format(time.RFC3339)})
		} else {
			fmt.Fprintln(e.stdout, res.GetUrl())
		}
		if *open {
			if err := openBrowser(res.GetUrl()); err != nil {
				return fmt.Errorf("could not open the portal in the browser: %w", err)
			}
		}
		return nil
	}
}

// cmdSessionList lists the sessions that the participant may see (if-session-list).
func cmdSessionList(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		ss, err := c.ListSessions(e.ctx)
		if err != nil {
			return err
		}
		if e.json {
			out := make([]any, len(ss))
			for i, s := range ss {
				out[i] = recordJSON(s)
			}
			e.printJSON(map[string]any{"sessions": out})
			return nil
		}
		for _, s := range ss {
			end := "running"
			if s.GetEndedAt() != nil {
				end = s.GetEndedAt().AsTime().UTC().Format(time.RFC3339)
			}
			last := "-"
			if s.GetLastMessageAt() != nil {
				last = s.GetLastMessageAt().AsTime().UTC().Format(time.RFC3339)
			}
			var who []string
			for _, p := range s.GetParticipants() {
				who = append(who, p.GetParticipantId())
			}
			mark := ""
			if s.GetImported() {
				mark = " (imported)"
				if from, to := s.GetOriginalStartedAt(), s.GetOriginalEndedAt(); from != nil && to != nil {
					mark = " (imported, original " + from.AsTime().UTC().Format(time.RFC3339) + " to " + to.AsTime().UTC().Format(time.RFC3339) + ")"
				}
			}
			if t := oneLine(s.GetTitle()); t != "" {
				mark += " " + strconv.Quote(t)
			}
			fmt.Fprintf(e.stdout, "%s%s\t%s\t%s\t%s\t%s\n", s.GetSessionId(), mark, s.GetStartedAt().AsTime().UTC().Format(time.RFC3339), end,
				last, strings.Join(who, ", "))
		}
		return nil
	}
}

// recordID reads the ID of a record from the first argument.
func recordID(args []string, use string) (uint32, []string, error) {
	if len(args) == 0 {
		return 0, nil, usagef("usage: office %s", use)
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(args[0], "#"), 10, 32)
	if err != nil || n == 0 {
		return 0, nil, usagef("the ID %q is not a record ID; usage: office %s", args[0], use)
	}
	return uint32(n), args[1:], nil
}

// cmdRecordChange is "decision change", "note change" and "minutes change": they change a staged
// record of the session --session before its release.
func cmdRecordChange(what string, tagged bool, change func(e *env, c coreapi.Client, id uint32, text string, tags []string, original time.Time) (proto.Message, bool, error)) func(*env, *flag.FlagSet) func([]string) error {
	return func(e *env, fs *flag.FlagSet) func([]string) error {
		file := fs.String("file", "", "read the text from this file (- for stdin)")
		var tags stringList
		originalFlag := new(string)
		if tagged {
			fs.Var(&tags, "tag", "a tag of the note; repeat it for more tags. The tags replace the old ones")
			originalFlag = fs.String("original-time", "", originalTimeUsage+". Without it, the note keeps its original time")
		}
		use := what + " change <id> <text> | --file F --session S"
		return func(args []string) error {
			id, rest, err := recordID(args, use)
			if err != nil {
				return err
			}
			text, err := e.readRecordText(rest, *file, what+" change <id>")
			if err != nil {
				return err
			}
			c, err := e.client()
			if err != nil {
				return err
			}
			original, err := originalTime(*originalFlag)
			if err != nil {
				return err
			}
			r, dup, err := change(e, c, id, text, tags, original)
			if err != nil {
				return err
			}
			if e.json {
				e.printJSON(map[string]any{what: recordJSON(r), "duplicate": dup})
			} else {
				fmt.Fprintf(e.stdout, "%s %d changed\n", what, id)
			}
			return nil
		}
	}
}

// cmdDecisionChange is "decision change": it replaces the text and the optional parts of a staged
// decision. A part that the command leaves out becomes empty.
func cmdDecisionChange(e *env, fs *flag.FlagSet) func([]string) error {
	file := fs.String("file", "", "read the text from this file (- for stdin)")
	sections := decisionFlags(e, fs)
	use := "decision change <id> <text> | --file F --session S"
	return func(args []string) error {
		id, rest, err := recordID(args, use)
		if err != nil {
			return err
		}
		text, err := e.readRecordText(rest, *file, "decision change <id>")
		if err != nil {
			return err
		}
		d, err := sections()
		if err != nil {
			return err
		}
		c, err := e.client()
		if err != nil {
			return err
		}
		res, err := c.ChangeDecision(e.ctx, id, e.session, text, d)
		if err != nil {
			return err
		}
		if e.json {
			e.printJSON(map[string]any{"decision": recordJSON(res.GetDecision()), "duplicate": res.GetDuplicate()})
		} else {
			fmt.Fprintf(e.stdout, "decision %d changed\n", id)
		}
		return nil
	}
}

// cmdRecordRemove is "decision remove", "note remove" and "minutes remove": they remove a staged
// record of the session --session before its release.
func cmdRecordRemove(what string, remove func(e *env, c coreapi.Client, id uint32) (bool, error)) func(*env, *flag.FlagSet) func([]string) error {
	return func(e *env, fs *flag.FlagSet) func([]string) error {
		return func(args []string) error {
			id, rest, err := recordID(args, what+" remove <id> --session S")
			if err != nil {
				return err
			}
			if err := noArgs(rest); err != nil {
				return err
			}
			c, err := e.client()
			if err != nil {
				return err
			}
			dup, err := remove(e, c, id)
			if err != nil {
				return err
			}
			if e.json {
				e.printJSON(map[string]any{"id": id, "duplicate": dup})
			} else {
				fmt.Fprintf(e.stdout, "%s %d removed\n", what, id)
			}
			return nil
		}
	}
}

var (
	cmdDecisionRemove = cmdRecordRemove("decision", func(e *env, c coreapi.Client, id uint32) (bool, error) {
		res, err := c.RemoveDecision(e.ctx, id, e.session)
		return res.GetDuplicate(), err
	})
	cmdNoteChange = cmdRecordChange("note", true, func(e *env, c coreapi.Client, id uint32, text string, tags []string, original time.Time) (proto.Message, bool, error) {
		res, err := c.ChangeNote(e.ctx, id, e.session, text, tags, original)
		return res.GetNote(), res.GetDuplicate(), err
	})
	cmdNoteRemove = cmdRecordRemove("note", func(e *env, c coreapi.Client, id uint32) (bool, error) {
		res, err := c.RemoveNote(e.ctx, id, e.session)
		return res.GetDuplicate(), err
	})
	cmdMinutesChange = cmdRecordChange("minutes", false, func(e *env, c coreapi.Client, id uint32, text string, _ []string, _ time.Time) (proto.Message, bool, error) {
		res, err := c.ChangeMinutes(e.ctx, id, e.session, text)
		return res.GetMinutes(), res.GetDuplicate(), err
	})
	cmdMinutesRemove = cmdRecordRemove("minutes", func(e *env, c coreapi.Client, id uint32) (bool, error) {
		res, err := c.RemoveMinutes(e.ctx, id, e.session)
		return res.GetDuplicate(), err
	})
)
