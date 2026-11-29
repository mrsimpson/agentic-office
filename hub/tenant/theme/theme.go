// Package theme is the interface if-tenant-theme of the building block Tenants
// (docs/architecture/05-building-blocks.arc42.md): the in-process interface through which the
// stage and the portal read the theme of a tenant (dec-tenant-theme). Tenants checks and stores a
// theme (if-tenant-api, package bundle) and gives the readers the checked result only.
//
// A reader asks by tenant ID to render a page of a tenant, and by hash to serve the style sheet
// and the fonts at the static address that holds the hash. The address holds no tenant ID, so it
// does not tell that a tenant exists; ByHash therefore names no tenant.
//
// The default theme is the theme that the operator names at start. A page uses the theme of its
// tenant, and the default theme when the tenant has none or the page has no tenant. A page shows
// the display name of its tenant also when the tenant has no theme (TenantName).
//
// Errors: a tenant without a theme, an ended tenant and an unknown hash are not errors; the
// readers get false and use the default theme.
package theme

import (
	"github.com/mrsimpson/agentic-office/hub/tenant/bundle"
)

// Reader reads the stored themes. It is safe for use by many goroutines.
type Reader interface {
	// ForTenant returns the theme of an active tenant. It returns false for a tenant that has no
	// theme, that has ended or that does not exist.
	ForTenant(tenantID string) (Theme, bool)
	// Default returns the default theme. It returns false when the operator named none.
	Default() (Theme, bool)
	// TenantName returns the display name of an active tenant, which may be empty. It returns
	// false for a tenant that has ended or that does not exist. It does not depend on a theme.
	TenantName(tenantID string) (string, bool)
	// ByHash returns a theme by the hash of its content (Theme.Hash): the theme of an active
	// tenant or the default theme. Tenants with the same content share the hash. The result has
	// no TenantID and no DisplayName.
	ByHash(hash string) (Theme, bool)
}

// Theme is a checked theme. The zero value has no content; use the Reader.
type Theme struct {
	// TenantID is the tenant of the theme; empty for the result of ByHash.
	TenantID string
	// DisplayName is the display name of the tenant, as the tenant roster keeps it; empty for the
	// result of ByHash.
	DisplayName string
	// Name is the name of the theme, from its description.
	Name string
	// Hash identifies the content of the theme. It is 32 lowercase hex digits.
	Hash string

	b *bundle.Bundle
}

// New returns the theme of a tenant. Only Tenants calls it.
func New(tenantID, displayName string, b *bundle.Bundle) Theme {
	return Theme{TenantID: tenantID, DisplayName: displayName, Name: b.Name(), Hash: b.Hash(), b: b}
}

// CSS returns the style sheet of the theme: the @font-face rules and the tokens in one :root
// rule, written from the accepted values only (see package bundle). fontPrefix is put in front of
// the name of a font file in the address of the font, for example
// "/portal/assets/theme/<hash>/fonts/"; it may hold letters, digits and / . _ ~ - only. The page
// links this style sheet after the style sheet of the base, so the tokens win.
func (t Theme) CSS(fontPrefix string) ([]byte, error) { return t.b.CSS(fontPrefix) }

// FontFiles returns the names of the font files, for example "acme-regular.woff2", ordered by
// family, weight and style of their font faces.
func (t Theme) FontFiles() []string {
	var out []string
	for _, f := range t.b.Fonts() {
		out = append(out, f.File)
	}
	return out
}

// FontFile returns the content of the font file with the name file (see FontFiles). The content
// is a WOFF2 font; the caller serves it as "font/woff2".
func (t Theme) FontFile(file string) ([]byte, bool) { return t.b.FontFile(file) }
