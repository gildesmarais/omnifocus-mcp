package server

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/gildesmarais/omnifocus-mcp/internal/omni"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect serves the tools over an in-memory transport and returns the client session.
func connect(t *testing.T, r omni.Runner) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := New(&omni.Bridge{Runner: r}, "test").Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

var update = flag.Bool("update", false, "rewrite the generated docs")

type fakeRunner struct{ res string }

func (f fakeRunner) Run(context.Context, string) (string, error) { return f.res, nil }

func TestListPerspectivesOverMCP(t *testing.T) {
	ctx := context.Background()
	cs := connect(t, fakeRunner{`[{"id":null,"name":"Inbox","builtin":true}]`})
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_perspectives"})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out listPerspectivesOut
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Perspectives) != 1 || out.Perspectives[0].Name != "Inbox" {
		t.Fatalf("bad output %s (%v)", raw, err)
	}
}

// The tools/list result is the public contract: any change to a name, description,
// schema or annotation must show up in docs/tools.json and in the
// generated docs/tools.md (go test ./internal/server -update, or make docs).
func TestToolsListGolden(t *testing.T) {
	cs := connect(t, fakeRunner{`[]`})
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(res.Tools, func(i, j int) bool { return res.Tools[i].Name < res.Tools[j].Name })
	instructions := cs.InitializeResult().Instructions
	got, err := toolsJSON(instructions, res.Tools)
	if err != nil {
		t.Fatal(err)
	}
	docs := renderToolsDoc(instructions, res.Tools)
	for path, content := range map[string]string{
		"../../docs/tools.json": got,
		"../../docs/tools.md":   docs,
	} {
		if *update {
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if content != string(want) {
			t.Errorf("tools/list differs from %s; review the change and run make docs", path)
		}
	}
}

func TestToolsListPins(t *testing.T) {
	ctx := context.Background()
	cs := connect(t, fakeRunner{`[]`})
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]*mcp.Tool{}
	for _, tl := range res.Tools {
		tools[tl.Name] = tl
	}
	for _, name := range []string{"list_tasks", "list_projects"} {
		raw, _ := json.Marshal(tools[name].InputSchema)
		var sc struct {
			Required   []string                  `json:"required"`
			Properties map[string]map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(raw, &sc); err != nil {
			t.Fatal(err)
		}
		if d, _ := sc.Properties["limit"]["default"].(float64); d != 50 {
			t.Errorf("%s: limit default = %v, want 50", name, sc.Properties["limit"]["default"])
		}
		for _, r := range sc.Required {
			if r == "limit" {
				t.Errorf("%s: limit must not be required", name)
			}
		}
	}
	if a := tools["list_perspectives"].Annotations; a == nil || !a.ReadOnlyHint {
		t.Errorf("list_perspectives must be readOnly: %+v", a)
	}
	for _, name := range []string{"drop", "delete"} {
		if a := tools[name].Annotations; a == nil || a.DestructiveHint == nil || !*a.DestructiveHint {
			t.Errorf("%s must be destructive: %+v", name, a)
		}
	}
}

// call runs one tool against a fake runner and also returns the script source the bridge sent.
func call(t *testing.T, res string, name string, args map[string]any) (map[string]any, *mcp.CallToolResult, string) {
	t.Helper()
	r := &recRunner{res: res}
	cs := connect(t, r)
	out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := out.StructuredContent.(map[string]any)
	return m, out, r.src
}

type recRunner struct{ res, src string }

func (r *recRunner) Run(_ context.Context, src string) (string, error) {
	r.src = src
	return r.res, nil
}

func TestListTasksLimitDefaultAndNull(t *testing.T) {
	out, res, lastSrc := call(t, `[{"id":"a","name":"n","status":"Available","tags":[]}]`, "list_tasks", map[string]any{"flagged": true})
	if res.IsError || len(out["tasks"].([]any)) != 1 {
		t.Fatalf("%+v", res)
	}
	// The script is asked for one row more than the limit, to tell a cut result from a complete one.
	if !strings.Contains(lastSrc, `\"limit\":51`) || !strings.Contains(lastSrc, `\"flagged\":true`) {
		t.Fatalf("default limit/flagged not sent: %s", lastSrc)
	}
	_, _, lastSrc = call(t, `[]`, "list_tasks", map[string]any{"limit": nil})
	// null limit is dropped by omitempty; scripts treat absent like null ("all").
	if strings.Contains(lastSrc, `\"limit\"`) {
		t.Fatalf("null limit must not become a number: %s", lastSrc)
	}
}

func TestOtherReadToolsOverMCP(t *testing.T) {
	out, res, src := call(t, `[{"id":"p","name":"P","status":"OnHold","tags":[]}]`, "list_projects", map[string]any{"status": "OnHold", "folder": "F"})
	if res.IsError || len(out["projects"].([]any)) != 1 {
		t.Fatalf("list_projects: %+v", res)
	}
	if !strings.Contains(src, `\"status\":\"OnHold\"`) || !strings.Contains(src, `\"folder\":\"F\"`) {
		t.Fatalf("status/folder not forwarded: %s", src)
	}
	out, res, _ = call(t, `[{"id":"t","name":"T","status":"Active","remainingTasks":4}]`, "list_tags", map[string]any{})
	if res.IsError || out["tags"].([]any)[0].(map[string]any)["remainingTasks"] != float64(4) {
		t.Fatalf("list_tags: %+v", res)
	}
	out, res, _ = call(t, `[{"id":"f","name":"F","status":"Active"}]`, "list_folders", map[string]any{})
	if res.IsError || len(out["folders"].([]any)) != 1 {
		t.Fatalf("list_folders: %+v", res)
	}
}

// Decoding and ErrNotFound live in omni; here only the error mapping over MCP.
func TestGettersMissingIDIsToolError(t *testing.T) {
	for _, tool := range []string{"get_task", "get_project", "get_tag", "get_folder"} {
		if _, res, _ := call(t, `[]`, tool, map[string]any{"id": "nope"}); !res.IsError {
			t.Errorf("%s: want error for missing id", tool)
		}
	}
}

// A client may send `arguments: null`; tools with schema defaults must not crash the server.
func TestNullArgumentsDoNotPanic(t *testing.T) {
	ctx := context.Background()
	cs := connect(t, fakeRunner{`[]`})
	for _, tool := range []string{"list_tasks", "list_projects", "list_tags", "list_folders", "list_perspectives"} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: json.RawMessage("null")})
		if err != nil || res.IsError {
			t.Errorf("%s: err=%v res=%+v", tool, err, res)
		}
	}
	// Getters require an id: null arguments must come back as an error, not a panic or hang.
	for _, tool := range []string{"get_task", "get_project", "get_tag", "get_folder"} {
		if res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: json.RawMessage("null")}); err == nil && !res.IsError {
			t.Errorf("%s: want error for null arguments, got %+v", tool, res)
		}
	}
}

func TestEditTasksOverMCP(t *testing.T) {
	res := `[{"id":"a","ok":true,"task":{"id":"a","name":"N","status":"Available","tags":[]}}]`
	out, r, lastSrc := call(t, res, "edit_tasks", map[string]any{"patches": []any{map[string]any{"id": "a", "defer": nil, "flagged": true}}})
	if r.IsError {
		t.Fatalf("%+v", r)
	}
	rs := out["results"].([]any)
	if len(rs) != 1 || rs[0].(map[string]any)["ok"] != true {
		t.Fatalf("%v", out)
	}
	if !strings.Contains(lastSrc, `\"defer\":null`) {
		t.Fatalf("null defer not forwarded: %s", lastSrc)
	}
}

func TestAddTasksOverMCP(t *testing.T) {
	res := `[{"id":"n","ok":true,"task":{"id":"n","name":"Buy milk","status":"Available","tags":[]}}]`
	out, r, src := call(t, res, "add_tasks", map[string]any{"tasks": []any{map[string]any{"name": "Buy milk", "project": "p1", "due": "2026-11-20"}}})
	if r.IsError {
		t.Fatalf("add_tasks: %+v", r)
	}
	task := out["results"].([]any)[0].(map[string]any)["task"].(map[string]any)
	if task["name"] != "Buy milk" {
		t.Fatalf("task not decoded: %v", out)
	}
	if !strings.Contains(src, `\"project\":\"p1\"`) || !strings.Contains(src, `\"due\":\"2026-11-20\"`) {
		t.Fatalf("project/due not forwarded: %s", src)
	}
}

func TestStructureToolsOverMCP(t *testing.T) {
	res := `[{"id":"a","kind":"tag","ok":true,"name":"T","status":"Active"}]`
	out, r, lastSrc := call(t, res, "edit", map[string]any{"items": []any{map[string]any{"kind": "tag", "id": "a", "move": map[string]any{"parent": nil}}}})
	if r.IsError || out["results"].([]any)[0].(map[string]any)["ok"] != true {
		t.Fatalf("edit: %+v", r)
	}
	if !strings.Contains(lastSrc, `\"move\":{\"parent\":null}`) {
		t.Fatalf("root move not forwarded: %s", lastSrc)
	}
	for tool, args := range map[string]map[string]any{
		"add": {"items": []any{map[string]any{"kind": "tag", "name": "x"}}},
	} {
		if _, r, _ := call(t, res, tool, args); r.IsError {
			t.Errorf("%s: %+v", tool, r)
		}
	}
}

func TestAddStructureProjectOverMCP(t *testing.T) {
	res := `[{"id":"n","kind":"project","ok":true,"name":"P","status":"OnHold","parent":{"id":"f1","name":"Top"}}]`
	out, r, src := call(t, res, "add", map[string]any{"items": []any{map[string]any{"kind": "project", "name": "P", "parent": "f1", "type": "Sequential", "status": "OnHold"}}})
	if r.IsError {
		t.Fatalf("add: %+v", r)
	}
	for _, want := range []string{`\"parent\":\"f1\"`, `\"type\":\"Sequential\"`, `\"status\":\"OnHold\"`} {
		if !strings.Contains(src, want) {
			t.Errorf("source lacks %s: %s", want, src)
		}
	}
	got := out["results"].([]any)[0].(map[string]any)
	if got["status"] != "OnHold" || got["parent"].(map[string]any)["name"] != "Top" {
		t.Fatalf("envelope: %v", got)
	}
}

// drop and delete keep per-item outcomes: a guard refusal on one item must not hide the other.
func TestDropDeleteMixedResultsOverMCP(t *testing.T) {
	res := `[{"id":"a","kind":"tag","ok":true,"name":"T","status":"Dropped"},{"id":"b","kind":"project","ok":false,"error":{"code":"refused","message":"project has 2 remaining task(s)","hint":"Drop it instead."}}]`
	items := []any{map[string]any{"kind": "tag", "id": "a"}, map[string]any{"kind": "project", "id": "b"}}
	for _, tool := range []string{"drop", "delete"} {
		out, r, _ := call(t, res, tool, map[string]any{"items": items})
		if r.IsError {
			t.Fatalf("%s: %+v", tool, r)
		}
		rs := out["results"].([]any)
		first, second := rs[0].(map[string]any), rs[1].(map[string]any)
		if len(rs) != 2 || first["id"] != "a" || first["ok"] != true || second["id"] != "b" || second["ok"] != false ||
			second["kind"] != "project" || second["error"].(map[string]any)["code"] != "refused" || second["error"].(map[string]any)["hint"] != "Drop it instead." {
			t.Errorf("%s: %v", tool, rs)
		}
	}
}

func TestToolAnnotations(t *testing.T) {
	ctx := context.Background()
	cs := connect(t, fakeRunner{`[]`})
	n := 0
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		n++
		a := tool.Annotations
		if a == nil || a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Errorf("%s: OpenWorldHint must be false", tool.Name)
		}
		if (tool.Name == "add" || tool.Name == "add_tasks") && a != nil && a.IdempotentHint {
			t.Errorf("%s: adds are not idempotent", tool.Name)
		}
		if tool.Name == "drop" && !strings.Contains(tool.Description, "drops its tasks") {
			t.Errorf("drop description: %s", tool.Description)
		}
	}
	if n < 14 {
		t.Fatalf("only %d tools listed", n)
	}
}

// Add semantics have no clear: the add schemas must not advertise null anywhere,
// and a null in an add item is refused before any script runs.
func TestAddSchemasForbidNull(t *testing.T) {
	ctx := context.Background()
	r := &recRunner{res: `[]`}
	cs := connect(t, r)
	for tl, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if raw, _ := json.Marshal(tl.InputSchema); (tl.Name == "add" || tl.Name == "add_tasks") && strings.Contains(string(raw), `"null"`) {
			t.Errorf("%s input schema allows null: %s", tl.Name, raw)
		}
	}
	for _, c := range []struct {
		tool, key string
		item      map[string]any
	}{
		{"add_tasks", "tasks", map[string]any{"name": "T", "estimatedMinutes": nil}},
		{"add_tasks", "tasks", map[string]any{"name": "T", "repetition": nil}},
		{"add", "items", map[string]any{"kind": "project", "name": "P", "repetition": nil}},
		{"add", "items", map[string]any{"kind": "project", "name": "P", "estimatedMinutes": nil}},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: c.tool, Arguments: map[string]any{c.key: []any{c.item}}})
		if err == nil && !res.IsError {
			t.Errorf("%s %v: null accepted", c.tool, c.item)
		}
	}
	if r.src != "" {
		t.Errorf("a script ran: %s", r.src)
	}
}

func TestEditProjectAndFolderRestoreOverMCP(t *testing.T) {
	res := `[{"id":"p","kind":"project","ok":true,"name":"P","status":"Active"},{"id":"f","kind":"folder","ok":true,"name":"F","status":"Active"}]`
	out, r, src := call(t, res, "edit", map[string]any{"items": []any{
		map[string]any{"kind": "project", "id": "p", "type": "SingleActions", "note": nil, "due": nil, "estimatedMinutes": nil, "repetition": nil, "completedByChildren": true},
		map[string]any{"kind": "folder", "id": "f", "status": "Active"},
	}})
	if r.IsError {
		t.Fatalf("edit: %+v", r)
	}
	for _, want := range []string{`\"type\":\"SingleActions\"`, `\"note\":null`, `\"due\":null`, `\"estimatedMinutes\":null`, `\"repetition\":null`, `\"completedByChildren\":true`, `\"kind\":\"folder\",\"id\":\"f\",\"status\":\"Active\"`} {
		if !strings.Contains(src, want) {
			t.Errorf("source lacks %s: %s", want, src)
		}
	}
	if rs := out["results"].([]any); len(rs) != 2 || rs[1].(map[string]any)["status"] != "Active" {
		t.Fatalf("results: %v", rs)
	}
}

// What omni validates per item is also in the schema (enums, minimums, no stray
// null), so a violation fails the whole call before any script runs.
func TestSchemaRejectsEnumMinimumAndNullBeforeAnyScript(t *testing.T) {
	rep := func(k, v string) map[string]any {
		r := map[string]any{"rule": "FREQ=DAILY", "scheduleType": "Regularly", "anchor": "DueDate", "catchUp": false}
		r[k] = v
		return r
	}
	for name, c := range map[string]struct {
		tool string
		args map[string]any
	}{
		"task scheduleType":    {"add_tasks", map[string]any{"tasks": []any{map[string]any{"name": "T", "repetition": rep("scheduleType", "None")}}}},
		"task anchor":          {"add_tasks", map[string]any{"tasks": []any{map[string]any{"name": "T", "repetition": rep("anchor", "dueDate")}}}},
		"task estimate":        {"add_tasks", map[string]any{"tasks": []any{map[string]any{"name": "T", "estimatedMinutes": -1}}}},
		"edit task anchor":     {"edit_tasks", map[string]any{"patches": []any{map[string]any{"id": "a", "repetition": rep("anchor", "Never")}}}},
		"project type":         {"add", map[string]any{"items": []any{map[string]any{"kind": "project", "name": "P", "type": "parallel"}}}},
		"project estimate":     {"add", map[string]any{"items": []any{map[string]any{"kind": "project", "name": "P", "estimatedMinutes": -1}}}},
		"edit project type":    {"edit", map[string]any{"items": []any{map[string]any{"kind": "project", "id": "a", "type": "Serial"}}}},
		"review unit":          {"edit", map[string]any{"items": []any{map[string]any{"kind": "project", "id": "a", "reviewInterval": map[string]any{"steps": 1, "unit": "week"}}}}},
		"review steps":         {"edit", map[string]any{"items": []any{map[string]any{"kind": "project", "id": "a", "reviewInterval": map[string]any{"steps": 0, "unit": "weeks"}}}}},
		"drop null items":      {"drop", map[string]any{"items": nil}},
		"delete null items":    {"delete", map[string]any{"items": nil}},
		"list_tasks flagged":   {"list_tasks", map[string]any{"flagged": nil}},
		"list_tasks inbox":     {"list_tasks", map[string]any{"inbox": nil}},
		"list_projects status": {"list_projects", map[string]any{"status": nil}},
	} {
		if _, r, src := call(t, `[]`, c.tool, c.args); !r.IsError || src != "" {
			t.Errorf("%s: want rejection before any script, got error=%v src=%q", name, r.IsError, src)
		}
	}
	// the valid names still pass, and limit null still means "all"
	_, r, src := call(t, `[]`, "list_tasks", map[string]any{"limit": nil})
	if r.IsError || src == "" {
		t.Errorf("limit null must stay valid: %+v", r)
	}
	for _, ok := range []string{"Regularly", "FromCompletion"} {
		if _, r, _ := call(t, `[{"ok":true}]`, "add_tasks", map[string]any{"tasks": []any{map[string]any{"name": "T", "repetition": rep("scheduleType", ok)}}}); r.IsError {
			t.Errorf("scheduleType %s rejected: %+v", ok, r)
		}
	}
}

// Null means "clear" only on clearable fields; anywhere else the schema rejects
// the whole call before a script runs.
func TestNullOnNonClearableFieldRejected(t *testing.T) {
	for _, c := range []struct {
		tool, key string
		item      map[string]any
	}{
		{"edit_tasks", "patches", map[string]any{"id": "a", "flagged": nil}},
		{"edit_tasks", "patches", map[string]any{"id": "a", "move": nil}},
		{"edit_tasks", "patches", map[string]any{"id": "a", "tags": map[string]any{"add": nil}}},
		{"edit", "items", map[string]any{"kind": "project", "id": "a", "name": nil}},
		{"edit", "items", map[string]any{"kind": "project", "id": "a", "reviewInterval": nil}},
		{"edit", "items", map[string]any{"kind": "project", "id": "a", "reorder": nil}},
	} {
		_, r, src := call(t, `[]`, c.tool, map[string]any{c.key: []any{c.item}})
		if !r.IsError || src != "" {
			t.Errorf("%s %v: want rejection before any script, got error=%v src=%q", c.tool, c.item, r.IsError, src)
		}
	}
}

// The initialize result carries the server instructions the clients show the model.
func TestInitializeInstructions(t *testing.T) {
	if got := connect(t, fakeRunner{`[]`}).InitializeResult().Instructions; got != instructions {
		t.Fatalf("instructions = %q", got)
	}
}

// failureOf decodes a failed call's {code, message, hint} from its text content;
// an error result has no structured content (clients validate that against the output schema).
func failureOf(t *testing.T, r *mcp.CallToolResult) omni.Fault {
	t.Helper()
	if !r.IsError || len(r.Content) != 1 {
		t.Fatalf("want one error content, got %+v", r)
	}
	if r.StructuredContent != nil {
		t.Fatalf("an error result must not carry structuredContent: %v", r.StructuredContent)
	}
	var fromText struct {
		Code, Message, Hint string
	}
	if err := json.Unmarshal([]byte(r.Content[0].(*mcp.TextContent).Text), &fromText); err != nil {
		t.Fatalf("text content is not the fault JSON: %v", err)
	}
	return omni.Fault{Code: omni.Code(fromText.Code), Message: fromText.Message, Hint: fromText.Hint}
}

type errRunner struct{ err error }

func (e errRunner) Run(context.Context, string) (string, error) { return "", e.err }

// Every top-level failure is {code, message, hint}: a missing id, bad arguments,
// a runner failure, a script's thrown fault, OmniFocus unavailable.
func TestToolFailuresAreCodedOverMCP(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		runner omni.Runner
		tool   string
		args   map[string]any
		code   omni.Code
		hint   string
	}{
		{"missing id", fakeRunner{`[]`}, "get_project", map[string]any{"id": "nope"}, omni.CodeNotFound, "list_projects"},
		{"schema violation", fakeRunner{`[]`}, "list_tasks", map[string]any{"limit": "ten"}, omni.CodeInvalid, "Fix the argument"},
		{"contradictory filters", fakeRunner{`[]`}, "list_tasks", map[string]any{"inbox": true, "project": "p"}, omni.CodeInvalid, "Fix the argument"},
		{"runner failure", errRunner{errors.New("exit status 1")}, "list_tags", nil, omni.CodeInternal, "report the message"},
		{"not running", errRunner{omni.ErrNotRunning}, "list_tags", nil, omni.CodeUnavailable, "Open OmniFocus, then retry"},
		{"not authorized", errRunner{omni.ErrNotAuthorized}, "list_tags", nil, omni.CodeUnavailable, "System Settings"},
		{"read deadline", errRunner{context.DeadlineExceeded}, "list_tags", nil, omni.CodeTimeout, "retry later"},
		{"write deadline", errRunner{context.DeadlineExceeded}, "add_tasks", map[string]any{"tasks": []any{map[string]any{"name": "x"}}}, omni.CodeTimeout, "retry later"},
	} {
		cs := connect(t, c.runner)
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		f := failureOf(t, r)
		if f.Code != c.code || !strings.Contains(f.Hint, c.hint) || f.Message == "" {
			t.Errorf("%s: got %+v, want %s with hint containing %q", c.name, f, c.code, c.hint)
		}
	}
}

// A coded fault from below reaches the caller with its code and hint.
func TestScriptFaultOverMCP(t *testing.T) {
	var f omni.Fault
	if err := json.Unmarshal([]byte(`{"code":"not_found","message":"project not found: X","object":"project"}`), &f); err != nil {
		t.Fatal(err)
	}
	res, err := connect(t, errRunner{&f}).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_tasks", Arguments: map[string]any{"project": "X"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := failureOf(t, res); got.Code != omni.CodeNotFound || !strings.Contains(got.Hint, "list_projects") || !strings.Contains(got.Message, "project not found: X") {
		t.Fatalf("got %+v", got)
	}
}

// A limit that cut the list says so; a complete list carries neither field.
func TestListsReportTruncation(t *testing.T) {
	three := `[{"id":"a","name":"n","status":"Available","tags":[]},{"id":"b","name":"n","status":"Available","tags":[]},{"id":"c","name":"n","status":"Available","tags":[]}]`
	out, r, _ := call(t, three, "list_tasks", map[string]any{"limit": 2})
	if r.IsError || len(out["tasks"].([]any)) != 2 || out["truncated"] != true || !strings.Contains(out["hint"].(string), "limit: null") {
		t.Fatalf("list_tasks: %v", out)
	}
	out, _, _ = call(t, three, "list_tasks", map[string]any{"limit": 3})
	if _, cut := out["truncated"]; cut || len(out["tasks"].([]any)) != 3 {
		t.Fatalf("a full list is not truncated: %v", out)
	}
	out, _, _ = call(t, three, "list_tasks", map[string]any{"limit": nil})
	if _, cut := out["truncated"]; cut {
		t.Fatalf("limit null is never truncated: %v", out)
	}
	proj := `[{"id":"a","name":"n","status":"Active","tags":[]},{"id":"b","name":"n","status":"Active","tags":[]}]`
	out, _, _ = call(t, proj, "list_projects", map[string]any{"limit": 1})
	if len(out["projects"].([]any)) != 1 || out["truncated"] != true || out["hint"] == "" {
		t.Fatalf("list_projects: %v", out)
	}
}

// limit 0 asks for no rows: any row there is means truncated, none means a plain empty list.
func TestListLimitZeroTruncation(t *testing.T) {
	out, r, _ := call(t, `[{"id":"a","name":"n","status":"Available","tags":[]}]`, "list_tasks", map[string]any{"limit": 0})
	if r.IsError || len(out["tasks"].([]any)) != 0 || out["truncated"] != true {
		t.Fatalf("limit 0 with rows: %v", out)
	}
	out, _, _ = call(t, `[]`, "list_tasks", map[string]any{"limit": 0})
	if _, cut := out["truncated"]; cut || len(out["tasks"].([]any)) != 0 {
		t.Fatalf("limit 0 without rows: %v", out)
	}
	out, _, _ = call(t, `[{"id":"a","name":"n","status":"Active","tags":[]}]`, "list_projects", map[string]any{"limit": 0})
	if len(out["projects"].([]any)) != 0 || out["truncated"] != true {
		t.Fatalf("list_projects limit 0: %v", out)
	}
}
