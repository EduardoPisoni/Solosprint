import { describe, expect, it } from "vitest";
import { workItem } from "./test-data";
import { buildTree, childLevel, eligibleParents, movePosition, parentIds, visibleRows } from "./tree";

// Rank order: goal, task-under-goal, other-root, feature, task-under-feature.
const goal = workItem({ id: "g", level: 0 });
const taskA = workItem({ id: "a", level: 3, parentId: "g", ancestors: ["g"] });
const other = workItem({ id: "o", level: 0 });
const feature = workItem({ id: "f", level: 1, parentId: "g", ancestors: ["g"] });
const taskB = workItem({ id: "b", level: 3, parentId: "f", ancestors: ["g", "f"] });
const orphan = workItem({ id: "x", level: 3, parentId: "gone", ancestors: ["gone"] });
const items = [goal, taskA, other, feature, taskB];

const ids = (rows: { item: { id: string } }[]) => rows.map((r) => r.item.id);

describe("buildTree", () => {
  it("nests children under parents, in rank order", () => {
    const roots = buildTree(items);
    expect(roots.map((n) => n.item.id)).toEqual(["g", "o"]);
    expect(roots[0].children.map((n) => n.item.id)).toEqual(["a", "f"]);
    expect(roots[0].children[1].children.map((n) => n.item.id)).toEqual(["b"]);
  });

  it("shows an item whose parent is missing as a root", () => {
    expect(buildTree([orphan]).map((n) => n.item.id)).toEqual(["x"]);
  });
});

describe("visibleRows", () => {
  it("lists the tree depth first, with depth and descendants", () => {
    const rows = visibleRows(buildTree(items), new Set());
    expect(ids(rows)).toEqual(["g", "a", "f", "b", "o"]);
    expect(rows.map((r) => r.depth)).toEqual([0, 1, 1, 2, 0]);
    expect(rows[0].descendants).toBe(3);
    expect(rows[2].descendants).toBe(1);
  });

  it("leaves out the children of collapsed items", () => {
    const rows = visibleRows(buildTree(items), new Set(["g"]));
    expect(ids(rows)).toEqual(["g", "o"]);
    expect(rows[0].expanded).toBe(false);
  });

  it("knows each row's siblings", () => {
    const rows = visibleRows(buildTree(items), new Set());
    const [g, a, f, , o] = rows;
    expect([g.previousSiblingId, g.nextSiblingId]).toEqual([undefined, "o"]);
    expect([a.previousSiblingId, a.nextSiblingId]).toEqual([undefined, "f"]);
    expect([f.previousSiblingId, f.nextSiblingId]).toEqual(["a", undefined]);
    expect([o.previousSiblingId, o.nextSiblingId]).toEqual(["g", undefined]);
  });
});

describe("movePosition", () => {
  const rows = visibleRows(buildTree(items), new Set());
  const f = rows[2];
  const a = rows[1];

  it("puts the item right before the sibling above", () => {
    expect(movePosition(f, "up")).toEqual({ beforeId: "a" });
  });

  it("puts the item right after the sibling below", () => {
    expect(movePosition(a, "down")).toEqual({ afterId: "f" });
  });

  it("is null at either end", () => {
    expect(movePosition(a, "up")).toBeNull();
    expect(movePosition(f, "down")).toBeNull();
  });
});

describe("eligibleParents", () => {
  it("offers items at a higher level", () => {
    expect(eligibleParents(items, 1).map((i) => i.id)).toEqual(["g", "o"]);
    expect(eligibleParents(items, 0)).toEqual([]);
  });

  it("leaves out the item and its subtree", () => {
    // A task can sit under the goal, the other root or the feature; an item
    // can never sit under itself or anything in its own subtree (here p).
    expect(eligibleParents(items, 3, "b").map((i) => i.id)).toEqual(["g", "o", "f"]);
    expect(eligibleParents([...items, workItem({ id: "p", level: 2, parentId: "f", ancestors: ["g", "f"] })], 3, "f").map((i) => i.id)).toEqual(["g", "o"]);
  });
});

describe("parentIds", () => {
  it("collects the items that have children", () => {
    expect([...parentIds(items)].sort()).toEqual(["f", "g"]);
  });
});

describe("childLevel", () => {
  it("is the level right below, capped at the last", () => {
    expect(childLevel(goal)).toBe(1);
    expect(childLevel(taskA)).toBe(3);
  });
});
