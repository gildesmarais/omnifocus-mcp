package omni

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

// The harness runs the embedded scripts, byte for byte as the bridge sends
// them (compose: prelude + script + JSON args), in an in-process JS engine over
// a fake OmniFocus object model (testdata/fake_omni.js). It exists because
// source-substring guards cannot tell whether a script works against Omni's
// collections, which are not JS Arrays. Nothing here shells out.

//go:embed testdata/fake_omni.js
var fakeOmni string

type fakeTask struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Note        string   `json:"note,omitempty"`
	Flagged     bool     `json:"flagged,omitempty"`
	Completed   bool     `json:"completed,omitempty"`
	Status      string   `json:"status,omitempty"`
	Inbox       bool     `json:"inbox,omitempty"`
	Project     string   `json:"project,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Due         string   `json:"due,omitempty"`
	CompletedAt string   `json:"completedAt,omitempty"`
}

type fakeNamed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type fakeWorld struct {
	Tasks    []fakeTask  `json:"tasks"`
	Projects []fakeNamed `json:"projects"`
	Tags     []fakeNamed `json:"tags"`
}

type jsRun struct {
	out     string         // the script's JSON result
	reads   map[string]int // task property reads, by property name
	deleted []string       // ids passed to deleteObject
	err     error          // the script's thrown error
}

// runJS runs script s over world with args, as the bridge would.
func runJS(t *testing.T, s script, world fakeWorld, args any) jsRun {
	t.Helper()
	body, err := s.body()
	if err != nil {
		t.Fatal(err)
	}
	return runBody(t, body, world, args)
}

func runBody(t *testing.T, body string, world fakeWorld, args any) jsRun {
	t.Helper()
	src, err := compose(body, args)
	if err != nil {
		t.Fatal(err)
	}
	w, err := json.Marshal(world)
	if err != nil {
		t.Fatal(err)
	}
	vm := goja.New()
	if _, err := vm.RunString(fakeOmni + "\nbuild(" + string(w) + ");"); err != nil {
		t.Fatalf("fake world: %v", err)
	}
	var r jsRun
	v, err := vm.RunString(src)
	if err != nil {
		var ex *goja.Exception
		if !errors.As(err, &ex) {
			t.Fatal(err)
		}
		r.err = errors.New(ex.Value().ToObject(vm).Get("message").String())
		return r
	}
	r.out = v.String()
	for _, probe := range []struct {
		expr string
		into any
	}{{"JSON.stringify(__reads)", &r.reads}, {"JSON.stringify(__deleted)", &r.deleted}} {
		res, err := vm.RunString(probe.expr)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(res.String()), probe.into); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// ids decodes a task list result into its ids, in order.
func ids(t *testing.T, r jsRun) []string {
	t.Helper()
	if r.err != nil {
		t.Fatalf("script error: %v", r.err)
	}
	var ts []struct{ ID string }
	if err := json.Unmarshal([]byte(r.out), &ts); err != nil {
		t.Fatalf("decode %q: %v", r.out, err)
	}
	out := []string{}
	for _, x := range ts {
		out = append(out, x.ID)
	}
	return out
}

func wantIDs(t *testing.T, r jsRun, want ...string) {
	t.Helper()
	if got := ids(t, r); !reflect.DeepEqual(got, append([]string{}, want...)) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

// sample: two projects, an inbox task, tags, and every status.
var sample = fakeWorld{
	Projects: []fakeNamed{{"p1", "Alpha"}, {"p2", "Beta"}},
	Tags:     []fakeNamed{{"g1", "home"}, {"g2", "work"}},
	Tasks: []fakeTask{
		{ID: "t1", Name: "Buy milk", Project: "p1", Tags: []string{"g1"}, Flagged: true},
		{ID: "t2", Name: "Write report", Note: "quarterly numbers", Project: "p1", Tags: []string{"g2"}, Due: "2026-03-01T09:00:00"},
		{ID: "t3", Name: "Call plumber", Project: "p2", Tags: []string{"g1", "g2"}},
		{ID: "t4", Name: "Old thing", Project: "p2", Status: "Completed", Completed: true, CompletedAt: "2026-02-01T10:00:00"},
		{ID: "t5", Name: "Abandoned", Project: "p2", Status: "Dropped"},
		{ID: "t6", Name: "Loose end", Inbox: true},
	},
}

func TestTasksProjectFilterSpreadsCollection(t *testing.T) {
	wantIDs(t, runJS(t, scriptTasks, sample, map[string]any{"project": "Alpha"}), "t1", "t2")
	wantIDs(t, runJS(t, scriptTasks, sample, map[string]any{"project": "p2"}), "t3", "t4", "t5")
}

func TestTasksFilters(t *testing.T) {
	for _, tc := range []struct {
		name string
		args map[string]any
		want []string
	}{
		{"no filter", map[string]any{}, []string{"t1", "t2", "t3", "t4", "t5", "t6"}},
		{"tag by name", map[string]any{"tag": "home"}, []string{"t1", "t3"}},
		{"tag by id", map[string]any{"tag": "g2"}, []string{"t2", "t3"}},
		{"project and tag", map[string]any{"project": "Alpha", "tag": "work"}, []string{"t2"}},
		{"search name", map[string]any{"search": "MILK"}, []string{"t1"}},
		{"search note", map[string]any{"search": "quarterly"}, []string{"t2"}},
		{"limit", map[string]any{"limit": 2}, []string{"t1", "t2"}},
		{"completed", map[string]any{"completed": true}, []string{"t4"}},
		{"not completed", map[string]any{"completed": false}, []string{"t1", "t2", "t3", "t5", "t6"}},
		{"dropped", map[string]any{"dropped": true}, []string{"t5"}},
		{"available", map[string]any{"available": true}, []string{"t1", "t2", "t3", "t6"}},
		{"flagged", map[string]any{"flagged": true}, []string{"t1"}},
		{"inbox", map[string]any{"inbox": true}, []string{"t6"}},
		{"not inbox", map[string]any{"inbox": false}, []string{"t1", "t2", "t3", "t4", "t5"}},
		{"untagged", map[string]any{"untagged": true}, []string{"t4", "t5", "t6"}},
		{"due_before", map[string]any{"due_before": "2026-03-01T09:00:00"}, []string{"t2"}},
		{"completed_after", map[string]any{"completed_after": "2026-01-15T00:00:00"}, []string{"t4"}},
	} {
		t.Run(tc.name, func(t *testing.T) { wantIDs(t, runJS(t, scriptTasks, sample, tc.args), tc.want...) })
	}
}

// taskStatus is one of the dearest reads per task, so a scan whose filters do
// not ask about status must not pay it. The search matches nothing, so no task
// is shaped (shaping reads status once per returned task).
func TestTasksStatusReadOnlyWhenAsked(t *testing.T) {
	const none = "no such text anywhere"
	for _, tc := range []struct {
		name string
		args map[string]any
		want bool
	}{
		{"search only", map[string]any{"search": none}, false},
		{"flagged", map[string]any{"flagged": true, "search": none}, false},
		{"tag", map[string]any{"tag": "home", "search": none}, false},
		{"dropped asks", map[string]any{"dropped": false}, true},
		{"available asks", map[string]any{"available": true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runJS(t, scriptTasks, sample, tc.args)
			if got := r.reads["taskStatus"] > 0; got != tc.want {
				t.Errorf("taskStatus reads = %d, want reads: %v", r.reads["taskStatus"], tc.want)
			}
		})
	}
}

// osascriptStderr is what a real OmniFocus puts on stderr for a script that
// threw msg: repeated "Error: " prefixes and a trailing position and code.
func osascriptStderr(msg string) string {
	return "osascript: exit status 1: execution error: Error: Error: Error: " + msg + " undefined:79:61 (3)"
}

// A script's thrown error is a Fault; classify decodes it from the osascript text.
func thrown(t *testing.T, err error) *Fault {
	t.Helper()
	if err == nil {
		t.Fatal("script did not throw")
	}
	f, ok := classify(osascriptStderr(err.Error()), errors.New("exit status 1")).(*Fault)
	if !ok {
		t.Fatalf("not a fault: %v", err)
	}
	return f
}

func TestTasksUnknownProjectOrTagIsAnError(t *testing.T) {
	for _, tc := range []struct {
		args map[string]any
		want string
		hint string
	}{
		{map[string]any{"project": "Nope"}, "project not found: Nope", "list_projects"},
		{map[string]any{"tag": "nope"}, "tag not found: nope", "list_tags"},
	} {
		f := thrown(t, runJS(t, scriptTasks, sample, tc.args).err)
		if f.Code != CodeNotFound || f.Message != tc.want || !strings.Contains(f.Hint, tc.hint) {
			t.Errorf("%v: fault = %+v, want not_found %q with a %s hint", tc.args, f, tc.want, tc.hint)
		}
	}
	// A known project or tag with no matching tasks stays an empty list, not an error.
	wantIDs(t, runJS(t, scriptTasks, sample, map[string]any{"project": "Alpha", "search": "zzz"}))
	empty := fakeWorld{Projects: sample.Projects, Tags: sample.Tags}
	wantIDs(t, runJS(t, scriptTasks, empty, map[string]any{"project": "Alpha"}))
	wantIDs(t, runJS(t, scriptTasks, empty, map[string]any{"tag": "home"}))
}

func TestDeleteRefusesProjectWithRemainingTasks(t *testing.T) {
	w := sample
	w.Projects = append(append([]fakeNamed{}, sample.Projects...), fakeNamed{"p3", "Done"})
	w.Tasks = append(append([]fakeTask{}, sample.Tasks...), fakeTask{ID: "t7", Name: "finished", Project: "p3", Status: "Completed", Completed: true})
	r := runJS(t, scriptDelete, w, map[string]any{"items": []map[string]any{{"kind": "project", "id": "p1"}, {"kind": "project", "id": "p3"}}})
	if r.err != nil {
		t.Fatal(r.err)
	}
	var res []struct {
		ID    string
		OK    bool
		Error *Fault
	}
	if err := json.Unmarshal([]byte(r.out), &res); err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].OK || res[0].Error.Code != CodeRefused || !strings.Contains(res[0].Error.Message, "2 remaining task(s)") || !strings.Contains(res[0].Error.Hint, "Drop it instead") || !res[1].OK {
		t.Fatalf("results = %+v", res)
	}
	if !reflect.DeepEqual(r.deleted, []string{"p3"}) {
		t.Errorf("deleted = %v, want only the project without remaining tasks", r.deleted)
	}
}

func TestDropRefusesTagWithRemainingTasks(t *testing.T) {
	r := runJS(t, scriptDrop, sample, map[string]any{"items": []map[string]any{{"kind": "tag", "id": "g1"}}})
	if r.err != nil {
		t.Fatal(r.err)
	}
	var res []struct {
		OK    bool
		Error *Fault
	}
	if err := json.Unmarshal([]byte(r.out), &res); err != nil || len(res) != 1 || res[0].OK {
		t.Fatalf("result = %s (%v)", r.out, err)
	}
	if f := res[0].Error; f.Code != CodeRefused || !strings.Contains(f.Message, "tag still has 2 remaining task(s)") || !strings.Contains(f.Hint, "Untag or complete") {
		t.Errorf("fault = %+v", f)
	}
}

// Task.byIdentifier(projectId) returns the project's root task; every task
// lookup must refuse it rather than treat a project as a task.
func TestProjectIDIsNotATask(t *testing.T) {
	const want = "task p1 is a project"
	if f := thrown(t, runJS(t, scriptTasks, sample, map[string]any{"id": "p1"}).err); f.Code != CodeInvalid || f.Message != want || !strings.Contains(f.Hint, "get_project") {
		t.Errorf("tasks: fault = %+v, want invalid_argument %q", f, want)
	}
	for _, s := range []script{scriptDrop, scriptDelete} {
		r := runJS(t, s, sample, map[string]any{"items": []map[string]any{{"kind": "task", "id": "p1"}}})
		if r.err != nil || !strings.Contains(r.out, `"ok":false`) || !strings.Contains(r.out, want) {
			t.Errorf("%s: out = %s err = %v", s.name, r.out, r.err)
		}
	}
	wantIDs(t, runJS(t, scriptTasks, sample, map[string]any{"id": "t1"}), "t1")
}

// Omni collections have numeric indices (and no Array methods beyond the few
// OmniCollection in types/omnifocus.d.ts declares); the fake must keep both.
func TestCollectionsAreIndexable(t *testing.T) {
	const body = `(function (args) {
  const c = flattenedTasks;
  return [c[0].id.primaryKey, c[c.length - 1].id.primaryKey, flattenedProjects[1].flattenedTasks[0].id.primaryKey, c[2].tags[1].id.primaryKey, Array.isArray(c), c[c.length] === undefined];
})`
	r := runBody(t, body, sample, map[string]any{})
	if r.err != nil {
		t.Fatal(r.err)
	}
	if want := `["t1","t6","t3","g2",false,true]`; r.out != want {
		t.Errorf("out = %s, want %s", r.out, want)
	}
}

// gojaRunner runs a composed script in the fake OmniFocus, so a Bridge test can
// exercise a script end to end.
type gojaRunner struct{ world fakeWorld }

func (g gojaRunner) Run(_ context.Context, src string) (string, error) {
	w, err := json.Marshal(g.world)
	if err != nil {
		return "", err
	}
	vm := goja.New()
	if _, err := vm.RunString(fakeOmni + "\nbuild(" + string(w) + ");"); err != nil {
		return "", err
	}
	v, err := vm.RunString(src)
	if err != nil {
		var ex *goja.Exception
		if errors.As(err, &ex) {
			return "", classify(osascriptStderr(ex.Value().ToObject(vm).Get("message").String()), err)
		}
		return "", err
	}
	return v.String(), nil
}

// The script is asked for limit+1 rows; the bridge cuts back to limit and says
// whether the limit hid any.
func TestListTasksReportsTruncation(t *testing.T) {
	b := &Bridge{Runner: gojaRunner{sample}} // six tasks
	two, zero, six, seven := 2, 0, 6, 7
	for _, tc := range []struct {
		name  string
		limit *int
		n     int
		cut   bool
	}{
		{"limit below the count", &two, 2, true},
		{"limit zero", &zero, 0, true},
		{"limit equals the count", &six, 6, false},
		{"limit above the count", &seven, 6, false},
		{"no limit", nil, 6, false},
	} {
		got, cut, err := b.ListTasks(context.Background(), TaskFilter{Limit: tc.limit})
		if err != nil || len(got) != tc.n || cut != tc.cut {
			t.Errorf("%s: %d tasks, truncated %v, err %v; want %d, %v", tc.name, len(got), cut, err, tc.n, tc.cut)
		}
	}
}

// A failing script reaches the bridge as a coded Fault: a missing id from a write item.
func TestScriptFaultsDecodePerItem(t *testing.T) {
	b := &Bridge{Runner: gojaRunner{sample}}
	got, err := b.DeleteObjects(context.Background(), []StructRef{{Kind: "project", ID: "p1"}, {Kind: "tag", ID: "nope"}, {Kind: "task", ID: "p1"}})
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	want := []struct {
		code Code
		hint string
	}{{CodeRefused, "Drop it instead"}, {CodeNotFound, "list_tags"}, {CodeInvalid, "get_project"}}
	for i, w := range want {
		if got[i].OK || got[i].Error == nil || got[i].Error.Code != w.code || !strings.Contains(got[i].Error.Hint, w.hint) {
			t.Errorf("item %d: %+v, want %s with hint containing %q", i, got[i].Error, w.code, w.hint)
		}
	}
}

// A top-level throw reaches the caller as its coded Fault through the real stderr wrapping.
func TestUnknownFilterFaultsThroughBridge(t *testing.T) {
	b := &Bridge{Runner: gojaRunner{sample}}
	for filter, hint := range map[string]string{"project": "list_projects", "tag": "list_tags"} {
		_, _, err := b.ListTasks(context.Background(), TaskFilter{Project: map[bool]string{true: "Nope"}[filter == "project"], Tag: map[bool]string{true: "nope"}[filter == "tag"]})
		if f := FaultOf(err); f.Code != CodeNotFound || !strings.Contains(f.Hint, hint) || !strings.Contains(f.Message, "not found: ") {
			t.Errorf("%s: %+v", filter, f)
		}
	}
}
