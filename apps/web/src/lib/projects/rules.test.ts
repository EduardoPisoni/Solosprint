import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import { describeRules, parseWipLimit, rulesFormFrom, updateRulesBody, validateRulesForm } from "./rules";

const project: Schemas["Project"] = {
  id: "6650f0c2a1b2c3d4e5f60718",
  key: "LIFE",
  name: "Goals",
  levels: ["Goal", "Project", "Deliverable", "Task"],
  columns: [
    { id: "todo", name: "To do", category: "todo" },
    { id: "doing", name: "Doing", category: "in_progress", wipLimit: 3 },
    { id: "done", name: "Done", category: "done" },
  ],
  rules: { wipLimits: "warn", parentFollowsChildren: false, estimateBeforeStart: false },
  fields: [],
  version: 2,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
};

describe("rulesFormFrom", () => {
  it("starts from the project's rules and limits", () => {
    expect(rulesFormFrom(project)).toEqual({
      ...project.rules,
      limits: { todo: "", doing: "3", done: "" },
    });
  });
});

describe("parseWipLimit", () => {
  it("takes whole numbers from 1 to 999, and empty for none", () => {
    expect(parseWipLimit(" 4 ")).toBe(4);
    expect(parseWipLimit("")).toBeNull();
    for (const bad of ["0", "1000", "2.5", "two", "-1"]) expect(parseWipLimit(bad)).toBeUndefined();
  });
});

describe("validateRulesForm", () => {
  it("keys errors like the API", () => {
    const values = { ...rulesFormFrom(project), limits: { todo: "", doing: "0", done: "" } };
    expect(validateRulesForm(project, values)).toEqual({ "columns[1].wipLimit": "must be a whole number from 1 to 999" });
  });
});

describe("updateRulesBody", () => {
  it("is null when nothing changed", () => {
    expect(updateRulesBody(project, rulesFormFrom(project))).toBeNull();
  });

  it("sends only the rules that changed", () => {
    const values = { ...rulesFormFrom(project), wipLimits: "block" as const, estimateBeforeStart: true };
    expect(updateRulesBody(project, values)).toEqual({ rules: { wipLimits: "block", estimateBeforeStart: true } });
  });

  it("sends every column, unchanged but for the limits, when a limit changed", () => {
    const values = { ...rulesFormFrom(project), limits: { todo: "10", doing: "", done: "" } };
    expect(updateRulesBody(project, values)).toEqual({
      columns: [
        { id: "todo", name: "To do", category: "todo", wipLimit: 10 },
        { id: "doing", name: "Doing", category: "in_progress" },
        { id: "done", name: "Done", category: "done" },
      ],
    });
  });
});

describe("describeRules", () => {
  it("says what each rule does and which columns have limits", () => {
    const lines = describeRules({ ...project, rules: { ...project.rules, wipLimits: "block" } });
    expect(lines.map((l) => [l.name, l.on])).toEqual([
      ["WIP limits", true],
      ["Parents follow their children", false],
      ["Estimate before starting", false],
    ]);
    expect(lines[0].detail).toBe("A full column refuses more cards. Doing: 3");
    expect(describeRules({ ...project, columns: [project.columns[0]] })[0].detail).toContain("No column has a limit yet.");
  });
});
