// A fake Omni Automation world for the goja harness (jsharness_test.go). It installs the globals the embedded scripts
// read, built from the JSON world in __spec. Two properties of the real objects matter and are kept:
// collections are iterable but not Arrays (their map/filter return real Arrays), and every property read is counted
// in __reads under "<Kind>.<prop>" so tests can assert what a script touches.
(function (g) {
  const spec = JSON.parse(g.__spec);
  g.__reads = {};
  g.__deleted = [];
  g.__drops = [];
  const count = (kind, prop) => { const k = kind + "." + prop; g.__reads[k] = (g.__reads[k] || 0) + 1; };

  class Coll {
    constructor(items) { this._items = items; }
    [Symbol.iterator]() { return this._items()[Symbol.iterator](); }
    map(fn) { return this._items().map(fn); }
    filter(fn) { return this._items().filter(fn); }
    some(fn) { return this._items().some(fn); }
    forEach(fn) { this._items().forEach(fn); }
    get length() { return this._items().length; }
  }
  const coll = items => new Coll(items);

  // An object whose properties are counted thunks; rw names the ones that also take a write.
  const observe = (kind, thunks, rw) => {
    const o = {};
    for (const k of Object.keys(thunks)) {
      Object.defineProperty(o, k, {
        enumerable: true,
        get() { count(kind, k); return thunks[k](); },
        set: rw && rw[k] ? v => { rw[k](v); } : undefined
      });
    }
    return o;
  };
  const status = (kind, name) => ({ name, toString: () => "[object " + kind + ".Status: " + name + "]" });
  const pk = id => ({ primaryKey: id });
  const date = s => (s ? new Date(s) : null);

  const projects = {}, tasks = {}, tags = {};
  const list = (map, ids) => ids.map(id => map[id]);

  (spec.projects || []).forEach(p => {
    let st = p.status || "Active";
    const o = observe("Project", {
      id: () => pk(p.id), name: () => p.name,
      status: () => status("Project", st),
      flattenedTasks: () => coll(() => (spec.tasks || []).filter(t => t.project === p.id).map(t => tasks[t.id]))
    }, { status: v => { st = v.name; } });
    // Task.byIdentifier(projectId) returns this root task, not a project.
    o.task = observe("Task", { id: () => pk(p.id), name: () => p.name, containingProject: () => o });
    projects[p.id] = o;
  });

  (spec.tags || []).forEach(s => {
    let st = s.status || "Active";
    tags[s.id] = observe("Tag", {
      id: () => pk(s.id), name: () => s.name,
      status: () => status("Tag", st),
      parent: () => (s.parent ? tags[s.parent] : null),
      children: () => coll(() => (spec.tags || []).filter(c => c.parent === s.id).map(c => tags[c.id])),
      remainingTasks: () => coll(() => (spec.tasks || []).filter(t => (t.tags || []).includes(s.id) && !t.completed && t.status !== "Dropped").map(t => tasks[t.id]))
    }, { status: v => { st = v.name; } });
  });

  (spec.tasks || []).forEach(s => {
    const status_ = () => status("Task", s.status || (s.completed ? "Completed" : "Available"));
    tasks[s.id] = observe("Task", {
      id: () => pk(s.id), name: () => s.name, note: () => s.note || "",
      taskStatus: status_,
      flagged: () => !!s.flagged, completed: () => !!s.completed, inInbox: () => !!s.inbox,
      containingProject: () => (s.project ? projects[s.project] : null),
      parent: () => (s.parent ? tasks[s.parent] : null),
      tags: () => coll(() => list(tags, s.tags || [])),
      hasChildren: () => (spec.tasks || []).some(c => c.parent === s.id),
      flattenedChildren: () => coll(() => (spec.tasks || []).filter(c => c.parent === s.id).map(c => tasks[c.id])),
      sequential: () => false, completedByChildren: () => false,
      estimatedMinutes: () => null, repetitionRule: () => (s.repeating ? { ruleString: "FREQ=DAILY", scheduleType: status("Task.RepetitionScheduleType", "Regularly"), anchorDateKey: status("Task.AnchorDateKey", "DueDate"), catchUpAutomatically: false } : null),
      dueDate: () => date(s.due), deferDate: () => date(s.defer), plannedDate: () => date(s.planned),
      completionDate: () => date(s.completedAt), dropDate: () => null,
      added: () => new Date(s.added || "2026-01-01T00:00:00"), modified: () => new Date(s.modified || "2026-01-01T00:00:00")
    });
    tasks[s.id].drop = flag => { g.__drops.push(s.id + ":" + flag); };
  });

  const all = map => coll(() => Object.keys(map).map(k => map[k]));
  g.flattenedTasks = all(tasks);
  g.flattenedProjects = all(projects);
  g.flattenedTags = all(tags);
  g.Task = { byIdentifier: id => tasks[id] || (projects[id] ? projects[id].task : null) };
  g.Project = { byIdentifier: id => projects[id] || null, Status: { Dropped: status("Project", "Dropped") } };
  g.Tag = { byIdentifier: id => tags[id] || null, Status: { Dropped: status("Tag", "Dropped") } };
  g.Folder = { byIdentifier: () => null, Status: { Dropped: status("Folder", "Dropped") } };
  g.deleteObject = o => { g.__deleted.push(o.id.primaryKey); };
})(this);
