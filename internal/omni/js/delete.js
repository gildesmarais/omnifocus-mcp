(/** @param {ScriptArgs} args */ function (args) {
  // args.items: {kind, id}. Irreversible. Tasks and projects only without remaining
  // (incomplete) tasks, else drop them; tags and folders only when already dropped and empty.
  return eachItem(args.items, p => {
    const o = find(p.kind, p.id);
    if (p.kind === "project" || p.kind === "task") {
      const n = remaining(p.kind === "project" ? o.flattenedTasks : o.flattenedChildren).length;
      if (n > 0) fail("refused", p.kind + " still has " + n + " remaining " + (p.kind === "project" ? "task" : "subtask") + "(s)", p.kind, "Drop it instead, or complete or drop the remaining ones first.");
    }
    if (p.kind === "tag" || p.kind === "folder") {
      if (statusName(o.status) !== "Dropped") fail("refused", p.kind + " is not dropped", p.kind, "Drop it first, then delete it.");
      const kids = p.kind === "tag" ? o.children.length + o.remainingTasks.length : o.sections.length;
      if (kids > 0) fail("refused", p.kind + " is not empty (" + kids + " child object(s))", p.kind, "Delete or move its children first.");
    }
    deleteObject(o);
    return { id: p.id, kind: p.kind, ok: true };
  });
})
