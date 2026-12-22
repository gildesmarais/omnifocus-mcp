// Hand-written declarations for the slice of the OmniFocus Omni Automation API
// that internal/omni/js/*.js use. Not generated and not vendored: Omni Group's
// published omnifocus.d.ts (OmniFocus 3.11.7) types every collection as an
// Array and declares no script globals, so it cannot catch the mistakes this
// check exists for. See types/README.md for sources and how to extend this file.
//
// Only declare what a script reads or calls. A member that is declared but
// unused is unverified surface; a member that is used but missing fails the
// check, which is the prompt to verify it against the live app and add it.

/**
 * What OmniFocus calls TaskArray, ProjectArray, TagArray, FolderArray and
 * SectionArray. Verified live (OmniFocus 4.10.2): these are NOT JavaScript
 * Arrays (Array.isArray is false). They are iterable, have length and index
 * access, and their map/filter return real Arrays. Anything else Array has
 * (flatMap, concat, slice, spread into an Array literal) must not be assumed,
 * so it is deliberately absent here.
 */
interface OmniCollection<T> extends Iterable<T> {
  readonly length: number;
  readonly [index: number]: T;
  map<U>(fn: (item: T, index: number) => U): U[];
  filter(fn: (item: T, index: number) => boolean): T[];
  some(fn: (item: T, index: number) => boolean): boolean;
  forEach(fn: (item: T, index: number) => void): void;
}

type TaskArray = OmniCollection<Task>;
type ProjectArray = OmniCollection<Project>;
type TagArray = OmniCollection<Tag>;
type FolderArray = OmniCollection<Folder>;
type SectionArray = OmniCollection<Project | Folder>;

/** An insertion point (`ending`, `before`, `after` of an object or collection). Opaque. */
declare class Position {
  private constructor();
}

interface Identifier {
  readonly primaryKey: string;
}

/** Anything with an identity and a parent: what inside() walks. */
interface TreeNode {
  readonly id: Identifier;
  readonly parent: TreeNode | null;
}

/** Fields shared by every object a script looks up. */
interface OmniObject {
  readonly id: Identifier;
  name: string;
}

/**
 * An OmniFocus enumeration value; scripts only print it and compare its name
 * (statusName). Deliberately one shared shape: AnyKind below intersects the
 * four object kinds, which only works while their enumerations do not clash.
 */
interface EnumValue {}

// Task

declare class Task implements OmniObject {
  constructor(name: string, position: Position);
  static byIdentifier(id: string): Task | null;
  readonly id: Identifier;
  name: string;
  note: string;
  flagged: boolean;
  readonly completed: boolean;
  readonly inInbox: boolean;
  readonly taskStatus: Task.Status;
  active: boolean;
  tags: TagArray;
  readonly containingProject: Project | null;
  readonly parent: Task | null;
  readonly hasChildren: boolean;
  readonly flattenedChildren: TaskArray;
  sequential: boolean;
  completedByChildren: boolean;
  readonly added: Date | null;
  readonly modified: Date | null;
  readonly dropDate: Date | null;
  readonly completionDate: Date | null;
  deferDate: Date | null;
  dueDate: Date | null;
  plannedDate: Date | null;
  estimatedMinutes: number | null;
  repetitionRule: Task.RepetitionRule | null;
  readonly before: Position;
  readonly after: Position;
  readonly ending: Position;
  addTag(tag: Tag): void;
  removeTag(tag: Tag): void;
  markComplete(): void;
  markIncomplete(): void;
  drop(allOccurrences: boolean): void;
}

declare namespace Task {
  /** Printed as "[object Task.Status: Name]"; compare through statusName(). */
  type Status = EnumValue;
  const Status: {};
  type ScheduleType = EnumValue;
  type AnchorKey = EnumValue;
  // Looked up by a name that Go has already validated, so the index is dynamic.
  const RepetitionScheduleType: { readonly [name: string]: ScheduleType | undefined };
  const AnchorDateKey: { readonly [name: string]: AnchorKey | undefined };
  class RepetitionRule {
    constructor(ruleString: string, method: null, scheduleType: ScheduleType, anchorDateKey: AnchorKey, catchUpAutomatically: boolean);
    readonly ruleString: string;
    readonly scheduleType: ScheduleType;
    readonly anchorDateKey: AnchorKey;
    readonly catchUpAutomatically: boolean;
  }
}

// Project

declare class Project implements OmniObject {
  constructor(name: string, position: Position);
  static byIdentifier(id: string): Project | null;
  readonly id: Identifier;
  name: string;
  note: string;
  flagged: boolean;
  status: Project.Status;
  readonly taskStatus: Task.Status;
  /** The project's root task; Task.byIdentifier(projectId) returns this. */
  readonly task: Task;
  tags: TagArray;
  readonly parentFolder: Folder | null;
  readonly parent: Folder | null;
  readonly flattenedTasks: TaskArray;
  sequential: boolean;
  containsSingletonActions: boolean;
  completedByChildren: boolean;
  /** Declared non-null as in Omni Group's definitions; projects.js still tolerates null. */
  reviewInterval: Project.ReviewInterval;
  nextReviewDate: Date | null;
  lastReviewDate: Date | null;
  deferDate: Date | null;
  dueDate: Date | null;
  plannedDate: Date | null;
  readonly completionDate: Date | null;
  estimatedMinutes: number | null;
  repetitionRule: Task.RepetitionRule | null;
  readonly before: Position;
  readonly after: Position;
  readonly ending: Position;
  addTag(tag: Tag): void;
  removeTag(tag: Tag): void;
}

declare namespace Project {
  type Status = EnumValue;
  const Status: { readonly Dropped: Status };
  class ReviewInterval {
    steps: number;
    unit: string;
  }
}

// Tag

declare class Tag implements OmniObject {
  constructor(name: string, position: Position);
  static byIdentifier(id: string): Tag | null;
  readonly id: Identifier;
  name: string;
  status: Tag.Status;
  readonly parent: Tag | null;
  readonly children: TagArray;
  readonly remainingTasks: TaskArray;
  readonly before: Position;
  readonly after: Position;
  readonly ending: Position;
}

declare namespace Tag {
  type Status = EnumValue;
  const Status: { readonly Dropped: Status };
}

// Folder

declare class Folder implements OmniObject {
  constructor(name: string, position: Position);
  static byIdentifier(id: string): Folder | null;
  readonly id: Identifier;
  name: string;
  status: Folder.Status;
  readonly parent: Folder | null;
  readonly sections: SectionArray;
  readonly before: Position;
  readonly after: Position;
  readonly ending: Position;
}

declare namespace Folder {
  type Status = EnumValue;
  const Status: { readonly Dropped: Status };
}

// Perspectives

declare namespace Perspective {
  namespace BuiltIn {
    const all: OmniCollection<{ readonly name: string }>;
  }
  namespace Custom {
    const all: OmniCollection<{ readonly name: string; readonly identifier: string }>;
  }
}

// Script globals (the document and its roots)

declare const flattenedTasks: TaskArray;
declare const flattenedProjects: ProjectArray;
declare const flattenedTags: TagArray;
declare const flattenedFolders: FolderArray;
/** The inbox, tags and library roots only serve as insertion points here. */
declare const inbox: { readonly ending: Position };
declare const tags: { readonly ending: Position };
declare const library: { readonly ending: Position };

declare function moveTasks(tasks: Task[], position: Position): void;
declare function moveTags(tags: Tag[], position: Position): void;
declare function moveSections(sections: Array<Project | Folder>, position: Position): void;
declare function deleteObject(object: Task | Project | Tag | Folder): void;

/**
 * The JSON argument Go passes to a script (see Bridge.call). Go validates the
 * shape before the call and owns it, so the keys are not modelled here.
 */
interface ScriptArgs {
  // Intentionally any: the shapes live in internal/server and internal/omni (Go).
  [key: string]: any;
  /** Batch tools (add, edit, drop, delete) send their items here. */
  items: ScriptArgs[];
}

/** A project, tag or folder. */
type Structure = Project | Tag | Folder;

/**
 * An object whose kind (task, project, tag or folder) is chosen by args.kind at
 * run time: find(kind, id) in prelude.js. Every member of every kind is visible,
 * so a misspelt member or a wrong collection type fails, but a member that
 * belongs to another kind is not caught; the script's kind branches own that.
 */
type AnyKind = Task & Project & Tag & Folder;

/** A result object a script builds for Go to decode (Go owns the shapes). */
interface Output {
  // Intentionally any: Go's read.go and write_structure.go own the result shapes.
  [key: string]: any;
}

/** What byKind (prelude.js) maps a kind name to: the class a kind's lookups and enumerations live on. */
interface KindClass {
  byIdentifier(id: string): Task | Project | Tag | Folder | null;
  /** Looked up by a name Go has validated, so the index is dynamic. */
  readonly Status: { readonly [name: string]: Task.Status | Project.Status | Tag.Status | Folder.Status };
}
