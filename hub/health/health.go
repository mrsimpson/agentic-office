// Package health is the health check of the hub (if-health): a plain address that a container
// platform or a load balancer asks to see whether the hub serves requests.
//
// Address:
//
//	GET /healthz   answers 200 and the body "ok"
//	GET /version   answers 200 and the JSON {"version":"<build version>"}
//
// Both need no token and no cookie, reads no state (no archive, no identity data) and has no side
// effects. It answers on the same TLS port as the rest of the hub, so it also shows that the
// TLS handshake and the HTTP server work, not only that the port is open.
package health

import (
	"encoding/json"
	"net/http"
)

// Path is the address of the health check.
const Path = "/healthz"

// Body is what the health check answers.
const Body = "ok\n"

// Handler answers the health check. Mount it for GET (a GET pattern also serves HEAD).
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(Body))
	})
}

// VersionPath is the address of the version.
const VersionPath = "/version"

// Version is the version of the hub. The build sets it with
// -ldflags "-X github.com/mrsimpson/agentic-office/hub/health.Version=...".
var Version = "dev"

// VersionHandler answers with the version of the hub as JSON. Mount it for GET.
func VersionHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(struct {
			Version string `json:"version"`
		}{Version})
	})
}
