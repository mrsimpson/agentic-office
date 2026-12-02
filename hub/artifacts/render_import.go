package artifacts

// The artifacts part requires the render interfaces of the parts that own a type
// (dec-artifact-rendering). Until its first code calls them, the blank imports keep the
// architecture test satisfied (issue #404).
import (
	_ "github.com/mrsimpson/agentic-office/hub/documents/render"
	_ "github.com/mrsimpson/agentic-office/hub/records/render"
	_ "github.com/mrsimpson/agentic-office/hub/slides/render"
	_ "github.com/mrsimpson/agentic-office/hub/tasks/render"
)
