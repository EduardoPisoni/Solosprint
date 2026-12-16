import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import { workItem } from "@/lib/items/test-data";
import { sprint } from "@/lib/sprints/test-data";
import {
  columnChanges,
  describeGroup,
  fieldChanges,
  groupEntries,
  knownNames,
  listOf,
  relativeTime,
  type HistoryContext,
} from "./describe";

type Entry = Schemas["HistoryEntry"];

const P = "6650f0c2a1b2c3d4e5f60718";
const columns: Schemas["Column"][] = [
  { id: "todo", name: "To do", category: "todo" },
  { id: "doing", name: "Doing", category: "in_progress", wipLimit: 3 },
  { id: "done", name: "Done", category: "done" },
];
const project: Schemas["Project"] = {
  id: P,
  key: "LIFE",
  name: "Goals",
  levels: ["Goal", "Project", "Deliverable", "Task"],
  columns,
  rules: { wipLimits: "warn", parentFollowsChildren: false, estimateBeforeStart: false },
  fields: [],
  version: 1,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
};
const ctx: HistoryContext = {
  project,
  items: [workItem({ id: "i1", key: "LIFE-1", title: "Book the dentist" }), workItem({ id: "g", key: "LIFE-2", title: "Health" })],
  sprints: [sprint({ id: "s1", name: "Sprint 1" })],
};

let seq = 0;
function entry(overrides: Partial<Entry> & Pick<Entry, "action">): Entry {
  seq++;
  const kind = overrides.action.split(".")[0] as Entry["entity"]["kind"];
  return {
    id: `e${seq}`,
    projectId: P,
    actionId: `a${seq}`,
    at: "2026-12-10T12:00:00Z",
    actorId: "u",
    entity: { kind, id: kind === "project" ? P : kind === "sprint" ? "s1" : "i1", key: kind === "item" ? "LIFE-1" : undefined, version: 2 },
    changes: [],
    snapshot: null,
    ...overrides,
  };
}

const update = (changes: Schemas["FieldChange"][], kind: "item" | "sprint" | "project" = "item") =>
  entry({ action: `${kind}.updated`, changes });

/** The lines of a one-entry action. */
const linesOf = (e: Entry, entityId?: string) => describeGroup({ actionId: e.actionId, entries: [e] }, ctx, entityId).lines;

describe("describeGroup", () => {
  it("names the subject in the project feed, not in the entity's own history", () => {
    const e = entry({ action: "item.created" });
    expect(describeGroup({ actionId: e.actionId, entries: [e] }, ctx)).toEqual({
      subject: "LIFE-1 · Book the dentist",
      lines: ["Created"],
    });
    expect(describeGroup({ actionId: e.actionId, entries: [e] }, ctx, "i1").subject).toBeNull();
  });

  it("describes a drag to another column as a move, not a reorder", () => {
    const e = update([
      { field: "columnId", from: "todo", to: "done" },
      { field: "rank", from: "a0", to: "a1" },
      { field: "completedAt", from: null, to: "2026-12-10T12:00:00Z" },
    ]);
    expect(linesOf(e)).toEqual(["Moved from To do to Done"]);
    expect(linesOf(update([{ field: "rank", from: "a0", to: "a1" }]))).toEqual(["Reordered"]);
  });

  it("describes item fields", () => {
    expect(
      linesOf(
        update([
          { field: "title", from: "Dentist", to: "Book the dentist" },
          { field: "description", from: "", to: "Call first" },
          { field: "parentId", from: null, to: "g" },
          { field: "sprintId", from: null, to: "s1" },
          { field: "estimate", from: null, to: 1 },
        ]),
      ),
    ).toEqual([
      "Renamed from “Dentist” to “Book the dentist”",
      "Added a description",
      "Moved under LIFE-2 · Health",
      "Planned into Sprint 1",
      "Estimated at 1 point",
    ]);
    expect(
      linesOf(
        update([
          { field: "description", from: "Call first", to: "" },
          { field: "parentId", from: "g", to: null },
          { field: "sprintId", from: "gone", to: null },
          { field: "estimate", from: 2, to: 3 },
          { field: "completedAt", from: "2026-12-10T12:00:00Z", to: null },
          { field: "columnId", from: "removed", to: "todo" },
        ]),
      ),
    ).toEqual([
      "Removed the description",
      "Made a top-level item",
      "Moved from a deleted sprint to the backlog",
      "Re-estimated from 2 points to 3 points",
      "Moved from a removed column to To do",
    ]);
  });

  it("describes sprint and project fields", () => {
    expect(
      linesOf(
        update(
          [
            { field: "goal", from: "Ship", to: "Ship it" },
            { field: "endDate", from: "2027-01-10", to: "2027-01-12" },
          ],
          "sprint",
        ),
      ),
    ).toEqual(["Edited the goal", "Moved the end from Jan 10 to Jan 12"]);
    expect(linesOf(update([{ field: "levels", from: [], to: ["A", "B", "C", "D"] }], "project"))).toEqual([
      "Renamed the levels to A → B → C → D",
    ]);
  });

  it("sums up the items a subtree delete took with it", () => {
    const shared = { actionId: "del" };
    const top = entry({ ...shared, action: "item.deleted", entity: { kind: "item", id: "x", key: "LIFE-9", version: 1 }, snapshot: workItem({ id: "x", key: "LIFE-9", title: "Old goal" }) });
    const below = ["LIFE-10", "LIFE-11"].map((key, i) =>
      entry({ ...shared, action: "item.deleted", entity: { kind: "item", id: `y${i}`, key, version: 1 }, snapshot: workItem({ id: `y${i}`, key, title: `Child ${i}` }) }),
    );
    // Newest first, as the API lists them: the children were written after the top item.
    const [group] = groupEntries([...below.reverse(), top]);
    expect(describeGroup(group, ctx)).toEqual({
      subject: "LIFE-9 · Old goal",
      lines: ["Deleted", "Also deleted LIFE-10 · Child 0 and LIFE-11 · Child 1, below it"],
    });
  });

  it("sums up the items a sprint delete sent back to the backlog", () => {
    const shared = { actionId: "sd" };
    const gone = entry({ ...shared, action: "sprint.deleted", entity: { kind: "sprint", id: "old", version: 3 }, snapshot: sprint({ id: "old", name: "Sprint 0" }) });
    const moved = [1, 2].map(() => entry({ ...shared, action: "item.updated", changes: [{ field: "sprintId", from: "old", to: null }] }));
    const [group] = groupEntries([...moved, gone]);
    expect(describeGroup(group, ctx)).toEqual({ subject: "Sprint 0", lines: ["Deleted", "2 items went back to the backlog"] });
  });

  it("says why the parentFollowsChildren rule moved a parent", () => {
    const shared = { actionId: "rule" };
    const done = "2026-12-10T12:00:00Z";
    const child = entry({ ...shared, action: "item.updated", changes: [
      { field: "columnId", from: "doing", to: "done" },
      { field: "completedAt", from: null, to: done },
    ] });
    const parent = (changes: Schemas["FieldChange"][]) =>
      entry({ ...shared, action: "item.updated", cause: "rule:parentFollowsChildren", entity: { kind: "item", id: "g", key: "LIFE-2", version: 4 }, changes });

    const finished = parent([{ field: "columnId", from: "doing", to: "done" }, { field: "completedAt", from: null, to: done }]);
    // Newest first: the rule's move was written after the user's.
    const [group] = groupEntries([finished, child]);
    expect(describeGroup(group, ctx)).toEqual({
      subject: "LIFE-1 · Book the dentist",
      lines: ["Moved from Doing to Done", "LIFE-2 · Health: Moved to Done, as all its children are done"],
    });

    // In the parent's own history the rule's entry stands alone.
    const reopened = parent([{ field: "columnId", from: "done", to: "doing" }, { field: "completedAt", from: done, to: null }]);
    expect(linesOf(reopened, "g")).toEqual(["Moved back to Doing, as one of its children is open again"]);
    expect(linesOf(parent([{ field: "columnId", from: "todo", to: "doing" }]), "g")).toEqual([
      "Moved to Doing, as one of its children started",
    ]);
  });
});

describe("knownNames", () => {
  it("remembers the latest name of items and sprints that are gone", () => {
    const entries = [
      entry({ action: "item.updated", entity: { kind: "item", id: "x", key: "LIFE-9", version: 2 }, changes: [{ field: "title", from: "Old", to: "New" }] }),
      entry({ action: "item.created", entity: { kind: "item", id: "x", key: "LIFE-9", version: 1 }, snapshot: workItem({ id: "x", key: "LIFE-9", title: "Old" }) }),
      entry({ action: "sprint.deleted", entity: { kind: "sprint", id: "s9", version: 1 }, snapshot: sprint({ id: "s9", name: "Sprint 9" }) }),
    ];
    const known = knownNames(entries);
    expect(known).toEqual(new Map([["x", "LIFE-9 · New"], ["s9", "Sprint 9"]]));

    const moved = update([
      { field: "parentId", from: null, to: "x" },
      { field: "sprintId", from: "s9", to: null },
    ]);
    expect(describeGroup({ actionId: moved.actionId, entries: [moved] }, { ...ctx, known }).lines).toEqual([
      "Moved under LIFE-9 · New",
      "Moved from Sprint 9 to the backlog",
    ]);
  });
});

describe("groupEntries", () => {
  it("groups neighbours of one action, keeping the newest-first order of groups", () => {
    const a = entry({ action: "item.updated", actionId: "A" });
    const b1 = entry({ action: "item.deleted", actionId: "B" });
    const b2 = entry({ action: "item.deleted", actionId: "B" });
    const groups = groupEntries([a, b2, b1]);
    expect(groups.map((g) => [g.actionId, g.entries.map((e) => e.id)])).toEqual([
      ["A", [a.id]],
      ["B", [b1.id, b2.id]],
    ]);
  });
});

describe("columnChanges", () => {
  it("lists additions, removals, renames, limits and order", () => {
    const after: Schemas["Column"][] = [
      { id: "doing", name: "In progress", category: "in_progress" },
      { id: "todo", name: "To do", category: "todo" },
      { id: "review", name: "Review", category: "in_progress", wipLimit: 2 },
    ];
    expect(columnChanges(columns, after)).toEqual([
      "Renamed the column “Doing” to “In progress”",
      "Removed the WIP limit of “In progress”",
      "Added the column “Review”",
      "Removed the column “Done”",
      "Reordered the columns",
    ]);
  });
});

describe("custom fields", () => {
  const fields: Schemas["Field"][] = [
    { id: "due", name: "Due", type: "date" },
    { id: "ctx", name: "Context", type: "select", options: [{ id: "home", name: "Home" }, { id: "work", name: "Work" }] },
    { id: "urgent", name: "Urgent", type: "checkbox" },
    { id: "note", name: "Note", type: "text" },
    { id: "cost", name: "Cost", type: "number" },
  ];
  const lines = (changes: Schemas["FieldChange"][]) => {
    const e = update(changes);
    return describeGroup({ actionId: e.actionId, entries: [e] }, { ...ctx, project: { ...project, fields } }).lines;
  };

  it("describes values by field type", () => {
    expect(
      lines([
        { field: "fields.due", from: null, to: "2028-01-15" },
        { field: "fields.ctx", from: "home", to: "work" },
        { field: "fields.urgent", from: null, to: true },
        { field: "fields.note", from: "call", to: null },
        { field: "fields.cost", from: 2, to: 0 },
      ]),
    ).toEqual([
      "Set “Due” to Jan 15, 2028",
      "Changed “Context” from Home to Work",
      "Checked “Urgent”",
      "Cleared “Note”",
      "Changed “Cost” from 2 to 0",
    ]);
    expect(lines([{ field: "fields.urgent", from: true, to: false }])).toEqual(["Unchecked “Urgent”"]);
    expect(lines([{ field: "fields.note", from: null, to: "x".repeat(61) }])).toEqual([`Set “Note” to “${"x".repeat(60)}…”`]);
  });

  it("has words for deleted fields and options", () => {
    expect(
      lines([
        { field: "fields.gone", from: null, to: "6650f0c2a1b2c3d4e5f60718" },
        { field: "fields.gone", from: "x", to: "y" },
        { field: "fields.gone", from: "y", to: null },
        { field: "fields.ctx", from: "gone", to: "home" },
      ]),
    ).toEqual(["Set a deleted field", "Changed a deleted field", "Cleared a deleted field", "Changed “Context” from a deleted option to Home"]);
  });

  it("describes changes to the field list", () => {
    const [due, context, urgent] = fields;
    expect(
      fieldChanges(
        [due, context, urgent],
        [{ ...context, options: [{ id: "home", name: "Home" }] }, { ...due, name: "Deadline", levels: [3] }, fields[3]],
      ),
    ).toEqual([
      "Changed the options of “Context”",
      "Renamed the field “Due” to “Deadline”",
      "Changed the levels of “Deadline”",
      "Added the field “Note”",
      "Removed the field “Urgent”",
      "Reordered the fields",
    ]);
  });
});

describe("listOf", () => {
  it("joins names in English, capping the list", () => {
    expect(listOf(["A"])).toBe("A");
    expect(listOf(["A", "B"])).toBe("A and B");
    expect(listOf(["A", "B", "C"])).toBe("A, B and C");
    expect(listOf(["A", "B", "C", "D", "E"])).toBe("A, B, C and 2 more");
  });
});

describe("relativeTime", () => {
  const now = new Date("2026-12-10T12:00:00Z");
  const ago = (ms: number) => new Date(now.getTime() - ms).toISOString();
  it("reads like a person would say it", () => {
    expect(relativeTime(ago(10_000), now, "en")).toBe("just now");
    expect(relativeTime(ago(5 * 60_000), now, "en")).toBe("5 minutes ago");
    expect(relativeTime(ago(3 * 3_600_000), now, "en")).toBe("3 hours ago");
    expect(relativeTime(ago(24 * 3_600_000), now, "en")).toBe("yesterday");
    expect(relativeTime("2026-11-02T12:00:00Z", now, "en")).toBe("Nov 2, 2026");
  });
});
