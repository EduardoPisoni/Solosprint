// History entries in words, without React. Names (columns, sprints,
// parents) come from the data on screen, so a renamed column reads with
// its current name; things that no longer exist get a neutral phrase.
import type { Schemas } from "@/lib/api";
import { formatDay } from "@/lib/sprints/dates";

type Entry = Schemas["HistoryEntry"];
type Change = Schemas["FieldChange"];
type Project = Schemas["Project"];
type WorkItem = Schemas["WorkItem"];
type Sprint = Schemas["Sprint"];
type Column = Schemas["Column"];
type Field = Schemas["Field"];

export type HistoryContext = {
  project: Project;
  items: readonly WorkItem[];
  sprints: readonly Sprint[];
  /**
   * Names of items and sprints that are gone, by id, as the history itself
   * remembers them (see {@link knownNames}).
   */
  known?: ReadonlyMap<string, string>;
};

/**
 * Names the entries remember: snapshots of creates and deletes, and
 * renames. Entries come newest first, so the latest name wins.
 */
export function knownNames(entries: readonly Entry[]): Map<string, string> {
  const names = new Map<string, string>();
  const remember = (id: string, name: string) => {
    if (!names.has(id)) names.set(id, name);
  };
  for (const e of entries) {
    const snapshot = e.snapshot as { title?: string; name?: string; key?: string } | null;
    if (e.entity.kind === "item") {
      const rename = e.changes.find((c) => c.field === "title");
      const title = rename ? String(rename.to) : snapshot?.title;
      if (title) remember(e.entity.id, `${snapshot?.key ?? e.entity.key ?? "Item"} · ${title}`);
    } else if (e.entity.kind === "sprint") {
      const rename = e.changes.find((c) => c.field === "name");
      const name = rename ? String(rename.to) : snapshot?.name;
      if (name) remember(e.entity.id, name);
    }
  }
  return names;
}

/** Entries one request wrote, oldest (the one the user acted on) first. */
export type EntryGroup = { actionId: string; entries: Entry[] };

/**
 * Groups entries of one action. The API lists entries newest first, and
 * entries of one request are written together, so they are neighbours.
 * Groups keep that order; inside a group the first entry written comes
 * first.
 */
export function groupEntries(entries: readonly Entry[]): EntryGroup[] {
  const groups: EntryGroup[] = [];
  for (const entry of entries) {
    const last = groups.at(-1);
    if (last && last.actionId === entry.actionId) last.entries.unshift(entry);
    else groups.push({ actionId: entry.actionId, entries: [entry] });
  }
  return groups;
}

/** A group in words: what it was about, and what happened. */
export type Described = {
  /** What changed, such as "LIFE-3 · Book the dentist"; null in the history of that one entity. */
  subject: string | null;
  lines: string[];
};

/**
 * Describes a group. `entityId` is set in the history of one entity, where
 * naming it on every line would be noise.
 */
export function describeGroup(group: EntryGroup, ctx: HistoryContext, entityId?: string): Described {
  const [primary, ...rest] = group.entries;
  const subject = entityId === primary.entity.id ? null : subjectOf(primary, ctx);
  const lines = linesOf(primary, ctx);
  lines.push(...relatedLines(primary, rest, ctx));
  return { subject, lines };
}

function linesOf(entry: Entry, ctx: HistoryContext): string[] {
  if (entry.cause === "rule:parentFollowsChildren") return [parentRuleLine(entry, ctx)];
  const verb = entry.action.split(".")[1];
  if (verb === "created") return ["Created"];
  if (verb === "deleted") return ["Deleted"];
  const lines = changeLines(entry, ctx);
  return lines.length > 0 ? lines : ["Saved without changes"];
}

/** The other entries of an action: summed up where the action explains them. */
function relatedLines(primary: Entry, rest: readonly Entry[], ctx: HistoryContext): string[] {
  if (rest.length === 0) return [];
  if (primary.action === "item.deleted" && rest.every((e) => e.action === "item.deleted")) {
    return [`Also deleted ${listOf(rest.map((e) => itemName(e.entity.id, ctx, e)))}, below it`];
  }
  if (primary.action === "sprint.deleted" && rest.every((e) => e.action === "item.updated")) {
    const n = rest.length;
    return [`${n === 1 ? "1 item" : `${n} items`} went back to the backlog`];
  }
  return rest.map((e) => `${subjectOf(e, ctx)}: ${linesOf(e, ctx).join("; ")}`);
}

/**
 * A parent the parentFollowsChildren rule moved, and why. The reason
 * follows from where it went: to done, all its children are; out of done,
 * one is open again; otherwise one started. A removed column still says
 * whether it was done through completedAt.
 */
function parentRuleLine(entry: Entry, ctx: HistoryContext): string {
  const column = entry.changes.find((c) => c.field === "columnId");
  const completed = entry.changes.find((c) => c.field === "completedAt");
  const to = column ? columnName(column.to, ctx) : "another column";
  if (completed && isSet(completed.to)) return `Moved to ${to}, as all its children are done`;
  if (completed && isSet(completed.from)) return `Moved back to ${to}, as one of its children is open again`;
  return `Moved to ${to}, as one of its children started`;
}

const MAX_LISTED = 3;

/** "A", "A and B", "A, B and C", "A, B, C and 2 more". */
export function listOf(names: readonly string[]): string {
  if (names.length <= 1) return names[0] ?? "";
  if (names.length > MAX_LISTED) {
    return `${names.slice(0, MAX_LISTED).join(", ")} and ${names.length - MAX_LISTED} more`;
  }
  return `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
}

function subjectOf(entry: Entry, ctx: HistoryContext): string {
  switch (entry.entity.kind) {
    case "project":
      return "Project";
    case "sprint":
      return sprintName(entry.entity.id, ctx, entry);
    case "item":
      return itemName(entry.entity.id, ctx, entry);
  }
}

/** "LIFE-3 · Book the dentist", from the item on screen or the entry's snapshot. */
function itemName(id: string, ctx: HistoryContext, entry?: Entry): string {
  const item = ctx.items.find((i) => i.id === id);
  if (item) return `${item.key} · ${item.title}`;
  const known = ctx.known?.get(id);
  if (known) return known;
  const snapshot = entry?.snapshot as Partial<WorkItem> | null | undefined;
  const key = entry?.entity.id === id ? entry.entity.key : undefined;
  if (snapshot?.title) return `${snapshot.key ?? key ?? "Item"} · ${snapshot.title}`;
  return key ?? "a deleted item";
}

function sprintName(id: string, ctx: HistoryContext, entry?: Entry): string {
  const sprint = ctx.sprints.find((s) => s.id === id);
  if (sprint) return sprint.name;
  const known = ctx.known?.get(id);
  if (known) return known;
  const snapshot = entry?.entity.id === id ? (entry.snapshot as Partial<Sprint> | null) : null;
  return snapshot?.name ?? "a deleted sprint";
}

function columnName(id: unknown, ctx: HistoryContext): string {
  return ctx.project.columns.find((c) => c.id === id)?.name ?? "a removed column";
}

const quote = (s: unknown) => `“${String(s)}”`;
const isSet = (v: unknown) => v !== null && v !== undefined && v !== "";
const points = (v: unknown) => `${v} ${v === 1 ? "point" : "points"}`;

function changeLines(entry: Entry, ctx: HistoryContext): string[] {
  const fields = new Set(entry.changes.map((c) => c.field));
  const lines: string[] = [];
  for (const change of entry.changes) {
    const line = changeLine(entry.entity.kind, change, fields, ctx);
    if (Array.isArray(line)) lines.push(...line);
    else if (line) lines.push(line);
  }
  return lines;
}

function changeLine(
  kind: Entry["entity"]["kind"],
  { field, from, to }: Change,
  fields: ReadonlySet<string>,
  ctx: HistoryContext,
): string | string[] | null {
  if (kind === "item" && field.startsWith("fields.")) {
    return fieldValueLine(field.slice("fields.".length), from, to, ctx);
  }
  const key = `${kind}.${field}`;
  switch (key) {
    case "project.name":
    case "sprint.name":
    case "item.title":
      return `Renamed from ${quote(from)} to ${quote(to)}`;

    case "item.description":
    case "sprint.goal": {
      const what = field === "goal" ? "goal" : "description";
      if (!isSet(from)) return `Added a ${what}`;
      if (!isSet(to)) return `Removed the ${what}`;
      return `Edited the ${what}`;
    }

    case "item.columnId":
      return `Moved from ${columnName(from, ctx)} to ${columnName(to, ctx)}`;
    case "item.parentId":
      return isSet(to) ? `Moved under ${itemName(String(to), ctx)}` : "Made a top-level item";
    case "item.sprintId":
      if (!isSet(to)) return `Moved from ${sprintName(String(from), ctx)} to the backlog`;
      if (!isSet(from)) return `Planned into ${sprintName(String(to), ctx)}`;
      return `Moved from ${sprintName(String(from), ctx)} to ${sprintName(String(to), ctx)}`;
    case "item.rank":
      // A move to another column or parent says it already.
      return fields.has("columnId") || fields.has("parentId") ? null : "Reordered";
    case "item.estimate":
      if (!isSet(from)) return `Estimated at ${points(to)}`;
      if (!isSet(to)) return "Removed the estimate";
      return `Re-estimated from ${points(from)} to ${points(to)}`;
    case "item.completedAt":
      // Follows from the column, which has its own line.
      return fields.has("columnId") ? null : isSet(to) ? "Marked done" : "Reopened";

    case "sprint.startDate":
      return `Moved the start from ${formatDay(String(from))} to ${formatDay(String(to))}`;
    case "sprint.endDate":
      return `Moved the end from ${formatDay(String(from))} to ${formatDay(String(to))}`;

    case "project.levels":
      return `Renamed the levels to ${(to as string[]).join(" → ")}`;
    case "project.columns":
      return columnChanges((from ?? []) as Column[], (to ?? []) as Column[]);
    case "project.fields":
      return fieldChanges((from ?? []) as Field[], (to ?? []) as Field[]);

    default:
      return `Changed ${field}`;
  }
}

/** What changed between two column lists, column by column. */
export function columnChanges(before: readonly Column[], after: readonly Column[]): string[] {
  const lines: string[] = [];
  const old = new Map(before.map((c) => [c.id, c]));
  const kept = new Set(after.map((c) => c.id));

  for (const c of after) {
    const was = old.get(c.id);
    if (!was) {
      lines.push(`Added the column ${quote(c.name)}`);
      continue;
    }
    if (was.name !== c.name) lines.push(`Renamed the column ${quote(was.name)} to ${quote(c.name)}`);
    if (was.category !== c.category) lines.push(`Changed what ${quote(c.name)} counts as`);
    if (was.wipLimit !== c.wipLimit) {
      lines.push(
        c.wipLimit
          ? `Set the WIP limit of ${quote(c.name)} to ${c.wipLimit}`
          : `Removed the WIP limit of ${quote(c.name)}`,
      );
    }
  }
  for (const c of before) {
    if (!kept.has(c.id)) lines.push(`Removed the column ${quote(c.name)}`);
  }

  const order = (cols: readonly Column[]) => cols.filter((c) => old.has(c.id) && kept.has(c.id)).map((c) => c.id);
  if (order(before).join() !== order(after).join()) lines.push("Reordered the columns");
  return lines;
}

/**
 * A custom field value that changed. Values of a deleted field are left
 * out: without its type, an option would read as a bare id.
 */
function fieldValueLine(id: string, from: unknown, to: unknown, ctx: HistoryContext): string {
  const field = ctx.project.fields.find((f) => f.id === id);
  if (!field) return `${!isSet(to) ? "Cleared" : isSet(from) ? "Changed" : "Set"} a deleted field`;
  const name = quote(field.name);
  if (!isSet(to)) return `Cleared ${name}`;
  if (field.type === "checkbox") return `${to ? "Checked" : "Unchecked"} ${name}`;
  if (!isSet(from)) return `Set ${name} to ${fieldValue(field, to)}`;
  return `Changed ${name} from ${fieldValue(field, from)} to ${fieldValue(field, to)}`;
}

const MAX_VALUE_SHOWN = 60;

function fieldValue(field: Field, value: unknown): string {
  switch (field.type) {
    case "select":
      return field.options?.find((o) => o.id === value)?.name ?? "a deleted option";
    case "date":
      return fullDay(String(value));
    case "text": {
      const chars = [...String(value)];
      return quote(chars.length > MAX_VALUE_SHOWN ? `${chars.slice(0, MAX_VALUE_SHOWN).join("")}…` : value);
    }
    default:
      return String(value);
  }
}

/** A calendar day with its year: a custom date can be years away. */
function fullDay(date: string): string {
  return new Intl.DateTimeFormat("en-US", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(
    new Date(`${date}T00:00:00Z`),
  );
}

/** What changed between two custom field lists, field by field. */
export function fieldChanges(before: readonly Field[], after: readonly Field[]): string[] {
  const lines: string[] = [];
  const old = new Map(before.map((f) => [f.id, f]));
  const kept = new Set(after.map((f) => f.id));
  const options = (f: Field) => JSON.stringify((f.options ?? []).map((o) => [o.id, o.name]));

  for (const f of after) {
    const was = old.get(f.id);
    if (!was) {
      lines.push(`Added the field ${quote(f.name)}`);
      continue;
    }
    if (was.name !== f.name) lines.push(`Renamed the field ${quote(was.name)} to ${quote(f.name)}`);
    if (was.levels?.join() !== f.levels?.join()) lines.push(`Changed the levels of ${quote(f.name)}`);
    if (options(was) !== options(f)) lines.push(`Changed the options of ${quote(f.name)}`);
  }
  for (const f of before) {
    if (!kept.has(f.id)) lines.push(`Removed the field ${quote(f.name)}`);
  }

  const order = (fields: readonly Field[]) => fields.filter((f) => old.has(f.id) && kept.has(f.id)).map((f) => f.id);
  if (order(before).join() !== order(after).join()) lines.push("Reordered the fields");
  return lines;
}

/**
 * When, relative to now: "just now", "5 minutes ago", "yesterday", then a
 * date for anything older than a week.
 */
export function relativeTime(at: string, now: Date, locale?: string): string {
  const seconds = Math.round((Date.parse(at) - now.getTime()) / 1000);
  if (seconds > -45) return "just now";
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  const minutes = Math.round(seconds / 60);
  if (minutes > -60) return rtf.format(minutes, "minute");
  const hours = Math.round(minutes / 60);
  if (hours > -24) return rtf.format(hours, "hour");
  const days = Math.round(hours / 24);
  if (days > -7) return rtf.format(days, "day");
  return new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric" }).format(new Date(at));
}
