package tenant

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"

	"github.com/mrsimpson/agentic-office/hub/archive/storage"
	"github.com/mrsimpson/agentic-office/hub/identity/tokencheck"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
	"github.com/mrsimpson/agentic-office/hub/tenant/bundle"
	"github.com/mrsimpson/agentic-office/hub/tenant/theme"
)

// themesDir is the directory in the hub repository that holds the themes: one directory for each
// tenant with the files of its bundle (theme.json and fonts/<name>.woff2). The themes are not in
// the repository of the tenant, because every member clones that one, and so would clone the fonts
// (dec-tenant-theme). The archive stores the fonts as they are: it does not read content.
const themesDir = "system/themes"

// MaxBundleBytes is the largest bundle that SetTenantTheme accepts. The server lets a message of
// this size, plus a small margin, pass (see WireLimit).
const MaxBundleBytes = bundle.MaxZipBytes

// WireLimit is the size of the largest request that the server lets pass for SetTenantTheme.
const WireLimit = MaxBundleBytes + 4096

// themes holds the checked themes of the tenants, loaded from the hub repository at start.
type themes struct {
	mu       sync.RWMutex
	byTenant map[string]*bundle.Bundle
	// def is the default theme that the operator named at start; nil if there is none.
	def *bundle.Bundle
}

func themeDir(tenantID string) string { return themesDir + "/" + tenantID }

// loadThemes reads the stored themes. It fails when the repository holds a theme that breaks a
// check: the hub does not serve what it would not have accepted.
func (s *Service) loadThemes(ctx context.Context) error {
	files, err := s.repos.Hub().Read(ctx, themesDir)
	if err != nil {
		return fmt.Errorf("read themes: %w", err)
	}
	byTenant := map[string]map[string][]byte{}
	for _, f := range files {
		rest := strings.TrimPrefix(f.Path, themesDir+"/")
		tenantID, name, ok := strings.Cut(rest, "/")
		if !ok {
			return fmt.Errorf("%s: want %s/<tenant>/theme.json", f.Path, themesDir)
		}
		if byTenant[tenantID] == nil {
			byTenant[tenantID] = map[string][]byte{}
		}
		byTenant[tenantID][name] = f.Data
	}
	s.themes.byTenant = map[string]*bundle.Bundle{}
	for tenantID, fs := range byTenant {
		b, err := bundle.FromFiles(fs)
		if err != nil {
			return fmt.Errorf("theme of tenant %s: %w", tenantID, err)
		}
		s.themes.byTenant[tenantID] = b
	}
	return nil
}

// CheckTheme checks a theme archive with the checks of SetTenantTheme. The hub uses it to refuse
// a default theme that fails a check before it starts.
func CheckTheme(zip []byte) error {
	_, err := bundle.FromZip(zip)
	return err
}

// SetDefaultTheme sets the default theme from a theme archive. The hub calls it once at start,
// before it serves; the theme is held in memory only, because the operator names it at every start.
func (s *Service) SetDefaultTheme(zip []byte) error {
	b, err := bundle.FromZip(zip)
	if err != nil {
		return err
	}
	s.themes.mu.Lock()
	s.themes.def = b
	s.themes.mu.Unlock()
	return nil
}

func invalid(err error) error {
	return connect.NewError(connect.CodeInvalidArgument, err.Error())
}

func (s *Service) SetTenantTheme(ctx context.Context, req *tenantv1.SetTenantThemeRequest) (*tenantv1.SetTenantThemeResponse, error) {
	if err := member(ctx, req.GetTenantId(), true); err != nil {
		return nil, err
	}
	// The command is kept by its digest, not by the bundle, so the memory does not grow with it.
	sum := sha256.Sum256(req.GetBundle())
	key := &tenantv1.SetTenantThemeRequest{CommandId: req.GetCommandId(), TenantId: req.GetTenantId(), Bundle: sum[:]}
	res := &tenantv1.SetTenantThemeResponse{}
	out, err := s.run(req.GetCommandId(), key, res, func() error {
		b, err := bundle.FromZip(req.GetBundle())
		if err != nil {
			return invalid(err)
		}
		if err := s.storeTheme(ctx, req.GetTenantId(), b); err != nil {
			return err
		}
		res.Hash, res.Name = b.Hash(), b.Name()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out.(*tenantv1.SetTenantThemeResponse), nil
}

// storeTheme replaces the theme of the tenant in one commit and then in memory.
func (s *Service) storeTheme(ctx context.Context, tenantID string, b *bundle.Bundle) error {
	dir := themeDir(tenantID)
	old, err := s.repos.Hub().List(ctx, dir)
	if err != nil {
		return connect.NewError(connect.CodeInternal, err.Error())
	}
	var files []storage.File
	paths := make([]string, 0, len(b.Files()))
	for p := range b.Files() {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		files = append(files, storage.File{Path: dir + "/" + p, Data: b.Files()[p]})
	}
	for _, p := range old {
		if _, ok := b.Files()[strings.TrimPrefix(p, dir+"/")]; !ok {
			files = append(files, storage.File{Path: p, Remove: true})
		}
	}
	if err := s.commit(ctx, "Tenants: set the theme of "+tenantID, files); err != nil {
		return err
	}
	s.themes.mu.Lock()
	s.themes.byTenant[tenantID] = b
	s.themes.mu.Unlock()
	return nil
}

func (s *Service) commit(ctx context.Context, msg string, files []storage.File) error {
	c, _ := tokencheck.CallerFrom(ctx)
	ch := storage.Change{Message: msg, Files: files}
	if c.ParticipantID != "" {
		name := c.DisplayName
		if strings.TrimSpace(name) == "" {
			name = c.ParticipantID
		}
		ch.Author = storage.ParticipantAuthor(name, c.ParticipantID)
	}
	if _, err := s.repos.Hub().Commit(ctx, ch); err != nil {
		return connect.NewError(connect.CodeInternal, err.Error())
	}
	return nil
}

func (s *Service) RemoveTenantTheme(ctx context.Context, req *tenantv1.RemoveTenantThemeRequest) (*tenantv1.RemoveTenantThemeResponse, error) {
	if err := member(ctx, req.GetTenantId(), true); err != nil {
		return nil, err
	}
	res, err := s.run(req.GetCommandId(), req, &tenantv1.RemoveTenantThemeResponse{}, func() error {
		old, err := s.repos.Hub().List(ctx, themeDir(req.GetTenantId()))
		if err != nil {
			return connect.NewError(connect.CodeInternal, err.Error())
		}
		var files []storage.File
		for _, p := range old {
			files = append(files, storage.File{Path: p, Remove: true})
		}
		if err := s.commit(ctx, "Tenants: remove the theme of "+req.GetTenantId(), files); err != nil {
			return err
		}
		s.themes.mu.Lock()
		delete(s.themes.byTenant, req.GetTenantId())
		s.themes.mu.Unlock()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res.(*tenantv1.RemoveTenantThemeResponse), nil
}

func (s *Service) GetTenantTheme(ctx context.Context, req *tenantv1.GetTenantThemeRequest) (*tenantv1.GetTenantThemeResponse, error) {
	if err := member(ctx, req.GetTenantId(), false); err != nil {
		return nil, err
	}
	s.themes.mu.RLock()
	b := s.themes.byTenant[req.GetTenantId()]
	s.themes.mu.RUnlock()
	if b == nil {
		return &tenantv1.GetTenantThemeResponse{}, nil
	}
	res := &tenantv1.GetTenantThemeResponse{HasTheme: true, Name: b.Name(), Hash: b.Hash(), Tokens: b.Tokens()}
	for _, f := range b.Fonts() {
		res.Fonts = append(res.Fonts, &tenantv1.ThemeFont{Family: f.Family, Weight: int32(f.Weight), Style: f.Style,
			File: path.Join(bundle.FontDir, f.File)})
	}
	return res, nil
}

var _ theme.Reader = (*Service)(nil)

// ForTenant implements theme.Reader.
func (s *Service) ForTenant(tenantID string) (theme.Theme, bool) {
	s.themes.mu.RLock()
	b := s.themes.byTenant[tenantID]
	s.themes.mu.RUnlock()
	if b == nil {
		return theme.Theme{}, false
	}
	ts, err := s.roster.Tenants(context.Background())
	if err != nil {
		return theme.Theme{}, false
	}
	for _, t := range ts {
		if t.ID == tenantID && t.Active() {
			return theme.New(tenantID, t.DisplayName, b), true
		}
	}
	return theme.Theme{}, false
}

// Default implements theme.Reader.
func (s *Service) Default() (theme.Theme, bool) {
	s.themes.mu.RLock()
	b := s.themes.def
	s.themes.mu.RUnlock()
	if b == nil {
		return theme.Theme{}, false
	}
	return theme.New("", "", b), true
}

// TenantName implements theme.Reader.
func (s *Service) TenantName(tenantID string) (string, bool) {
	ts, err := s.roster.Tenants(context.Background())
	if err != nil {
		return "", false
	}
	for _, t := range ts {
		if t.ID == tenantID && t.Active() {
			return t.DisplayName, true
		}
	}
	return "", false
}

// ByHash implements theme.Reader. It serves only the default theme and a theme that an active
// tenant holds, so a tenant that ended does not leave its fonts at an address.
func (s *Service) ByHash(hash string) (theme.Theme, bool) {
	s.themes.mu.RLock()
	if s.themes.def != nil && s.themes.def.Hash() == hash {
		b := s.themes.def
		s.themes.mu.RUnlock()
		return theme.New("", "", b), true
	}
	var found []string
	var b *bundle.Bundle
	for id, tb := range s.themes.byTenant {
		if tb.Hash() == hash {
			found = append(found, id)
			b = tb
		}
	}
	s.themes.mu.RUnlock()
	if b == nil {
		return theme.Theme{}, false
	}
	ts, err := s.roster.Tenants(context.Background())
	if err != nil {
		return theme.Theme{}, false
	}
	for _, t := range ts {
		if t.Active() && slices.Contains(found, t.ID) {
			return theme.New("", "", b), true
		}
	}
	return theme.Theme{}, false
}
