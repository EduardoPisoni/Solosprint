import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import {
  averageCompleted,
  burndownSeries,
  formatAmount,
  hasStarted,
  labelIndexes,
  niceTicks,
  preferredUnit,
  velocityOf,
} from "./series";

type Day = Schemas["BurndownDay"];

function day(date: string, scopePoints: number | null, donePoints: number | null, scopeItems = 0, doneItems = 0): Day {
  const future = scopePoints === null;
  return {
    date,
    scopePoints,
    donePoints,
    scopeItems: future ? null : scopeItems,
    doneItems: future ? null : doneItems,
  };
}

function burndown(...days: Day[]): Schemas["Burndown"] {
  return { sprintId: "s1", days, ignoredEstimates: [] };
}

function velocity(name: string, committedPoints: number, completedPoints: number): Schemas["SprintVelocity"] {
  return {
    sprintId: name,
    name,
    startDate: "2027-01-04",
    endDate: "2027-01-10",
    committedPoints,
    completedPoints,
    committedItems: 2,
    completedItems: 1,
  };
}

describe("burndownSeries", () => {
  const b = burndown(
    day("2027-01-04", 8, 0, 4, 0),
    day("2027-01-05", 10, 3, 5, 1),
    day("2027-01-06", null, null),
  );

  it("works out remaining, and an ideal line from the first day's scope to zero", () => {
    expect(burndownSeries(b, "points")).toEqual([
      { date: "2027-01-04", scope: 8, done: 0, remaining: 8, ideal: 8 },
      { date: "2027-01-05", scope: 10, done: 3, remaining: 7, ideal: 4 },
      { date: "2027-01-06", scope: null, done: null, remaining: null, ideal: 0 },
    ]);
  });

  it("counts items when asked", () => {
    expect(burndownSeries(b, "items").map((p) => p.remaining)).toEqual([4, 4, null]);
  });

  it("draws no ideal line before the sprint starts", () => {
    const planned = burndown(day("2027-01-04", null, null), day("2027-01-05", null, null));
    expect(burndownSeries(planned, "points").map((p) => p.ideal)).toEqual([null, null]);
    expect(hasStarted(planned)).toBe(false);
    expect(hasStarted(b)).toBe(true);
  });

  it("keeps a one-day sprint's ideal at its scope", () => {
    expect(burndownSeries(burndown(day("2027-01-04", 5, 1)), "points")[0].ideal).toBe(5);
  });
});

describe("preferredUnit", () => {
  it("opens in points when anything is estimated, else in items", () => {
    expect(preferredUnit(burndown(day("2027-01-04", 0, 0, 3), day("2027-01-05", 2, 0, 3)))).toBe("points");
    expect(preferredUnit(burndown(day("2027-01-04", 0, 0, 3), day("2027-01-05", null, null)))).toBe("items");
  });
});

describe("velocity", () => {
  const sprints = [velocity("A", 10, 2), velocity("B", 10, 6), velocity("C", 10, 8), velocity("D", 10, 10)];

  it("averages the last three sprints' completed", () => {
    expect(averageCompleted(sprints, "points")).toBe(8);
    expect(averageCompleted(sprints.slice(0, 2), "points")).toBe(4);
    expect(averageCompleted([], "points")).toBeNull();
  });

  it("reads committed and completed in either unit", () => {
    expect(velocityOf(sprints[0], "points")).toEqual({ committed: 10, completed: 2 });
    expect(velocityOf(sprints[0], "items")).toEqual({ committed: 2, completed: 1 });
  });
});

describe("formatAmount", () => {
  it("names the unit and rounds", () => {
    expect(formatAmount(2.5, "points")).toBe("2.5 pt");
    expect(formatAmount(1 / 3, "points")).toBe("0.33 pt");
    expect(formatAmount(1, "items")).toBe("1 item");
    expect(formatAmount(4, "items")).toBe("4 items");
  });
});

describe("niceTicks", () => {
  it("steps by 1, 2 or 5 times a power of ten, reaching past the maximum", () => {
    expect(niceTicks(8)).toEqual([0, 2, 4, 6, 8]);
    expect(niceTicks(9)).toEqual([0, 5, 10]);
    expect(niceTicks(37)).toEqual([0, 10, 20, 30, 40]);
    expect(niceTicks(1.5)).toEqual([0, 0.5, 1, 1.5]);
  });

  it("gives an empty chart a scale", () => {
    expect(niceTicks(0)).toEqual([0, 1]);
  });
});

describe("labelIndexes", () => {
  it("prints every label when they fit", () => {
    expect(labelIndexes(5, 7)).toEqual([0, 1, 2, 3, 4]);
  });

  it("thins them out evenly, always keeping the first and the last", () => {
    expect(labelIndexes(14, 7)).toEqual([0, 3, 6, 9, 13]);
    expect(labelIndexes(10, 4)).toEqual([0, 3, 6, 9]);
  });
});
