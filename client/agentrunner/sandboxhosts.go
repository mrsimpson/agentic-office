package agentrunner

import (
	"regexp"
	"strings"
)

// The hosts that every harness may reach in the sandbox, besides the hub (dec-agent-sandbox).
//
// A harness needs its model. The runner cannot know which one a user chose, so it knows the
// services that the common harnesses use. Add a service here when a harness needs it; a user adds
// a single host in the settings (agent.sandbox-hosts) without a change of the code.
//
// A name may have "*" as one whole label, for example the region: "q.*.amazonaws.com" is
// q.eu-central-1.amazonaws.com and q.us-east-1.amazonaws.com. It does not match the names of other
// services of the same provider (s3.*, sts.*) and not the bare domain. Each entry was tested with
// nono 0.82.0 against the real service.
//
// These hosts are open for every account at the service, not only for the account of the user. The
// risk is in chapter 11 of the architecture (risk-sandbox-gaps).

// modelService is one service with the hosts that a harness needs for it.
type modelService struct {
	// Name says in words which service this is and who uses it. It is for the reader of this file.
	Name  string
	Hosts []string
}

var modelServices = []modelService{
	{
		Name: "Kiro (kiro-cli): the model, the account and the usage data",
		Hosts: []string{
			"runtime.*.kiro.dev",
			"management.*.kiro.dev",
			"telemetry.*.kiro.dev",
		},
	},
	{
		Name: "Amazon Q Developer, which Kiro signs in with and talks to",
		Hosts: []string{
			"q.*.amazonaws.com",
			"cognito-identity.*.amazonaws.com",
			"client-telemetry.*.amazonaws.com",
		},
	},
	{
		Name: "Amazon Bedrock, the models of the harnesses that run on AWS (opencode, Claude Code)",
		Hosts: []string{
			"bedrock-runtime.*.amazonaws.com",
		},
	},
}

// modelHosts returns the hosts of all known model services.
func modelHosts() []string {
	var out []string
	for _, s := range modelServices {
		out = append(out, s.Hosts...)
	}
	return out
}

// hostLabel is one label of a host name: letters, digits and dashes, not starting or ending with a dash.
var hostLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)

// validHost reports whether h is a host name that nono takes in a list of domains: labels
// separated by dots, each a name or "*", and the last two labels are names. So "*.example.com"
// and "api.*.example.com" pass, while "*", "*.com" and a scheme, a port or a path do not.
func validHost(h string) bool {
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return false
	}
	for i, l := range labels {
		switch {
		case l == "*" && i < len(labels)-2:
		case hostLabel.MatchString(l):
		default:
			return false
		}
	}
	return true
}
