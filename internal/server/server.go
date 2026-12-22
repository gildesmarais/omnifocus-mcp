// Package server registers MCP tools and maps them onto the omni bridge.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gildesmarais/omnifocus-mcp/internal/omni"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Tool annotations, shared by every tool file.
var (
	readOnly       = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	notDestructive = &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	destructive    = &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}
)

// instructions are the cross-tool rules no single tool description owns. The
// per-tool contract stays in the descriptions and schemas, rendered in docs/tools.md (make docs), semantics in docs/semantics.md.
const instructions = `OmniFocus via Omni Automation. Ids are OmniFocus primary keys. Tag references in writes take an id or an unambiguous exact name (a name shared by several tags is an error: use the id); project, tag and folder filters take an id or an exact name.
Dates are ISO 8601; without an offset they are local time.
Patches: an omitted field is unchanged; null clears, only on fields that say so. Any other null, or any schema violation, rejects the whole call before a script runs.
Batch tools return one result per item, in order; a failing item never aborts the rest, and the edits within one item are not atomic.
Every failure, whole call or one batch item, is {code, message, hint}: act on the hint, branch on the code (not_found, ambiguous, invalid_argument, timeout, cancelled, refused, partial, unavailable, internal). unavailable means OmniFocus is not running or not allowed: tell the user. A list cut off by its limit says so with truncated: true and a hint.
Calls run one at a time. After a read timeout, narrow the filters or set a limit. A write that fails with partial may have applied wholly or partly: list the affected objects before retrying.
drop is reversible, delete is not: use delete only on explicit intent.`

// New builds the MCP server with every implemented tool registered.
func New(b *omni.Bridge, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "omnifocus-mcp", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	addReadTools(s, b)
	addWriteTools(s, b)
	addStructureTools(s, b)
	s.AddReceivingMiddleware(hardenCalls)
	return s
}

// hardenCalls keeps the server alive on any tool input: `arguments: null` (or
// absent) becomes `{}` before the SDK applies schema defaults (it panics on a
// nil map), and a panic anywhere below becomes an internal failure instead of a
// crash. It is also the one funnel that gives every tool failure the same
// {code, message, hint} body (failure).
func hardenCalls(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
		call, isCall := req.(*mcp.CallToolRequest)
		if isCall && call.Params != nil {
			if a := bytes.TrimSpace(call.Params.Arguments); len(a) == 0 || bytes.Equal(a, []byte("null")) {
				call.Params.Arguments = []byte("{}")
			}
		}
		defer func() {
			if r := recover(); r != nil {
				res, err = nil, fmt.Errorf("internal error: %v", r)
				if isCall {
					res, err = failure(omni.FaultOf(err)), nil
				}
			}
		}()
		res, err = next(ctx, method, req)
		if r, ok := res.(*mcp.CallToolResult); ok && err == nil && r != nil && r.IsError && r.GetError() != nil {
			res = failure(faultOf(r.GetError()))
		}
		return res, err
	}
}

// argumentsFailure is how the SDK words an input that fails its schema.
const argumentsFailure = `validating "arguments"`

// faultOf maps a tool failure to its Fault. An error the handlers did not
// produce and the SDK worded as a schema failure is the caller's invalid input.
func faultOf(err error) *omni.Fault {
	if strings.HasPrefix(err.Error(), argumentsFailure) {
		return omni.FaultOf(omni.InvalidArgument(err))
	}
	return omni.FaultOf(err)
}

// failure is the tool result of a failed call: the Fault as JSON in the text
// content. It carries no structured content, since clients validate that
// against the tool's output schema, which describes a success.
func failure(f *omni.Fault) *mcp.CallToolResult {
	raw, err := json.Marshal(f)
	if err != nil {
		raw = []byte(`{"code":"internal","message":"unencodable failure","hint":"Report this."}`)
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}
}
