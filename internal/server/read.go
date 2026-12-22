package server

import (
	"context"
	"encoding/json"

	"github.com/gildesmarais/omnifocus-mcp/internal/omni"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Truncation is set when a list's limit cut the result; a complete list leaves it out.
type truncation struct {
	Truncated bool   `json:"truncated,omitempty" jsonschema:"true when the limit cut the result off"`
	Hint      string `json:"hint,omitempty" jsonschema:"what to do about a truncated result"`
}

// truncatedBy reports a cut list; the hint comes from omni, the owner of the limit.
func truncatedBy(cut bool) truncation {
	if !cut {
		return truncation{}
	}
	return truncation{Truncated: true, Hint: omni.TruncatedHint}
}

type listTasksOut struct {
	Tasks []omni.Task `json:"tasks"`
	truncation
}

type listProjectsOut struct {
	Projects []omni.Project `json:"projects"`
	truncation
}

type listPerspectivesOut struct {
	Perspectives []omni.Perspective `json:"perspectives"`
}

type noIn struct{}

type listTagsOut struct {
	Tags []omni.Tag `json:"tags"`
}

type listFoldersOut struct {
	Folders []omni.Folder `json:"folders"`
}

type idIn struct {
	ID string `json:"id" jsonschema:"OmniFocus primary key"`
}

// withLimitDefault builds the input schema for In and sets limit's default,
// so an omitted limit becomes 50 while an explicit null stays "all". Null is
// accepted nowhere else: a null filter fails validation instead of reading as unset.
func withLimitDefault[In any]() *jsonschema.Schema {
	sc, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	limit := sc.Properties["limit"]
	limit.Default = json.RawMessage("50")
	limit.Extra = map[string]any{clearMark: true}
	stripNull(sc)
	return sc
}

// nonNil turns a nil slice into an empty one so list output is [] not null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func addReadTools(s *mcp.Server, b *omni.Bridge) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_perspectives",
		Description: "List perspectives. Built-in ones have id null and builtin true.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, listPerspectivesOut, error) {
		ps, err := b.Perspectives(ctx)
		return nil, listPerspectivesOut{Perspectives: nonNil(ps)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tasks",
		Description: "List tasks; filters AND-combine and nothing is hidden by default (completed and dropped tasks included). Bounds are inclusive; a date-only value spans its local day; a task without that date never matches; completed_* bounds match completed tasks only. project and tag take an id or exact name; an unknown one is an error (\"project not found: ...\"), not an empty list. Contradictory filters are rejected. limit defaults to 50; null returns all; a result the limit cut off has truncated: true.",
		Annotations: readOnly,
		InputSchema: withLimitDefault[omni.TaskFilter](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in omni.TaskFilter) (*mcp.CallToolResult, listTasksOut, error) {
		ts, cut, err := b.ListTasks(ctx, in)
		return nil, listTasksOut{Tasks: nonNil(ts), truncation: truncatedBy(cut)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_projects",
		Description: "List projects, filtered by status (Active, OnHold, Done, Dropped), folder (id or exact name, subfolders included), search or review_due_before (next review on or before a date; with status Active this is the review queue). limit defaults to 50; null returns all; a result the limit cut off has truncated: true.",
		Annotations: readOnly,
		InputSchema: withLimitDefault[omni.ProjectFilter](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in omni.ProjectFilter) (*mcp.CallToolResult, listProjectsOut, error) {
		ps, cut, err := b.ListProjects(ctx, in)
		return nil, listProjectsOut{Projects: nonNil(ps), truncation: truncatedBy(cut)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tags",
		Description: "List tags with status, parent and remainingTasks.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, listTagsOut, error) {
		ts, err := b.ListTags(ctx)
		return nil, listTagsOut{Tags: nonNil(ts)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_folders",
		Description: "List folders with parent and status.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, listFoldersOut, error) {
		fs, err := b.ListFolders(ctx)
		return nil, listFoldersOut{Folders: nonNil(fs)}, err
	})
	addGet(s, "get_task", "Get one task by id; errors if not found or if the id is a project.", b.GetTask)
	addGet(s, "get_project", "Get one project by id; errors if not found.", b.GetProject)
	addGet(s, "get_tag", "Get one tag by id; errors if not found.", b.GetTag)
	addGet(s, "get_folder", "Get one folder by id; errors if not found.", b.GetFolder)
}

func addGet[Out any](s *mcp.Server, name, desc string, get func(context.Context, string) (Out, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc, Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, Out, error) {
			out, err := get(ctx, in.ID)
			return nil, out, err
		})
}
