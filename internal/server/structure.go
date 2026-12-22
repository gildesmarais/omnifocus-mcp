package server

import (
	"context"

	"github.com/gildesmarais/omnifocus-mcp/internal/omni"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type addIn struct {
	Items []omni.StructAdd `json:"items" jsonschema:"projects, tags or folders to create, applied in order"`
}

type editIn struct {
	Items []omni.StructEdit `json:"items" jsonschema:"patches applied in order; omitted field = unchanged"`
}

type refsIn struct {
	Items []omni.StructRef `json:"items" jsonschema:"objects to act on, applied in order"`
}

type structOut struct {
	Results []omni.StructResult `json:"results"`
}

func addStructureTools(s *mcp.Server, b *omni.Bridge) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "add",
		Description: "Create projects, tags or folders in one batch. parent is a folder id (project, folder) or a tag id (tag); omit for the root. status: project Active/OnHold/Done, tag Active/OnHold. Only projects take the add_tasks fields type, defer/due/planned, flagged, note, tags, estimatedMinutes, repetition and completedByChildren. Returns one result per item (id, ok/error, name, status, parent); a failing item does not stop the others.",
		Annotations: notDestructive,
		InputSchema: writeSchema[addIn](false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addIn) (*mcp.CallToolResult, structOut, error) {
		rs, err := b.AddStructure(ctx, in.Items)
		return nil, structOut{Results: rs}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "edit",
		Description: "Patch projects, tags or folders in one batch. All kinds: name, status, move under a parent id or to the root (parent null), or reorder before/after a sibling of the same kind (not both). Status: project Active/OnHold/Done, tag Active/OnHold, folder Active only; Active revives a dropped tag or folder. Only projects, with edit_tasks semantics (null clears note, dates, estimatedMinutes, repetition): type, note, flagged, defer/due/planned, estimatedMinutes, repetition, tags {add, remove}, completedByChildren, and review: reviewInterval, nextReviewDate (stored at local midnight), reviewed true (marks reviewed now and recomputes nextReviewDate; not with nextReviewDate). Returns one result per item; a failing item does not stop the others.",
		Annotations: notDestructive,
		InputSchema: writeSchema[editIn](true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in editIn) (*mcp.CallToolResult, structOut, error) {
		rs, err := b.EditStructure(ctx, in.Items)
		return nil, structOut{Results: rs}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "drop",
		Description: "Drop tasks, projects, tags or folders: reversible, and the safe way to retire an object. Undo with edit status Active (project, tag, folder) or edit_tasks restore true (task). Dropping a project drops its tasks; dropping a folder drops its projects. A tag is refused while it or a descendant tag has remaining tasks. Returns one result per item; a refusal is that item's error.",
		Annotations: destructive,
		InputSchema: writeSchema[refsIn](false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in refsIn) (*mcp.CallToolResult, structOut, error) {
		rs, err := b.DropObjects(ctx, in.Items)
		return nil, structOut{Results: rs}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete",
		Description: "Permanently delete tasks, projects, tags or folders. IRREVERSIBLE; prefer drop. A tag or folder is deleted only when already dropped and empty (delete children first); a task or project only without remaining (incomplete) tasks or subtasks. Returns one result per item; a refusal is that item's error with the reason.",
		Annotations: destructive,
		InputSchema: writeSchema[refsIn](false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in refsIn) (*mcp.CallToolResult, structOut, error) {
		rs, err := b.DeleteObjects(ctx, in.Items)
		return nil, structOut{Results: rs}, err
	})
}
