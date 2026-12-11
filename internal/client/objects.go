package client

import (
	"context"
	"net/http"
)

// The objects mirror the management API's JSON. Pointers are fields the
// server treats as "inherit" when null.

type Org struct {
	ID                 int64   `json:"id,omitempty"`
	Slug               string  `json:"slug"`
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	RetentionDays      *int64  `json:"retention_days"`
	VersionKeepPattern *string `json:"version_keep_pattern"`
	ManagedBy          *string `json:"managed_by"`
}

type Project struct {
	ID                      int64   `json:"id,omitempty"`
	Slug                    string  `json:"slug"`
	Name                    string  `json:"name"`
	Description             string  `json:"description"`
	OrgID                   *int64  `json:"org_id"`
	Exposure                string  `json:"exposure"`
	RetentionDays           *int64  `json:"retention_days"`
	VersionKeepPattern      *string `json:"version_keep_pattern"`
	VersionImmutablePattern *string `json:"version_immutable_pattern"`
	ManagedBy               *string `json:"managed_by"`
	VersionCount            int64   `json:"version_count,omitempty"`
}

type GroupMember struct {
	Type       string `json:"type"`
	Identifier string `json:"identifier"`
	Source     string `json:"source,omitempty"`
}

type Group struct {
	ID           int64         `json:"id,omitempty"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Members      []GroupMember `json:"members"`
	OtherMembers []GroupMember `json:"other_members,omitempty"`
	GrantCount   int64         `json:"grant_count,omitempty"`
	ManagedBy    *string       `json:"managed_by"`
}

type Grant struct {
	ID        int64   `json:"id,omitempty"`
	GroupID   *int64  `json:"group_id"`
	User      *string `json:"user"`
	OrgID     *int64  `json:"org_id"`
	ProjectID *int64  `json:"project_id"`
	Role      string  `json:"role"`
	Source    string  `json:"source,omitempty"`
}

// Requests leave out what the server computes; a body with an unknown
// field is refused.

type orgRequest struct {
	Slug               string  `json:"slug"`
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	RetentionDays      *int64  `json:"retention_days"`
	VersionKeepPattern *string `json:"version_keep_pattern"`
	ManagedBy          *string `json:"managed_by"`
}

func (o *Org) request() orgRequest {
	return orgRequest{o.Slug, o.Name, o.Description, o.RetentionDays, o.VersionKeepPattern, o.ManagedBy}
}

type projectRequest struct {
	Slug                    string  `json:"slug"`
	Name                    string  `json:"name"`
	Description             string  `json:"description"`
	OrgID                   *int64  `json:"org_id"`
	Exposure                string  `json:"exposure"`
	RetentionDays           *int64  `json:"retention_days"`
	VersionKeepPattern      *string `json:"version_keep_pattern"`
	VersionImmutablePattern *string `json:"version_immutable_pattern"`
	ManagedBy               *string `json:"managed_by"`
}

func (p *Project) request() projectRequest {
	return projectRequest{p.Slug, p.Name, p.Description, p.OrgID, p.Exposure,
		p.RetentionDays, p.VersionKeepPattern, p.VersionImmutablePattern, p.ManagedBy}
}

type memberRequest struct {
	Type       string `json:"type"`
	Identifier string `json:"identifier"`
}

type groupRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Members     []memberRequest `json:"members"`
	ManagedBy   *string         `json:"managed_by"`
}

func (g *Group) request() groupRequest {
	members := make([]memberRequest, 0, len(g.Members))
	for _, m := range g.Members {
		members = append(members, memberRequest{m.Type, m.Identifier})
	}
	return groupRequest{g.Name, g.Description, members, g.ManagedBy}
}

type grantRequest struct {
	GroupID   *int64  `json:"group_id"`
	User      *string `json:"user"`
	OrgID     *int64  `json:"org_id"`
	ProjectID *int64  `json:"project_id"`
	Role      string  `json:"role"`
}

func (g *Grant) request() grantRequest {
	return grantRequest{g.GroupID, g.User, g.OrgID, g.ProjectID, g.Role}
}

// Organizations

func (c *Client) GetOrg(ctx context.Context, id int64) (*Org, error) {
	var out Org
	return &out, c.do(ctx, http.MethodGet, idPath("orgs", id), nil, &out)
}

func (c *Client) FindOrg(ctx context.Context, slug string) (*Org, error) {
	return lookup[Org](ctx, c, "orgs", "slug", slug)
}

func (c *Client) CreateOrg(ctx context.Context, o *Org) (*Org, error) {
	var out Org
	return &out, c.do(ctx, http.MethodPost, "/orgs", o.request(), &out)
}

func (c *Client) UpdateOrg(ctx context.Context, o *Org) (*Org, error) {
	var out Org
	return &out, c.do(ctx, http.MethodPut, idPath("orgs", o.ID), o.request(), &out)
}

func (c *Client) DeleteOrg(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, idPath("orgs", id), nil, nil)
}

// Projects

func (c *Client) GetProject(ctx context.Context, id int64) (*Project, error) {
	var out Project
	return &out, c.do(ctx, http.MethodGet, idPath("projects", id), nil, &out)
}

func (c *Client) FindProject(ctx context.Context, slug string) (*Project, error) {
	return lookup[Project](ctx, c, "projects", "slug", slug)
}

func (c *Client) CreateProject(ctx context.Context, p *Project) (*Project, error) {
	var out Project
	return &out, c.do(ctx, http.MethodPost, "/projects", p.request(), &out)
}

func (c *Client) UpdateProject(ctx context.Context, p *Project) (*Project, error) {
	var out Project
	return &out, c.do(ctx, http.MethodPut, idPath("projects", p.ID), p.request(), &out)
}

// DeleteProject removes a project. The server refuses one that holds
// versions unless force is set.
func (c *Client) DeleteProject(ctx context.Context, id int64, force bool) error {
	return c.do(ctx, http.MethodDelete, idPath("projects", id)+forceQuery(force), nil, nil)
}

// Access groups

func (c *Client) GetGroup(ctx context.Context, id int64) (*Group, error) {
	var out Group
	return &out, c.do(ctx, http.MethodGet, idPath("groups", id), nil, &out)
}

func (c *Client) FindGroup(ctx context.Context, name string) (*Group, error) {
	return lookup[Group](ctx, c, "groups", "name", name)
}

func (c *Client) CreateGroup(ctx context.Context, g *Group) (*Group, error) {
	var out Group
	return &out, c.do(ctx, http.MethodPost, "/groups", g.request(), &out)
}

func (c *Client) UpdateGroup(ctx context.Context, g *Group) (*Group, error) {
	var out Group
	return &out, c.do(ctx, http.MethodPut, idPath("groups", g.ID), g.request(), &out)
}

// DeleteGroup removes a group and, with force, the grants that use it.
func (c *Client) DeleteGroup(ctx context.Context, id int64, force bool) error {
	return c.do(ctx, http.MethodDelete, idPath("groups", id)+forceQuery(force), nil, nil)
}

// Grants

func (c *Client) GetGrant(ctx context.Context, id int64) (*Grant, error) {
	var out Grant
	return &out, c.do(ctx, http.MethodGet, idPath("grants", id), nil, &out)
}

func (c *Client) CreateGrant(ctx context.Context, g *Grant) (*Grant, error) {
	var out Grant
	return &out, c.do(ctx, http.MethodPost, "/grants", g.request(), &out)
}

func (c *Client) UpdateGrant(ctx context.Context, g *Grant) (*Grant, error) {
	var out Grant
	return &out, c.do(ctx, http.MethodPut, idPath("grants", g.ID), g.request(), &out)
}

func (c *Client) DeleteGrant(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, idPath("grants", id), nil, nil)
}
