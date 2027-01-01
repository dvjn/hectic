package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/actions"
	"app/engine"
	"app/models"
)

func addWriteTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_work_item",
		Description: "Create a work item of one of the project's types, in its workflow's first status. Needs the editor role.",
	}, createWorkItem)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_work_item",
		Description: "Change a work item's title, description, tags, parent or fields in one change, with an optional comment. Leave out what stays. A field set to null is cleared. Needs the editor role.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, updateWorkItem)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "transition_work_item",
		Description: "Move a work item to another status, through a transition get_project lists. Pass the values the transition asks for or requires. Needs the editor role.",
	}, transitionWorkItem)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "run_command",
		Description: "Run one of the project's commands on a work item, with its input when it takes one. Needs the editor role.",
	}, runCommand)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "link_work_items",
		Description: "Link one work item to another, by one of the links get_project lists: with blocks, key blocks to. For the inverse, swap key and to. Needs the editor role.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, linkWorkItems)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "unlink_work_items",
		Description: "Remove a link from one work item to another, given as link_work_items takes it. Needs the editor role.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, unlinkWorkItems)
}

type createIn struct {
	Workspace   string         `json:"workspace" jsonschema:"the workspace's slug"`
	Project     string         `json:"project" jsonschema:"the project's key, such as APP"`
	Type        string         `json:"type" jsonschema:"the work item type's name"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty" jsonschema:"Markdown"`
	Tags        []string       `json:"tags,omitempty"`
	Parent      string         `json:"parent,omitempty" jsonschema:"the parent work item's key"`
	Fields      map[string]any `json:"fields,omitempty" jsonschema:"values by field name: people by handle, work items by key, dates as 2026-12-31"`
}

func createWorkItem(ctx context.Context, _ *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, result, error) {
	p, err := findProject(ctx, in.Workspace, in.Project, models.Editor, true)
	if err != nil {
		return nil, nil, err
	}
	parentID, err := p.parentID(ctx, in.Parent)
	if err != nil {
		return nil, nil, err
	}
	if err := p.resolve(ctx, in.Fields); err != nil {
		return nil, nil, refused(err)
	}
	item, err := actions.CreateWorkItem(ctx, p.project, models.CurrentUser(ctx), actions.NewWorkItem{
		Type: in.Type, Title: in.Title, Description: in.Description, Tags: in.Tags, ParentID: parentID, Fields: in.Fields,
	})
	if err != nil {
		return nil, nil, refused(err)
	}
	return p.done(ctx, item)
}

type updateIn struct {
	Workspace    string         `json:"workspace" jsonschema:"the workspace's slug"`
	Project      string         `json:"project" jsonschema:"the project's key, such as APP"`
	Key          string         `json:"key" jsonschema:"the work item's key, such as APP-12"`
	Title        *string        `json:"title,omitempty"`
	Description  *string        `json:"description,omitempty" jsonschema:"Markdown; empty clears it"`
	Tags         *[]string      `json:"tags,omitempty" jsonschema:"the whole list of tags, replacing the current one"`
	Parent       string         `json:"parent,omitempty" jsonschema:"the new parent's key"`
	RemoveParent bool           `json:"remove_parent,omitempty" jsonschema:"true to take the work item out of its parent"`
	Fields       map[string]any `json:"fields,omitempty" jsonschema:"values by field name: people by handle, work items by key, dates as 2026-12-31; null clears one"`
	Comment      string         `json:"comment,omitempty" jsonschema:"a note for the history, in Markdown"`
}

func updateWorkItem(ctx context.Context, _ *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, result, error) {
	p, item, err := findWorkItem(ctx, in.Workspace, in.Project, in.Key)
	if err != nil {
		return nil, nil, err
	}
	parentID, err := p.parentID(ctx, in.Parent)
	if err != nil {
		return nil, nil, err
	}
	if err := p.resolve(ctx, in.Fields); err != nil {
		return nil, nil, refused(err)
	}
	err = actions.UpdateWorkItem(ctx, p.project, models.CurrentUser(ctx), item, actions.WorkItemEdit{
		Title: in.Title, Description: in.Description, Tags: in.Tags, ParentID: parentID, RemoveParent: in.RemoveParent,
		Fields: in.Fields, Comment: in.Comment,
	})
	if err != nil {
		return nil, nil, refused(err)
	}
	return p.done(ctx, item)
}

type transitionIn struct {
	Workspace   string         `json:"workspace" jsonschema:"the workspace's slug"`
	Project     string         `json:"project" jsonschema:"the project's key, such as APP"`
	Key         string         `json:"key" jsonschema:"the work item's key, such as APP-12"`
	To          string         `json:"to" jsonschema:"the status to move to"`
	Via         string         `json:"via,omitempty" jsonschema:"the transition's name; by default the first that allows the move"`
	Comment     string         `json:"comment,omitempty" jsonschema:"a note for the history, in Markdown"`
	Description *string        `json:"description,omitempty"`
	Tags        *[]string      `json:"tags,omitempty"`
	Fields      map[string]any `json:"fields,omitempty" jsonschema:"values the transition asks for or requires, by field name"`
}

func transitionWorkItem(ctx context.Context, _ *mcp.CallToolRequest, in transitionIn) (*mcp.CallToolResult, result, error) {
	p, item, err := findWorkItem(ctx, in.Workspace, in.Project, in.Key)
	if err != nil {
		return nil, nil, err
	}
	if err := p.resolve(ctx, in.Fields); err != nil {
		return nil, nil, refused(err)
	}
	err = actions.TransitionWorkItem(ctx, p.project, models.CurrentUser(ctx), item, actions.Move{
		To: in.To, Via: in.Via, Comment: in.Comment, Description: in.Description, Tags: in.Tags, Fields: in.Fields,
	})
	if err != nil {
		return nil, nil, refused(err)
	}
	return p.done(ctx, item)
}

type commandIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string `json:"project" jsonschema:"the project's key, such as APP"`
	Key       string `json:"key" jsonschema:"the work item's key, such as APP-12"`
	Command   string `json:"command" jsonschema:"the command's name, as get_project lists it"`
	Input     any    `json:"input,omitempty" jsonschema:"the value for the command's input field, when it has one"`
}

func runCommand(ctx context.Context, _ *mcp.CallToolRequest, in commandIn) (*mcp.CallToolResult, result, error) {
	p, item, err := findWorkItem(ctx, in.Workspace, in.Project, in.Key)
	if err != nil {
		return nil, nil, err
	}
	input := in.Input
	if cmd := p.command(in.Command); cmd != nil && cmd.Input != nil {
		if input, err = p.resolveValue(ctx, cmd.Input, input); err != nil {
			return nil, nil, refused(&actions.Invalid{Problems: map[string]string{"input": err.Error()}})
		}
	}
	if err := actions.RunCommand(ctx, p.project, models.CurrentUser(ctx), item, in.Command, input); err != nil {
		return nil, nil, refused(err)
	}
	return p.done(ctx, item)
}

type linkIn struct {
	Workspace string `json:"workspace" jsonschema:"the workspace's slug"`
	Project   string `json:"project" jsonschema:"the project's key, such as APP"`
	Key       string `json:"key" jsonschema:"the key of the work item the link is from, such as APP-12"`
	Link      string `json:"link" jsonschema:"the link's name, such as related"`
	To        string `json:"to" jsonschema:"the key of the work item the link is to"`
}

func linkWorkItems(ctx context.Context, _ *mcp.CallToolRequest, in linkIn) (*mcp.CallToolResult, result, error) {
	p, from, to, err := findPair(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	if err := actions.LinkWorkItems(ctx, p.project, models.CurrentUser(ctx), in.Link, from, to); err != nil {
		return nil, nil, refused(err)
	}
	return nil, result{"linked": true}, nil
}

func unlinkWorkItems(ctx context.Context, _ *mcp.CallToolRequest, in linkIn) (*mcp.CallToolResult, result, error) {
	p, from, to, err := findPair(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	link, err := actions.FindLink(ctx, p.config.Project, in.Link, from, to)
	if err != nil {
		return nil, nil, refused(err)
	}
	if link != nil {
		if err := actions.UnlinkWorkItems(ctx, p.project, models.CurrentUser(ctx), link); err != nil {
			return nil, nil, refused(err)
		}
	}
	return nil, result{"linked": false}, nil
}

func findPair(ctx context.Context, in linkIn) (*place, *models.WorkItem, *models.WorkItem, error) {
	p, from, err := findWorkItem(ctx, in.Workspace, in.Project, in.Key)
	if err != nil {
		return nil, nil, nil, err
	}
	to, err := p.workItem(ctx, in.To)
	if err != nil {
		return nil, nil, nil, err
	}
	return p, from, to, nil
}

func findWorkItem(ctx context.Context, workspace, project, key string) (*place, *models.WorkItem, error) {
	p, err := findProject(ctx, workspace, project, models.Editor, true)
	if err != nil {
		return nil, nil, err
	}
	item, err := p.workItem(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	return p, item, nil
}

func (p *place) parentID(ctx context.Context, key string) (*int64, error) {
	if key == "" {
		return nil, nil
	}
	parent, err := p.workItem(ctx, key)
	if err != nil {
		return nil, err
	}
	return &parent.ID, nil
}

func (p *place) command(name string) *engine.Command {
	for _, c := range p.config.Project.Commands {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// done answers a change with the work item as it now is, read again since
// hooks may have changed it further.
func (p *place) done(ctx context.Context, item *models.WorkItem) (*mcp.CallToolResult, result, error) {
	fresh, err := p.workItem(ctx, item.Key())
	if err != nil {
		return nil, nil, err
	}
	out, err := p.describe(ctx, fresh)
	if err != nil {
		return nil, nil, err
	}
	return nil, result{"work_item": out}, nil
}

// refused says why the project's rules refused a change, each problem by
// what it's about, so the agent can correct it.
func refused(err error) error {
	var invalid *actions.Invalid
	if !errors.As(err, &invalid) {
		return err
	}
	return errors.New("refused: " + strings.ReplaceAll(invalid.Error(), "; ", "\n"))
}
