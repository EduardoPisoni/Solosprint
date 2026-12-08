import { describe, expect, it } from "vitest";
import { applyMove, dropBody, projectDrop, rowsWhileDragging } from "./dnd";
import { workItem } from "./test-data";
import { buildTree, visibleRows } from "./tree";

// Tree, in rank order:
//   g  (level 0)
//     f  (level 1)
//       t  (level 3)
//   o  (level 0)
//   x  (level 3)
const g = workItem({ id: "g", level: 0 });
const f = workItem({ id: "f", level: 1, parentId: "g", ancestors: ["g"] });
const t = workItem({ id: "t", level: 3, parentId: "f", ancestors: ["g", "f"] });
const o = workItem({ id: "o", level: 0 });
const x = workItem({ id: "x", level: 3 });
const items = [g, f, t, o, x];
const INDENT = 24;

const rows = (collapsed: string[] = []) => visibleRows(buildTree(items), new Set(collapsed));
const row = (id: string, collapsed: string[] = []) => rows(collapsed).find((r) => r.item.id === id)!;
const ids = (list: { id: string }[]) => list.map((i) => i.id);

describe("rowsWhileDragging", () => {
  it("drops the dragged item's subtree", () => {
    expect(rowsWhileDragging(rows(), "g").map((r) => r.item.id)).toEqual(["g", "o", "x"]);
  });
});

describe("projectDrop", () => {
  it("reorders among roots", () => {
    // Drag x up over o, no sideways move: x becomes a root between g and o.
    const drag = rowsWhileDragging(rows(), "x");
    expect(projectDrop(drag, "x", "o", 0, INDENT)).toEqual({ depth: 0, parentId: null, afterId: "g", beforeId: "o" });
  });

  it("nests under the row above when dragged right", () => {
    // x dropped right below o and moved one indent right: child of o.
    const drag = rowsWhileDragging(rows(), "x");
    expect(projectDrop(drag, "x", "x", INDENT, INDENT)).toEqual({ depth: 1, parentId: "o" });
  });

  it("never goes deeper than one below the row above", () => {
    const drag = rowsWhileDragging(rows(), "x");
    expect(projectDrop(drag, "x", "x", INDENT * 5, INDENT)?.depth).toBe(1);
  });

  it("goes back to a root when dragged left", () => {
    // t, the last row of g's subtree, dragged two indents left over itself.
    const drag = rowsWhileDragging(rows(), "t");
    expect(projectDrop(drag, "t", "t", -INDENT * 2, INDENT)).toEqual({ depth: 0, parentId: null, afterId: "g", beforeId: "o" });
  });

  it("keeps a parent at a higher level than the item", () => {
    // f (level 1) dragged right under x (level 3) cannot hang from it, so it stays a root.
    const drag = rowsWhileDragging(rows(), "f");
    const p = projectDrop(drag, "f", "x", INDENT * 2, INDENT);
    expect(p?.parentId).toBeNull();
    expect(p?.depth).toBe(0);
    expect(p?.afterId).toBe("x");
  });

  it("picks the nearest parent that fits", () => {
    // o (level 0) can never have a parent: dropped deep under f, it stays a root.
    const drag = rowsWhileDragging(rows(), "o");
    expect(projectDrop(drag, "o", "t", INDENT * 3, INDENT)?.parentId).toBeNull();
    // x (level 3) dropped under t (level 3) cannot be its child; f is the nearest that fits.
    const dragX = rowsWhileDragging(rows(), "x");
    expect(projectDrop(dragX, "x", "o", INDENT * 3, INDENT)).toMatchObject({ depth: 2, parentId: "f", afterId: "t" });
  });

  it("lands after the last hidden child of a collapsed parent", () => {
    const drag = rowsWhileDragging(rows(["g"]), "x");
    const p = projectDrop(drag, "x", "o", INDENT, INDENT, (id) => (id === "g" ? "f" : undefined));
    expect(p).toEqual({ depth: 1, parentId: "g", afterId: "f" });
  });

  it("is null for an unknown row", () => {
    expect(projectDrop(rows(), "x", "nope", 0, INDENT)).toBeNull();
  });
});

describe("dropBody", () => {
  it("is null when the item stays put", () => {
    const r = row("o");
    expect(dropBody(o, { depth: 0, parentId: null, afterId: "g", beforeId: "x" }, r)).toBeNull();
  });

  it("sends the position for a reorder", () => {
    expect(dropBody(x, { depth: 0, parentId: null, afterId: "g", beforeId: "o" }, row("x"))).toEqual({
      position: { afterId: "g", beforeId: "o" },
    });
  });

  it("sends the new parent, and the position when there are siblings", () => {
    expect(dropBody(x, { depth: 1, parentId: "o" }, row("x"))).toEqual({ parentId: "o" });
    expect(dropBody(t, { depth: 0, parentId: null, afterId: "g", beforeId: "o" }, row("t"))).toEqual({
      parentId: null,
      position: { afterId: "g", beforeId: "o" },
    });
  });
});

describe("applyMove", () => {
  it("reorders the list", () => {
    expect(ids(applyMove(items, "x", { position: { afterId: "g", beforeId: "o" } }))).toEqual(["g", "x", "f", "t", "o"]);
    expect(ids(applyMove(items, "x", { position: { beforeId: "g" } }))).toEqual(["x", "g", "f", "t", "o"]);
  });

  it("rewrites the ancestors of the item and its subtree", () => {
    const moved = applyMove(items, "f", { parentId: "o" });
    expect(moved.find((i) => i.id === "f")).toMatchObject({ parentId: "o", ancestors: ["o"] });
    expect(moved.find((i) => i.id === "t")?.ancestors).toEqual(["o", "f"]);
  });

  it("makes an item a root", () => {
    const moved = applyMove(items, "f", { parentId: null });
    expect(moved.find((i) => i.id === "f")).toMatchObject({ parentId: null, ancestors: [] });
    expect(moved.find((i) => i.id === "t")?.ancestors).toEqual(["f"]);
  });
});

describe("applyMove on the board", () => {
  it("sets the new column along with the place", () => {
    const moved = applyMove(items, "x", { columnId: "c2", position: { afterId: "g" } });
    expect(ids(moved)).toEqual(["g", "x", "f", "t", "o"]);
    expect(moved.find((i) => i.id === "x")?.columnId).toBe("c2");
  });
});
