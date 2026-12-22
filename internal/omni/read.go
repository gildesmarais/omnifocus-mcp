package omni

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Ref is an id+name pointer to a related object.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Task is a task as OmniFocus reports it. Dates are local ISO 8601 without offset.
type Task struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Note        string `json:"note,omitempty"`
	Status      string `json:"status"`
	Flagged     bool   `json:"flagged"`
	Completed   bool   `json:"completed"`
	Dropped     bool   `json:"dropped"`
	Available   bool   `json:"available"`
	Blocked     bool   `json:"blocked"`
	Inbox       bool   `json:"inbox"`
	Project     *Ref   `json:"project,omitempty"`
	Parent      *Ref   `json:"parent,omitempty"`
	Tags        []Ref  `json:"tags"`
	Defer       string `json:"defer,omitempty"`
	Due         string `json:"due,omitempty"`
	Planned     string `json:"planned,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`

	EstimatedMinutes    *int        `json:"estimatedMinutes,omitempty"`
	Repetition          *Repetition `json:"repetition,omitempty"`
	HasChildren         bool        `json:"hasChildren"`
	Sequential          bool        `json:"sequential"`
	CompletedByChildren bool        `json:"completedByChildren"`
	DropDate            string      `json:"dropDate,omitempty"`
	Added               string      `json:"added"`
	Modified            string      `json:"modified"`
}

// Repetition is a repeat rule, as read from OmniFocus and as written: an RRULE
// string, how the next occurrence is scheduled (ScheduleType), which date the
// rule moves (Anchor) and whether missed occurrences are skipped (CatchUp). It
// owns the shape and its validation for every object that repeats.
type Repetition struct {
	Rule         string       `json:"rule" jsonschema:"RRULE string, e.g. FREQ=WEEKLY;INTERVAL=1;BYDAY=FR"`
	ScheduleType ScheduleType `json:"scheduleType" jsonschema:"how the next occurrence is scheduled"`
	Anchor       Anchor       `json:"anchor" jsonschema:"the date the rule moves"`
	CatchUp      bool         `json:"catchUp" jsonschema:"skip occurrences already past"`
}

func (r Repetition) check() error {
	var errs []error
	if strings.TrimSpace(r.Rule) == "" {
		errs = append(errs, errors.New("repetition.rule: must not be empty"))
	}
	errs = append(errs, checkEnum("repetition.scheduleType", r.ScheduleType), checkEnum("repetition.anchor", r.Anchor))
	return errors.Join(errs...)
}

// ReviewInterval is how often a project is reviewed.
type ReviewInterval struct {
	Steps Steps      `json:"steps"`
	Unit  ReviewUnit `json:"unit"`
}

func (r ReviewInterval) check() error {
	return errors.Join(checkBound("reviewInterval.steps", r.Steps), checkEnum("reviewInterval.unit", r.Unit))
}

// Project is a project with its folder, tags, dates and review schedule.
type Project struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Note        string      `json:"note,omitempty"`
	Status      string      `json:"status"`
	Flagged     bool        `json:"flagged"`
	Type        ProjectType `json:"type"`
	Available   bool        `json:"available"`
	Blocked     bool        `json:"blocked"`
	Folder      *Ref        `json:"folder,omitempty"`
	Tags        []Ref       `json:"tags"`
	Defer       string      `json:"defer,omitempty"`
	Due         string      `json:"due,omitempty"`
	Planned     string      `json:"planned,omitempty"`
	CompletedAt string      `json:"completedAt,omitempty"`

	EstimatedMinutes    *int        `json:"estimatedMinutes,omitempty"`
	Repetition          *Repetition `json:"repetition,omitempty"`
	CompletedByChildren bool        `json:"completedByChildren"`

	ReviewInterval *ReviewInterval `json:"reviewInterval,omitempty"`
	NextReview     string          `json:"nextReviewDate,omitempty"`
	LastReview     string          `json:"lastReviewDate,omitempty"`
}

// Tag is a tag with its open-task count.
type Tag struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	RemainingTasks int    `json:"remainingTasks"`
	Parent         *Ref   `json:"parent,omitempty"`
}

// Folder is a project folder.
type Folder struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Parent *Ref   `json:"parent,omitempty"`
}

// TaskFilter holds list_tasks filters; nil/zero means "no filter".
// Limit nil means all tasks; the MCP schema default (server withLimitDefault) is 50.
// Nothing hides completed or dropped tasks unless a filter asks for it, so the
// completed_* bounds and dropped need no switch to be found.
type TaskFilter struct {
	Inbox     *bool  `json:"inbox,omitempty" jsonschema:"only inbox tasks (true) or only non-inbox tasks (false)"`
	Project   string `json:"project,omitempty" jsonschema:"project id or exact name"`
	Tag       string `json:"tag,omitempty" jsonschema:"tag id or exact name"`
	Available *bool  `json:"available,omitempty" jsonschema:"true: not blocked, deferred, completed or dropped"`
	Flagged   *bool  `json:"flagged,omitempty"`
	Completed *bool  `json:"completed,omitempty" jsonschema:"only completed tasks (true) or only not-completed tasks (false)"`
	Untagged  *bool  `json:"untagged,omitempty" jsonschema:"only tasks without tags (true) or only tagged tasks (false)"`
	Repeating *bool  `json:"repeating,omitempty" jsonschema:"only tasks with a repetition rule (true) or only non-repeating tasks (false)"`
	Dropped   *bool  `json:"dropped,omitempty" jsonschema:"only dropped tasks (true) or only not-dropped tasks (false)"`

	DueBefore       string `json:"due_before,omitempty" jsonschema:"due on or before; a date-only value covers its whole day. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	DueAfter        string `json:"due_after,omitempty" jsonschema:"due on or after; a date-only value starts at 00:00. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	DeferBefore     string `json:"defer_before,omitempty" jsonschema:"defer date on or before; a date-only value covers its whole day. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	DeferAfter      string `json:"defer_after,omitempty" jsonschema:"defer date on or after; a date-only value starts at 00:00. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	PlannedBefore   string `json:"planned_before,omitempty" jsonschema:"planned date on or before; a date-only value covers its whole day. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	PlannedAfter    string `json:"planned_after,omitempty" jsonschema:"planned date on or after; a date-only value starts at 00:00. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	CompletedBefore string `json:"completed_before,omitempty" jsonschema:"completed on or before; a date-only value covers its whole day. Matches completed tasks only. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	CompletedAfter  string `json:"completed_after,omitempty" jsonschema:"completed on or after; a date-only value starts at 00:00. Matches completed tasks only. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	ModifiedBefore  string `json:"modified_before,omitempty" jsonschema:"modified on or before; a date-only value covers its whole day. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	ModifiedAfter   string `json:"modified_after,omitempty" jsonschema:"modified on or after; a date-only value starts at 00:00. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	AddedBefore     string `json:"added_before,omitempty" jsonschema:"added on or before; a date-only value covers its whole day. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
	AddedAfter      string `json:"added_after,omitempty" jsonschema:"added on or after; a date-only value starts at 00:00. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`

	Search string `json:"search,omitempty" jsonschema:"case-insensitive substring over name and note"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"max results (default 50); null returns all"`
}

// ProjectFilter holds list_projects filters.
type ProjectFilter struct {
	Status Status `json:"status,omitempty" jsonschema:"Active, OnHold, Done or Dropped"`
	Folder string `json:"folder,omitempty" jsonschema:"folder id or exact name; includes subfolders"`
	Search string `json:"search,omitempty" jsonschema:"case-insensitive substring over name and note"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"max results (default 50); null returns all"`

	ReviewDueBefore string `json:"review_due_before,omitempty" jsonschema:"next review on or before; a date-only value covers its whole day. YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS (local time), or RFC 3339 with offset"`
}

// filterStatuses are the project statuses list_projects filters by: every one a
// project can be written with, plus Dropped.
var filterStatuses = append(slices.Clone(addStatuses[kindProject]), statusDropped)

// resolveBound parses one range bound sent as s and returns it as the date
// whose text is the full timestamp (see date.bound). An empty bound is absent
// (zero date). It changes nothing; callers store the result.
func resolveBound(field, s string, end bool) (date, error) {
	d, err := parseDate(field, s)
	return d.bound(end), err
}

// resolveRange resolves the _after/_before pair of one date field (either may
// be nil), rewrites both to full timestamps and rejects an _after later than
// its _before. On error neither is rewritten.
func resolveRange(field string, after, before *string) error {
	lo, errLo := resolveBound(field+"_after", text(after), false)
	hi, errHi := resolveBound(field+"_before", text(before), true)
	if err := errors.Join(errLo, errHi); err != nil {
		return err
	}
	if !lo.IsZero() && !hi.IsZero() && lo.t.After(hi.t) {
		return fmt.Errorf("%s_after: %s is later than %s_before %s", field, text(after), field, text(before))
	}
	if after != nil {
		*after = lo.text
	}
	if before != nil {
		*before = hi.text
	}
	return nil
}

func checkLimit(l *int) error {
	if l != nil && *l < 0 {
		return fmt.Errorf("limit: must be >= 0 or null")
	}
	return nil
}

// resolve validates f and rewrites its date bounds to full timestamps (see
// resolveBound). It rejects contradictions: the completed_* bounds match
// completed tasks only, completed and dropped tasks are disjoint, and
// available excludes both.
func (f *TaskFilter) resolve() error {
	errs := []error{checkLimit(f.Limit)}
	for _, r := range []struct {
		field         string
		after, before *string
	}{
		{"due", &f.DueAfter, &f.DueBefore},
		{"defer", &f.DeferAfter, &f.DeferBefore},
		{"planned", &f.PlannedAfter, &f.PlannedBefore},
		{"completed", &f.CompletedAfter, &f.CompletedBefore},
		{"modified", &f.ModifiedAfter, &f.ModifiedBefore},
		{"added", &f.AddedAfter, &f.AddedBefore},
	} {
		errs = append(errs, resolveRange(r.field, r.after, r.before))
	}
	is := func(b *bool) bool { return b != nil && *b }
	completedBound := f.CompletedAfter != "" || f.CompletedBefore != ""
	if is(f.Inbox) && f.Project != "" {
		errs = append(errs, errors.New("inbox: cannot be combined with project (inbox tasks belong to no project)"))
	}
	if f.Completed != nil && !*f.Completed && completedBound {
		errs = append(errs, errors.New("completed: false contradicts completed_after/completed_before, which match completed tasks"))
	}
	if (is(f.Completed) || completedBound) && is(f.Dropped) {
		errs = append(errs, errors.New("dropped: true contradicts completed filters (a task is not both completed and dropped)"))
	}
	if is(f.Available) && (is(f.Completed) || completedBound || is(f.Dropped)) {
		errs = append(errs, errors.New("available: true contradicts completed or dropped filters (available excludes completed and dropped tasks)"))
	}
	return errors.Join(errs...)
}

// TruncatedHint is what a list result says when its limit cut it off.
const TruncatedHint = "Raise limit or set limit: null, or narrow the filters."

// probe raises a limit by one, so the script returns one row more than the
// caller asked for when the limit cut the result; nil (all) stays nil.
func probe(limit *int) *int {
	if limit == nil {
		return nil
	}
	n := *limit + 1
	return &n
}

// cut trims rows fetched with probe(limit) back to limit and reports whether
// the limit hid at least one row.
func cut[T any](rows []T, limit *int) ([]T, bool) {
	if limit == nil || len(rows) <= *limit {
		return rows, false
	}
	return rows[:*limit], true
}

// ListTasks returns tasks matching f (AND-combined), and whether f.Limit cut the result.
func (b *Bridge) ListTasks(ctx context.Context, f TaskFilter) ([]Task, bool, error) {
	if err := f.resolve(); err != nil {
		return nil, false, InvalidArgument(err)
	}
	limit := f.Limit
	f.Limit = probe(limit)
	var out []Task
	if err := b.call(ctx, scriptTasks, f, &out); err != nil {
		return nil, false, err
	}
	out, truncated := cut(out, limit)
	return out, truncated, nil
}

// GetTask returns one task or a not_found Fault.
func (b *Bridge) GetTask(ctx context.Context, id string) (Task, error) {
	return getOne[Task](ctx, b, scriptTasks, "task", id)
}

// ListProjects returns projects matching f, and whether f.Limit cut the result.
func (b *Bridge) ListProjects(ctx context.Context, f ProjectFilter) ([]Project, bool, error) {
	if f.Status != "" && !slices.Contains(filterStatuses, f.Status) {
		return nil, false, InvalidArgument(fmt.Errorf("status: %q must be one of %v", f.Status, filterStatuses))
	}
	due, errDue := resolveBound("review_due_before", f.ReviewDueBefore, true)
	if err := errors.Join(errDue, checkLimit(f.Limit)); err != nil {
		return nil, false, InvalidArgument(err)
	}
	f.ReviewDueBefore = due.text
	limit := f.Limit
	f.Limit = probe(limit)
	var out []Project
	if err := b.call(ctx, scriptProjects, f, &out); err != nil {
		return nil, false, err
	}
	out, truncated := cut(out, limit)
	return out, truncated, nil
}

// GetProject returns one project or a not_found Fault.
func (b *Bridge) GetProject(ctx context.Context, id string) (Project, error) {
	return getOne[Project](ctx, b, scriptProjects, "project", id)
}

// ListTags returns all tags.
func (b *Bridge) ListTags(ctx context.Context) ([]Tag, error) {
	var out []Tag
	if err := b.call(ctx, scriptTags, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetTag returns one tag or a not_found Fault.
func (b *Bridge) GetTag(ctx context.Context, id string) (Tag, error) {
	return getOne[Tag](ctx, b, scriptTags, "tag", id)
}

// ListFolders returns all folders.
func (b *Bridge) ListFolders(ctx context.Context) ([]Folder, error) {
	var out []Folder
	if err := b.call(ctx, scriptFolders, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetFolder returns one folder or a not_found Fault.
func (b *Bridge) GetFolder(ctx context.Context, id string) (Folder, error) {
	return getOne[Folder](ctx, b, scriptFolders, "folder", id)
}

// getOne runs a read script with {id} and unwraps its 0-or-1 element result.
func getOne[T any](ctx context.Context, b *Bridge, s script, kind, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, InvalidArgument(fmt.Errorf("%s id is required", kind))
	}
	var out []T
	if err := b.call(ctx, s, map[string]string{"id": id}, &out); err != nil {
		return zero, err
	}
	if len(out) == 0 {
		return zero, faultf(CodeNotFound, kind, "%s %q: not found", kind, id)
	}
	return out[0], nil
}

// Perspective is a built-in (nil ID) or custom OmniFocus perspective.
type Perspective struct {
	ID      *string `json:"id"`
	Name    string  `json:"name"`
	Builtin bool    `json:"builtin"`
}

// Perspectives lists built-in and custom perspectives.
func (b *Bridge) Perspectives(ctx context.Context) ([]Perspective, error) {
	var out []Perspective
	if err := b.call(ctx, scriptListPerspectives, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
