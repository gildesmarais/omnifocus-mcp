# Tool semantics

Hand-written companion to the generated [tool reference](tools.md). The reference owns names, descriptions and field schemas (it is generated from the Go types, so it cannot drift). This file holds only the behaviour a schema cannot express. Where the two disagree, the reference wins and this file is stale: fix it.

## Conventions

- Ids are OmniFocus `primaryKey` strings. A project id is not a task id: `get_task`, `edit_tasks`, `add_tasks` parents and `drop`/`delete` with kind `task` reject it as `invalid_argument` ("is a project", hint: use kind project).
- Dates are ISO 8601 strings: `2026-11-18`, `2026-11-18T08:00:00`, or with an offset (`2026-11-18T08:00:00Z`, `...+01:00`). No offset means local time. A date-only value means 00:00 local time when written; as a filter bound it covers its whole day. Returned dates are local time without an offset.
- In patches, an omitted field means unchanged and an explicit `null` clears (dates, note, `estimatedMinutes`, `repetition`).
- `null` on a field that cannot be cleared is rejected by the schema and fails the whole call before any script runs; only clearable fields accept `null` per item. The same holds for any value outside a field's schema: a repetition `scheduleType` or `anchor`, review `unit` or project `type` not in the listed names, a negative `estimatedMinutes`, `steps` below 1. `limit: null` (all) is the one `null` the list tools accept.
- Invalid input is rejected before any script runs.
- Batch tools apply items in order and return one result per item (`ok` or `error`). One failing item never aborts the batch.
- Every failure, a whole call (`isError` result) or one batch item (`error`), is one object `{code, message, hint}`, as JSON in the text content of an `isError` result (which has no `structuredContent`, so it never has to fit the tool's output schema). Branch on `code`, read `message`, do what `hint` says.

  | code | meaning | typical hint |
  | --- | --- | --- |
  | `not_found` | an id, project, tag or folder does not exist | `list_projects` (or `list_tasks`, `list_tags`, `list_folders`) to find the id |
  | `ambiguous` | a name matches several tags | pass the tag id |
  | `invalid_argument` | the input is rejected: schema, contradictory filters, a bad value, a project id used as a task | fix the argument named in the message |
  | `refused` | a guard stopped it: a tag with remaining tasks cannot be dropped; `delete` of a non-empty or not-dropped object | drop it instead, or what the guard names |
  | `timeout` | a read ran past its limit, or the call waited too long for an earlier call | narrow the filters or set a limit; retry later |
  | `cancelled` | the caller cancelled a read or its wait | call again if still needed |
  | `partial` | a write died (timeout or cancel, named in the message) after osascript started and may have half-applied; a write that never started is `timeout` or `cancelled` | list the affected objects before retrying |
  | `unavailable` | OmniFocus is not running, or Automation is not allowed | tell the user: open OmniFocus / allow Automation |
  | `internal` | anything else, including an error OmniFocus raised that has no code | retry once, then report the message |
- Getters are per type (`get_task`, `get_project`, `get_tag`, `get_folder`) rather than one `get`, so each has a precise output schema instead of a union.

## Reading

### list_tasks

- Filters combine with AND. `list_tasks` hides nothing by default: completed and dropped tasks are returned too, so the `completed_*` bounds and `dropped: true` find them without any extra switch.
- `inbox` includes nested inbox tasks and cannot be combined with `project`.
- `project` and `tag` take an id or name. An id or name that matches no project or tag is a `not_found` failure (`project not found: ...` / `tag not found: ...`); a known one with no matching tasks returns an empty list.
- `available` means not blocked, deferred, completed or dropped. `untagged` means no tags, `repeating` means a repetition rule. `untagged`, `repeating` and `dropped` take bools: `true` returns only those, `false` excludes them.
- Range filters each take one date: `due_*`, `defer_*`, `planned_*`, `completed_*` (the completion date), `modified_*`, `added_*`. `_before` means on or before and `_after` on or after. A date-only value covers its whole local day: as a `_before` bound it ends at 23:59:59 that day, as an `_after` bound it starts at 00:00:00. A task without that date never matches a bound on it. `review_due_before` on `list_projects` follows the same rule.
- `search` is a substring match over name and note. `limit` defaults to 50; `null` means all. When the limit cut the result off, the output adds `truncated: true` and a `hint` (raise `limit` or set `limit: null`, or narrow the filters); a complete result has neither key. The same holds for `list_projects`. An empty result is a plain `[]`.
- Contradictory filters are rejected before any script runs: an `_after` later than its `_before`, `completed: false` with a `completed_*` bound, `dropped: true` with `completed: true` or a `completed_*` bound, and `available: true` with `completed: true`, a `completed_*` bound or `dropped: true`.

### Task records

Returned by `list_tasks`, `get_task`, and the write results:

- Always present: id, name, note, flagged, project, parent, tags, defer/due/planned dates, completed and status, `hasChildren`, `sequential` (subtasks run in order), `completedByChildren` (completes with its last subtask), `added` and `modified`.
- When set: `completedAt`, `dropDate`, `estimatedMinutes`, `repetition`.
- `repetition` is `{rule, scheduleType, anchor, catchUp}`: an RRULE string; `Regularly` (fixed schedule) or `FromCompletion` (the next occurrence counts from completion); the date the rule moves (`DeferDate`, `DueDate` or `PlannedDate`); and whether missed occurrences are skipped.

### list_projects and project records

- `status` filter is `Active`, `OnHold`, `Done` or `Dropped`; further filters are `folder`, `search`, `review_due_before` and `limit`. `review_due_before` selects projects whose `nextReviewDate` is on or before it, a date-only value covering its whole day.
- Combine `review_due_before` with `status: Active` to get the review queue, since completed and dropped projects keep their review dates.
- A project (also from `get_project`) has id, name, note, status, flagged, tags, defer/due/planned dates, `available`, `blocked` and folder, plus:
  - `type`, always present: `Parallel`, `Sequential` (tasks run in order) or `SingleActions` (a list of unrelated actions). OmniFocus can hold both the sequential and the single-actions flag at once; `SingleActions` wins on read.
  - `completedByChildren` (completes with its last task), always present.
  - `estimatedMinutes` and `repetition` (same shape as on tasks), when set.
  - `reviewInterval` (`{steps, unit}`), `nextReviewDate` and `lastReviewDate`, when set. The review unit is `days`, `weeks`, `months` or `years`; `hours` can appear on read.

### Other reads

- `list_tags` includes status and `remainingTasks`; `list_folders` includes parent and status.
- `list_perspectives` returns `{perspectives: [{id|null, name, builtin}]}`.
- `get_task`, `get_project`, `get_tag`, `get_folder` take `{id}` and fail with `not_found` if there is none.

## Task writes

- `add_tasks` returns `{results: [{id, ok, error?, task?}]}`, one per task in order, with the created task records. A task goes to the inbox unless `project` or `parent` is given. Tags are given by id or by a name that matches exactly one tag.
- `estimatedMinutes` is an integer of at least 0. `repetition` is the object returned on read with all four fields required; a rule anchored on a date the task lacks is accepted.
- `edit_tasks` returns `{results: [{id, ok, error?, task?}]}` in input order, with the updated task records.
  - `complete` and `uncomplete` are mutually exclusive, and `move` takes exactly one target (`project`, `inbox` or `parent`).
  - `restore: true` un-drops a dropped task (it becomes available again and loses its `dropDate`). It cannot be combined with `complete`.
  - `null` clears `note`, the three dates, `estimatedMinutes` and `repetition`. `name` cannot be empty, and a patch must change something.
  - An item that fails validation (bad date, empty name, negative estimate, incomplete repetition, contradictory move or restore, unknown or ambiguous tag) or fails in OmniFocus (unknown id) gets `ok: false` and leaves the others untouched.
  - Edits within one item are not atomic. If a later field throws, the earlier field changes stay applied and the item reports `ok: false`. Re-read the task before retrying.

## Structure writes (`add`, `edit`)

Each tool takes `{items: [...]}` and returns `{results: [{id, kind, ok, error?, name?, status?, parent?}]}` in input order. An invalid or refused item gets `ok: false` and leaves the others untouched.

- `add`: the parent is a folder for projects and folders, or a tag for tags; omit it to create at the root. `type`, `defer`, `due`, `planned`, `flagged`, `note`, `tags`, `estimatedMinutes`, `repetition` and `completedByChildren` are for projects only and are rejected on tags and folders; they take the same values as in `add_tasks`. `type` is `Parallel` (the default), `Sequential` or `SingleActions`. The `add` schema never allows `null`: adding has nothing to clear.
- `edit`:
  - `move` and `reorder` are mutually exclusive. A reorder adopts the sibling's parent. Moving an object into itself or a descendant is refused.
  - Project status: `Active`, `OnHold`, `Done`. Tag status: `Active`, `OnHold`; `Active` re-activates a dropped tag. Folder status: `Active` only; it restores a dropped folder, and its projects come back active. Any other folder status is refused. Folders can also be renamed, moved and reordered.
  - Project fields (rejected on tags and folders) follow `edit_tasks`: an omitted field is unchanged, and `null` clears `note`, the three dates, `estimatedMinutes` and `repetition`. `tags` takes `{add, remove}` by id or unambiguous name, and a tag cannot be in both lists. `type` always sets the project to exactly that type. A patch must change something.
  - Project review (rejected on tags and folders):
    - `reviewInterval: {steps, unit}` with `steps` an integer of at least 1 and `unit` one of `days`, `weeks`, `months`, `years`. It cannot be cleared. Changing it does not move `nextReviewDate`.
    - `nextReviewDate` (a date). OmniFocus truncates it to local midnight, so `2026-12-01T13:45:00` is stored as `2026-12-01T00:00:00`.
    - `reviewed: true` marks the project reviewed now. OmniFocus sets `lastReviewDate` to now and `nextReviewDate` to the last review plus the interval, at local midnight. It cannot be combined with `nextReviewDate`. With `reviewInterval` in the same item, the new interval applies.

## Destructive (`drop`, `delete`)

Items are `{kind: task|project|tag|folder, id}`, with the same result shape as structure writes. The safety checks run inside OmniFocus, because only it can count remaining tasks, and a refusal appears as that item's `error` with code `refused`.

- `drop` can be undone through this server for projects, tags and folders by editing their status back to `Active`, and for tasks with `edit_tasks` `restore: true`. Dropping a project drops its tasks, and dropping a folder drops its projects. A tag can be dropped only when neither it nor any descendant tag has remaining tasks.
- `delete` is irreversible.
  - Tags and folders are deleted only when already dropped and empty, so delete children first.
  - A project is deleted only when it has no remaining (incomplete) tasks. A dropped project can always be deleted.
  - A task is deleted only when it has no remaining subtasks. Otherwise, drop it instead.
