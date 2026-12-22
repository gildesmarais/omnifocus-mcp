// @ts-nocheck (the fake builds partial objects and assigns globals; types/conformance.js checks its collections against types/omnifocus.d.ts instead)
// A fake Omni Automation world for the jsharness tests: just enough of the
// OmniFocus object model for the embedded scripts to run in a plain JS engine.
//
// Fidelity rules, verified against the live app:
//  - Omni collections (flattenedTasks, p.flattenedTasks, t.tags, tag.remainingTasks...)
//    are iterable with length, index access and map/filter/some/forEach, but are
//    NOT Arrays (Array.isArray is false); map and filter return real Arrays.
//    Methods they lack here throw, so a script cannot lean on an Array-only method unnoticed.
//  - Every property read on a task bumps __reads[name], so tests can assert that
//    a filter does not touch an expensive property it does not need.
var __reads = {}, __deleted = [];

function __collection(items) {
  const c = {
    get length() { return items.length; },
    map: f => items.map(f),
    filter: f => items.filter(f),
    some: f => items.some(f),
    forEach: f => { items.forEach(f); },
    [Symbol.iterator]: () => items[Symbol.iterator]()
  };
  Object.assign(c, items); // index access, as live Omni collections have
  return c;
}

const __date = s => (s ? new Date(s) : null);
const __enum = (type, name) => ({ toString: () => "[object " + type + ": " + name + "]" });

// spec: {tasks: [{id, name, note, flagged, completed, status, inbox, project, tags: [tagId], due, completedAt}],
//        projects: [{id, name}], tags: [{id, name}]}
function build(spec) {
  const tagObjs = (spec.tags || []).map(g => ({ id: { primaryKey: g.id }, name: g.name, status: __enum("Tag.Status", g.status || "Active"), parent: null }));
  const projObjs = (spec.projects || []).map(p => ({ id: { primaryKey: p.id }, name: p.name, status: __enum("Project.Status", p.status || "Active") }));
  // A project's id also resolves through Task.byIdentifier, to its root task (containingProject.task === it).
  const roots = projObjs.map(p => { const r = { id: p.id, name: p.name, containingProject: p }; p.task = r; return r; });
  const byId = (xs, id) => xs.find(x => x.id.primaryKey === id) || null;
  const taskObjs = (spec.tasks || []).map(s => {
    const vals = {
      id: { primaryKey: s.id }, name: s.name, note: s.note || "", flagged: !!s.flagged, completed: !!s.completed,
      taskStatus: __enum("Task.Status", s.status || "Available"), inInbox: !!s.inbox,
      tags: __collection((s.tags || []).map(id => byId(tagObjs, id))),
      containingProject: s.project ? byId(projObjs, s.project) : null, parent: null,
      hasChildren: false, sequential: false, completedByChildren: false,
      added: __date(s.added || "2026-01-01T00:00:00"), modified: __date(s.modified || "2026-01-01T00:00:00"),
      dropDate: null, deferDate: null, dueDate: __date(s.due), plannedDate: null, completionDate: __date(s.completedAt),
      estimatedMinutes: null, repetitionRule: null, flattenedChildren: __collection([])
    };
    const t = {};
    for (const k of Object.keys(vals)) Object.defineProperty(t, k, { get() { __reads[k] = (__reads[k] || 0) + 1; return vals[k]; } });
    return t;
  });
  const alive = t => { const s = String(t.taskStatus); return !/: (Completed|Dropped)\]/.test(s); };
  const tasksOf = p => taskObjs.filter(t => t.containingProject === p);
  projObjs.forEach(p => {
    Object.defineProperty(p, "flattenedTasks", { get: () => __collection(tasksOf(p)) });
  });
  tagObjs.forEach(g => {
    g.children = __collection([]);
    Object.defineProperty(g, "remainingTasks", { get: () => __collection(taskObjs.filter(t => [...t.tags].includes(g) && alive(t))) });
  });
  const lookup = xs => ({ byIdentifier: id => byId(xs, id) });
  globalThis.flattenedTasks = __collection(taskObjs);
  globalThis.flattenedProjects = __collection(projObjs);
  globalThis.flattenedTags = __collection(tagObjs);
  globalThis.Task = { byIdentifier: id => byId(taskObjs, id) || byId(roots, id) };
  globalThis.Project = Object.assign(lookup(projObjs), { Status: { Dropped: __enum("Project.Status", "Dropped") } });
  globalThis.Tag = Object.assign(lookup(tagObjs), { Status: { Dropped: __enum("Tag.Status", "Dropped") } });
  globalThis.Folder = lookup([]);
  globalThis.deleteObject = o => { __deleted.push(o.id.primaryKey); };
}
