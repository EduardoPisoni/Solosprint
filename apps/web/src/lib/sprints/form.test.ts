import { describe, expect, it } from "vitest";
import { createSprintBody, sprintFormFrom, updateSprintBody, validateSprintForm } from "./form";
import { sprint } from "./test-data";

const week = { name: "Sprint 1", goal: "", startDate: "2027-01-04", endDate: "2027-01-10" };

describe("validateSprintForm", () => {
  it("accepts a week", () => {
    expect(validateSprintForm(week, [])).toEqual({});
  });

  it("names each invalid field like the API does", () => {
    expect(validateSprintForm({ ...week, name: " ", startDate: "", endDate: "2027-02-30" }, [])).toEqual({
      name: "is required",
      startDate: "is required",
      endDate: "must be a valid date",
    });
    expect(validateSprintForm({ ...week, endDate: "2027-01-03" }, []).endDate).toBe("must not be before the start date");
    expect(validateSprintForm({ ...week, endDate: "2027-04-06" }, []).endDate).toBe(
      "must make a sprint of at most 92 days",
    );
  });

  it("refuses an overlap with another sprint, but not with itself", () => {
    const other = sprint({ id: "o", name: "Sprint 0", startDate: "2027-01-10", endDate: "2027-01-16" });
    expect(validateSprintForm(week, [other]).endDate).toMatch(/^overlaps Sprint 0 \(Jan 10/);
    expect(validateSprintForm(week, [other], "o")).toEqual({});
  });
});

describe("bodies", () => {
  it("creates with a trimmed name, and a goal only when given", () => {
    expect(createSprintBody({ ...week, name: " Sprint 1 " })).toEqual({
      name: "Sprint 1",
      startDate: "2027-01-04",
      endDate: "2027-01-10",
    });
    expect(createSprintBody({ ...week, goal: "Ship it" }).goal).toBe("Ship it");
  });

  it("updates only what changed", () => {
    const s = sprint({ id: "1" });
    expect(updateSprintBody(s, sprintFormFrom(s))).toBeNull();
    expect(updateSprintBody(s, { ...sprintFormFrom(s), endDate: "2027-01-11", goal: "Rest" })).toEqual({
      endDate: "2027-01-11",
      goal: "Rest",
    });
  });
});
