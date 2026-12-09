package core

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
)

// DefinitionDir and DefinitionSchema are where and how the definition of a team agent is written
// (dec-team-agents). The hub checks the file by the same rules when it is pushed; the client
// reads it again, so it never runs a definition that it does not understand.
const (
	definitionDir    = "agents"
	definitionSuffix = ".protected.yaml"
	definitionSchema = "office.agent.v1"
)

// CreateTeamAgent creates a team agent in the tenant of the client. Only a tenant admin may. With a
// template, the hub also writes the definition and the call returns its version.
func (c *hubClient) CreateTeamAgent(ctx context.Context, agentID, displayName, template string) (string, error) {
	req := &tenantv1.CreateTeamAgentRequest{CommandId: coreapi.NewCommandID(), TenantId: c.cfg.Tenant, AgentId: agentID, DisplayName: displayName, Template: template}
	var res *tenantv1.CreateTeamAgentResponse
	err := retry(ctx, func() (err error) {
		res, err = c.tenants.CreateTeamAgent(ctx, req)
		return err
	})
	return res.GetDefinitionVersion(), err
}

// UpdateTeamAgent renews a team agent of the tenant of the client. Only a tenant admin may.
func (c *hubClient) UpdateTeamAgent(ctx context.Context, agentID, displayName, template string) (string, error) {
	req := &tenantv1.UpdateTeamAgentRequest{CommandId: coreapi.NewCommandID(), TenantId: c.cfg.Tenant, AgentId: agentID, DisplayName: displayName, Template: template}
	var res *tenantv1.UpdateTeamAgentResponse
	err := retry(ctx, func() (err error) {
		res, err = c.tenants.UpdateTeamAgent(ctx, req)
		return err
	})
	return res.GetDefinitionVersion(), err
}

// ListAgentTemplates returns the agent templates that the hub ships.
func (c *hubClient) ListAgentTemplates(ctx context.Context) ([]*tenantv1.AgentTemplate, error) {
	var res *tenantv1.ListAgentTemplatesResponse
	err := retry(ctx, func() (err error) {
		res, err = c.tenants.ListAgentTemplates(ctx, &tenantv1.ListAgentTemplatesRequest{})
		return err
	})
	return res.GetTemplates(), err
}

// RemoveTeamAgent ends a team agent of the tenant of the client. Only a tenant admin may.
func (c *hubClient) RemoveTeamAgent(ctx context.Context, agentID string) error {
	req := &tenantv1.RemoveTeamAgentRequest{CommandId: coreapi.NewCommandID(), TenantId: c.cfg.Tenant, AgentId: agentID}
	return retry(ctx, func() error {
		_, err := c.tenants.RemoveTeamAgent(ctx, req)
		return err
	})
}

// ListTeamAgents returns the team agents of the tenant of the client, also the removed ones.
func (c *hubClient) ListTeamAgents(ctx context.Context) ([]*tenantv1.TeamAgent, error) {
	var res *tenantv1.ListTeamAgentsResponse
	err := retry(ctx, func() (err error) {
		res, err = c.tenants.ListTeamAgents(ctx, &tenantv1.ListTeamAgentsRequest{TenantId: c.cfg.Tenant})
		return err
	})
	return res.GetAgents(), err
}

// definitionFile is the form of the file of a definition.
type definitionFile struct {
	Schema string   `yaml:"schema"`
	Role   string   `yaml:"role"`
	Allow  []string `yaml:"allow"`
	Wake   struct {
		Strategy  string  `yaml:"strategy"`
		Threshold float64 `yaml:"threshold"`
	} `yaml:"wake"`
}

// AgentDefinition reads the definition of a team agent of the tenant of the client.
func (c *hubClient) AgentDefinition(ctx context.Context, agentID string) (*coreapi.AgentDefinition, error) {
	f, err := c.ReadFile(ctx, definitionDir+"/"+agentID+definitionSuffix)
	if err != nil {
		return nil, fmt.Errorf("the definition of the team agent %s: %w", agentID, err)
	}
	var v definitionFile
	dec := yaml.NewDecoder(bytes.NewReader(f.GetContent()))
	dec.KnownFields(true)
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("the definition of the team agent %s is not valid: %w", agentID, err)
	}
	if v.Schema != definitionSchema || strings.TrimSpace(v.Role) == "" {
		return nil, fmt.Errorf("the definition of the team agent %s is not valid: it needs schema %s and a role", agentID, definitionSchema)
	}
	return &coreapi.AgentDefinition{Agent: agentID, Version: f.GetVersion(), Role: v.Role, Allow: v.Allow,
		Strategy: v.Wake.Strategy, Threshold: v.Wake.Threshold, Text: string(f.GetContent())}, nil
}
