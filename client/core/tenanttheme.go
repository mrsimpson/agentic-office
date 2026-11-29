package core

import (
	"context"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
)

// SetTenantTheme sends the theme archive of the tenant of the client. The hub checks it; a failed
// check is its error, unchanged. Only a tenant admin may.
func (c *hubClient) SetTenantTheme(ctx context.Context, zip []byte) (*tenantv1.SetTenantThemeResponse, error) {
	req := &tenantv1.SetTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: c.cfg.Tenant, Bundle: zip}
	var res *tenantv1.SetTenantThemeResponse
	err := retry(ctx, func() (err error) {
		res, err = c.tenants.SetTenantTheme(ctx, req)
		return err
	})
	return res, err
}

// GetTenantTheme returns the theme of the tenant of the client; HasTheme is false without one.
func (c *hubClient) GetTenantTheme(ctx context.Context) (*tenantv1.GetTenantThemeResponse, error) {
	var res *tenantv1.GetTenantThemeResponse
	err := retry(ctx, func() (err error) {
		res, err = c.tenants.GetTenantTheme(ctx, &tenantv1.GetTenantThemeRequest{TenantId: c.cfg.Tenant})
		return err
	})
	return res, err
}

// RemoveTenantTheme removes the theme of the tenant of the client. Only a tenant admin may.
func (c *hubClient) RemoveTenantTheme(ctx context.Context) error {
	req := &tenantv1.RemoveTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: c.cfg.Tenant}
	return retry(ctx, func() error {
		_, err := c.tenants.RemoveTenantTheme(ctx, req)
		return err
	})
}
