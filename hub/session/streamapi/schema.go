package sessionstreamv1

// Schema is the schema of the session contract that this code implements (dec-session-schema).
// A session belongs to one schema while participants are in it: the one it was started with. Its
// signed tree heads carry the schema (SignedTreeHead.schema), and the signature covers it. A
// session of an older schema that nobody follows moves to this schema with one session.migrated
// event per step (Migrations).
//
// The form is "<Protobuf package>/<revision>". Increase the revision with every change of the
// events, of their encoding or of their stored line (package logfile), for example a new field in
// an event, and add the step to Migrations. A new Protobuf package (office.sessionstream.v2)
// starts again at revision 1. The schema guard of the contract tests fails without this.
const Schema = "office.sessionstream.v1/5"

// Migration is one step from a schema to the next one.
type Migration struct {
	From, To string
}

// Migrations lists the steps from every older schema to Schema, oldest first. Every step keeps
// the events and their leaves as they are. Remove a step only when the maintainer says that no
// store holds a session of its From schema any more.
//
//   - office.session.v1/1 to office.sessionstream.v1/1: the Protobuf package got a new name.
//   - /1 to /2: the events of the release.
//   - /2 to /3: a correction can be a placeholder (off_the_record).
//   - /3 to /4: session.migrated.
//   - /4 to /5: the join of a guest carries guest and admitted_by (dec-guest-access).
var Migrations = []Migration{
	{From: "office.session.v1/1", To: "office.sessionstream.v1/1"},
	{From: "office.sessionstream.v1/1", To: "office.sessionstream.v1/2"},
	{From: "office.sessionstream.v1/2", To: "office.sessionstream.v1/3"},
	{From: "office.sessionstream.v1/3", To: "office.sessionstream.v1/4"},
	{From: "office.sessionstream.v1/4", To: "office.sessionstream.v1/5"},
}

// NextSchema returns the schema that a session of the given schema migrates to, if a step exists.
func NextSchema(schema string) (string, bool) {
	for _, m := range Migrations {
		if m.From == schema {
			return m.To, true
		}
	}
	return "", false
}

// MigratesToSchema reports whether the steps lead from the given schema to Schema.
func MigratesToSchema(schema string) bool {
	for range Migrations {
		next, ok := NextSchema(schema)
		if !ok {
			return false
		}
		if next == Schema {
			return true
		}
		schema = next
	}
	return false
}
