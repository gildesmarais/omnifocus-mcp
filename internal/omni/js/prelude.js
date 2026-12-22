// Prepended by the bridge to every script. Shared helpers only; no side effects.
/** @param {number} n */
const pad = n => (n < 10 ? "0" : "") + n;
/** @param {Date | null | undefined} d @returns {string | null} Local time to the second, no zone. */
const iso = d => d ? d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()) + "T" + pad(d.getHours()) + ":" + pad(d.getMinutes()) + ":" + pad(d.getSeconds()) : null;
/** @param {OmniObject | null | undefined} o @returns {{ id: string, name: string } | null} */
const ref = o => o ? { id: o.id.primaryKey, name: o.name } : null;
/** @param {unknown} s An Omni enum value. @returns {string | undefined} */
const statusName = s => (/: (\w+)\]/.exec(String(s)) || [])[1];
/** @param {OmniObject} o @param {string} q */
const match = (o, q) => o.id.primaryKey === q || o.name === q;
/** @param {string | null | undefined} s @returns {Date | null} */
const parseDate = s => (s ? new Date(s.length === 10 ? s + "T00:00:00" : s) : null);
// Range filter on a date field, the one owner of how bounds match. Go has resolved args[k + "_after"] and args[k + "_before"] to full timestamps (resolveBound in read.go expands date-only values). Returns a test for a Date or null, or null when neither bound is set. Both bounds are inclusive and a missing date never matches. Dates are reported to the second, so a _before bound includes the whole second it names (a date's fraction would otherwise push it out of its own bound).
/** @param {ScriptArgs} args @param {string} k @returns {((d: Date | null | undefined) => boolean) | null} */
const dateBounds = (args, k) => {
  const a = args[k + "_after"], b = args[k + "_before"];
  const lo = a ? new Date(a) : null, hi = b ? new Date(new Date(b).getTime() + 1000) : null;
  return lo || hi ? d => !!d && (!lo || d >= lo) && (!hi || d < hi) : null;
};
/** @type {Set<string | undefined>} */
const OK = new Set(["Available", "DueSoon", "Next", "Overdue"]);
// Adds the defer/due/planned/completedAt keys that are set.
/** @param {Output} o @param {Task | Project} x */
const withDates = (o, x) => {
  const df = iso(x.deferDate), du = iso(x.dueDate), pl = iso(x.plannedDate), dn = iso(x.completionDate);
  if (df) o.defer = df;
  if (du) o.due = du;
  if (pl) o.planned = pl;
  if (dn) o.completedAt = dn;
  return o;
};
// A repetition rule as Repetition in read.go (enums print as "[object ...: Name]").
/** @param {Task.RepetitionRule} r */
const shapeRepetition = r => ({ rule: r.ruleString, scheduleType: statusName(r.scheduleType), anchor: statusName(r.anchorDateKey), catchUp: r.catchUpAutomatically });
// Adds estimatedMinutes and repetition when set.
/** @param {Output} o @param {Task | Project} x */
const withEstimateRepetition = (o, x) => {
  if (x.estimatedMinutes != null) o.estimatedMinutes = x.estimatedMinutes;
  const rr = x.repetitionRule; if (rr) o.repetition = shapeRepetition(rr);
  return o;
};
// A Repetition from Go as a rule. Go has validated the names against the allowed sets; the guard stops a name that drifts from OmniFocus's enums.
/** @param {ScriptArgs} r @returns {Task.RepetitionRule} */
const makeRule = r => {
  const st = Task.RepetitionScheduleType[r.scheduleType], an = Task.AnchorDateKey[r.anchor];
  if (!st || !an) fail("invalid_argument", "repetition: unknown scheduleType or anchor");
  return new Task.RepetitionRule(r.rule, null, st, an, r.catchUp);
};
// A task as the Task record in read.go.
/** @param {Task} t */
const shapeTask = t => {
  const st = statusName(t.taskStatus);
  /** @type {Output} */
  const o = {
    id: t.id.primaryKey, name: t.name, status: st, flagged: t.flagged,
    completed: t.completed, dropped: st === "Dropped", available: OK.has(st), blocked: st === "Blocked",
    inbox: t.inInbox, tags: t.tags.map(ref),
    hasChildren: t.hasChildren, sequential: t.sequential, completedByChildren: t.completedByChildren,
    added: iso(t.added), modified: iso(t.modified)
  };
  if (t.note) o.note = t.note;
  const p = ref(t.containingProject); if (p) o.project = p;
  const par = ref(t.parent); if (par) o.parent = par;
  const dd = iso(t.dropDate); if (dd) o.dropDate = dd;
  return withEstimateRepetition(withDates(o, t), t);
};
// A project's type from its two flags; OmniFocus allows both at once, and a single-actions list wins.
/** @param {Project} p */
const projectType = p => p.containsSingletonActions ? "SingleActions" : p.sequential ? "Sequential" : "Parallel";
// Writes both flags so the type reads back whatever they were.
/** @param {Project} p @param {string} type */
const setProjectType = (p, type) => { p.sequential = type === "Sequential"; p.containsSingletonActions = type === "SingleActions"; };
/** @param {object} p @param {string} k */
const has = (p, k) => Object.prototype.hasOwnProperty.call(p, k);
// The one way a script fails with a code: Go reads the thrown text as a Fault (fault.go). code is one of not_found, invalid_argument, refused; object names what was not found (task, project, tag, folder); hint is set only where the script knows the reason better than Go's default for the code.
/** @param {string} code @param {string} message @param {string} [object] @param {string} [hint] @returns {never} */
// A function declaration, so tsc narrows after a call that cannot return.
function fail(code, message, object, hint) { throw new Error(JSON.stringify({ code: code, message: message, object: object, hint: hint })); }
// A caught exception as a fault object: one thrown by fail(), else internal.
/** @param {unknown} e @returns {{ code: string, message: string }} */
const faultOf = e => {
  const m = String(e && /** @type {Error} */ (e).message || e);
  try { const f = JSON.parse(m); if (f && f.code) return f; } catch (_) { /* plain message */ }
  return { code: "internal", message: m };
};
// Throws not_found "<what> not found" for a missing lookup result, else returns it; what starts with the kind ("tag abc").
/** @template T @param {T | null | undefined} o @param {string} what @returns {T} */
const need = (o, what) => { if (!o) fail("not_found", what + " not found", what.split(" ")[0]); return o; };
/** @param {string[] | null | undefined} ids @returns {Tag[]} */
const tagsOf = ids => (ids || []).map(id => need(Tag.byIdentifier(id), "tag " + id));
// The one owner of applying an add or edit item's shared fields to a task or a project (OmniFocus names them alike on both).
// Validates what needs a lookup (tags, repetition rule) before any mutation, then returns the function applying the item to o.
// Absent keys are untouched and null clears, so add (keys only when set) and edit share it; tagsAdd/tagsRemove are tag ids.
// type is for projects, sequential for tasks; an item carries only its own kind's keys.
/** @param {ScriptArgs} p @param {string[] | null | undefined} tagsAdd @param {string[] | null | undefined} tagsRemove @returns {(o: Task | Project) => void} */
const fieldWriter = (p, tagsAdd, tagsRemove) => {
  const add = tagsOf(tagsAdd), rem = tagsOf(tagsRemove);
  const rule = has(p, "repetition") && p.repetition !== null ? makeRule(p.repetition) : null;
  /** @param {string} k @param {(d: Date | null) => void} set */
  const date = (k, set) => { if (has(p, k)) set(p[k] === null ? null : parseDate(p[k])); };
  return o => {
    if (p.type) setProjectType(/** @type {Project} */ (o), p.type);
    if (has(p, "note")) o.note = p.note === null ? "" : p.note;
    if (has(p, "flagged")) o.flagged = p.flagged;
    date("defer", d => { o.deferDate = d; });
    date("due", d => { o.dueDate = d; });
    date("planned", d => { o.plannedDate = d; });
    if (has(p, "estimatedMinutes")) o.estimatedMinutes = p.estimatedMinutes;
    if (has(p, "repetition")) o.repetitionRule = rule;
    if (has(p, "sequential")) o.sequential = p.sequential;
    if (has(p, "completedByChildren")) o.completedByChildren = p.completedByChildren;
    add.forEach(g => o.addTag(g));
    rem.forEach(g => o.removeTag(g));
  };
};
// Structure helpers (add/edit/drop/delete). byKind maps a kind to its class; tags nest under tags, the rest under library.
/** @type {{ [kind: string]: KindClass }} */
const byKind = { task: Task, project: Project, tag: Tag, folder: Folder };
// Task.byIdentifier(projectId) returns the project's root task; that is a project, not a task.
/** @param {Task} t */
const isProjectRoot = t => !!(t.containingProject && t.containingProject.task === t);
// Task lookup for every task or parent target; what labels the error ("task", "parent task").
/** @param {string} id @param {string} [what] @returns {Task} */
const findTask = (id, what) => {
  const t = Task.byIdentifier(id);
  if (!t) fail("not_found", (what || "task") + " not found", "task");
  if (isProjectRoot(t)) fail("invalid_argument", (what || "task") + " " + id + " is a project", "task", "Use kind project, or get_project.");
  return t;
};
// Typed as AnyKind (see omnifocus.d.ts): args.kind picks the kind at run time.
const find = /** @type {(kind: string, id: string) => AnyKind} */ ((kind, id) => {
  if (kind === "task") return findTask(id);
  const o = byKind[kind].byIdentifier(id); if (!o) fail("not_found", kind + " not found", kind); return o;
});
// True when x is o or a descendant of o (walks .parent).
/** @param {TreeNode} o @param {TreeNode | null} x */
const inside = (o, x) => { for (let c = x; c; c = c.parent) if (c.id.primaryKey === o.id.primaryKey) return true; return false; };
// Tasks neither completed nor dropped.
/** @param {OmniCollection<Task>} ts */
const remaining = ts => ts.filter(t => { const s = statusName(t.taskStatus); return s !== "Completed" && s !== "Dropped"; });
// A project, tag, folder or task as StructResult in write_structure.go.
/** @param {string} kind @param {AnyKind} o */
const shapeStruct = (kind, o) => {
  /** @type {Output} */
  const r = { id: o.id.primaryKey, kind: kind, ok: true, name: o.name };
  r.status = kind === "task" ? statusName(o.taskStatus) : statusName(o.status);
  const par = ref(kind === "project" ? o.parentFolder : o.parent);
  if (par) r.parent = par;
  return r;
};
// Runs fn per item; one result per item, failures never abort the batch.
/** @param {ScriptArgs[]} items @param {(item: ScriptArgs) => Output} fn */
const eachItem = (items, fn) => items.map(p => {
  try { return fn(p); } catch (e) { return { id: p.id, ok: false, error: faultOf(e) }; }
});
