import { describe, expect, it } from "vitest";
import { workItem } from "@/lib/items/test-data";
import { formatPoints, plannableItems, summarizeSprint } from "./plan";

const done = new Set(["c3"]);

describe("summarizeSprint", () => {
  it("adds up items and points, and counts the unestimated", () => {
    const items = [
      workItem({ id: "a", estimate: 3, columnId: "c3" }),
      workItem({ id: "b", estimate: 1.5 }),
      workItem({ id: "c" }),
    ];
    expect(summarizeSprint(items, done)).toEqual({ items: 3, done: 1, points: 4.5, pointsDone: 3, unestimated: 1 });
  });
});

describe("plannableItems", () => {
  it("keeps items in no sprint that are not done", () => {
    const items = [
      workItem({ id: "a" }),
      workItem({ id: "b", sprintId: "s1" }),
      workItem({ id: "c", columnId: "c3" }),
    ];
    expect(plannableItems(items, done).map((i) => i.id)).toEqual(["a"]);
  });
});

describe("formatPoints", () => {
  it("drops float noise", () => {
    expect(formatPoints(0.1 + 0.2)).toBe("0.3 pt");
    expect(formatPoints(3)).toBe("3 pt");
  });
});
