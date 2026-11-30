package core

// The client core calls the guest commands and reads the activities, to wait for the admission, join
// as a guest and list the waiting guests (dec-guest-access). These blank imports are a stub: they
// only let the model say that the client core requires if-guest-commands and if-session-activity.
// Nothing uses them yet.
import (
	_ "github.com/mrsimpson/agentic-office/hub/session/activityapi"
	_ "github.com/mrsimpson/agentic-office/hub/session/guestapi"
)
