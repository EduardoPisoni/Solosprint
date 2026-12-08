import { describe, expect, it } from "vitest";
import {
  addDays,
  formatRange,
  groupSprints,
  isValidDate,
  lengthInDays,
  localDate,
  nextSprint,
  progressLabel,
  sprintStatus,
  suggestSprint,
} from "./dates";
import { sprint } from "./test-data";

describe("day arithmetic", () => {
  it("reads the local calendar day, not the UTC one", () => {
    // 23:30 local time is still that day wherever the test runs.
    expect(localDate(new Date(2027, 0, 4, 23, 30))).toBe("2027-01-04");
  });

  it("adds days across months, years and DST changes", () => {
    expect(addDays("2027-01-31", 1)).toBe("2027-02-01");
    expect(addDays("2026-12-28", 6)).toBe("2027-01-03");
    expect(addDays("2027-03-28", 7)).toBe("2027-04-04");
  });

  it("counts both ends", () => {
    expect(lengthInDays("2027-01-04", "2027-01-10")).toBe(7);
    expect(lengthInDays("2027-01-04", "2027-01-04")).toBe(1);
    expect(lengthInDays("2027-01-10", "2027-01-04")).toBe(-5);
  });

  it("rejects days that do not exist", () => {
    expect(isValidDate("2028-02-29")).toBe(true);
    expect(isValidDate("2027-02-29")).toBe(false);
    expect(isValidDate("2027-1-4")).toBe(false);
    expect(isValidDate("")).toBe(false);
  });
});

describe("sprintStatus", () => {
  const week = { startDate: "2027-01-04", endDate: "2027-01-10" };
  it("is active on both its first and its last day", () => {
    expect(sprintStatus(week, "2027-01-03")).toBe("planned");
    expect(sprintStatus(week, "2027-01-04")).toBe("active");
    expect(sprintStatus(week, "2027-01-10")).toBe("active");
    expect(sprintStatus(week, "2027-01-11")).toBe("finished");
  });

  it("says how far along an active sprint is", () => {
    expect(progressLabel(week, "2027-01-04")).toBe("Day 1 of 7 · 6 days left");
    expect(progressLabel(week, "2027-01-09")).toBe("Day 6 of 7 · 1 day left");
    expect(progressLabel(week, "2027-01-10")).toBe("Day 7 of 7 · last day");
  });
});

describe("groupSprints", () => {
  const s1 = sprint({ id: "1", startDate: "2026-12-21", endDate: "2026-12-27" });
  const s2 = sprint({ id: "2", startDate: "2026-12-28", endDate: "2027-01-03" });
  const s3 = sprint({ id: "3", startDate: "2027-01-04", endDate: "2027-01-10" });
  const s4 = sprint({ id: "4", startDate: "2027-01-11", endDate: "2027-01-17" });
  const s5 = sprint({ id: "5", startDate: "2027-01-18", endDate: "2027-01-24" });
  const all = [s5, s1, s3, s4, s2];

  it("puts planned sprints soonest first and finished ones latest first", () => {
    const groups = groupSprints(all, "2027-01-05");
    expect(groups.active.map((s) => s.id)).toEqual(["3"]);
    expect(groups.planned.map((s) => s.id)).toEqual(["4", "5"]);
    expect(groups.finished.map((s) => s.id)).toEqual(["2", "1"]);
  });

  it("sends unfinished work to the active sprint, or the next planned one", () => {
    expect(nextSprint(all, s2, "2027-01-05")?.id).toBe("3");
    expect(nextSprint(all, s3, "2027-01-05")?.id).toBe("4");
    expect(nextSprint(all, s5, "2027-01-05")).toBeUndefined();
  });
});

describe("suggestSprint", () => {
  it("starts on the next Monday when there are no sprints", () => {
    // 2027-01-06 is a Wednesday.
    expect(suggestSprint([], "2027-01-06")).toEqual({ name: "Sprint 1", startDate: "2027-01-11", endDate: "2027-01-17" });
    // A Monday starts today.
    expect(suggestSprint([], "2027-01-04").startDate).toBe("2027-01-04");
  });

  it("follows the last sprint when it has not ended", () => {
    const current = sprint({ id: "1", startDate: "2027-01-06", endDate: "2027-01-12" });
    expect(suggestSprint([current], "2027-01-07")).toEqual({
      name: "Sprint 2",
      startDate: "2027-01-13",
      endDate: "2027-01-19",
    });
  });

  it("skips the gap after a sprint that is over", () => {
    const old = sprint({ id: "1", startDate: "2026-11-02", endDate: "2026-11-08" });
    expect(suggestSprint([old], "2027-01-06").startDate).toBe("2027-01-11");
  });
});

describe("formatRange", () => {
  it("leaves out what both ends share", () => {
    expect(formatRange("2027-01-04", "2027-01-10")).toMatch(/^Jan 4\s*[–-]\s*10, 2027$/);
    expect(formatRange("2026-12-28", "2027-01-03")).toMatch(/^Dec 28, 2026\s*[–-]\s*Jan 3, 2027$/);
  });
});
