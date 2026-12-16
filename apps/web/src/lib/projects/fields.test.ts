import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import {
  fieldDraftsFrom,
  fieldLevelsLabel,
  fieldsOnLevel,
  moveEntry,
  newFieldDraft,
  removedNames,
  updateFieldsBody,
  validateFieldDrafts,
} from "./fields";

const project: Schemas["Project"] = {
  id: "6650f0c2a1b2c3d4e5f60718",
  key: "LIFE",
  name: "Goals",
  levels: ["Goal", "Project", "Deliverable", "Task"],
  columns: [],
  rules: { wipLimits: "warn", parentFollowsChildren: false, estimateBeforeStart: false },
  fields: [
    { id: "due", name: "Due", type: "date", levels: [2, 3] },
    { id: "ctx", name: "Context", type: "select", options: [{ id: "home", name: "Home" }, { id: "work", name: "Work" }] },
  ],
  version: 2,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
};
const [due, ctx] = fieldDraftsFrom(project);

describe("updateFieldsBody", () => {
  it("is null when nothing changed", () => {
    expect(updateFieldsBody(project, fieldDraftsFrom(project))).toBeNull();
    // Unticking and ticking a level again changes only the order of the draft.
    expect(updateFieldsBody(project, [{ ...due, levels: [3, 2] }, ctx])).toBeNull();
  });

  it("sends the full list, with ids only for what is saved", () => {
    const renamed = { ...ctx, name: " Place ", options: [...ctx.options, { key: "new-1", name: "Gym" }] };
    const added = { ...newFieldDraft("new-0", 4), name: "Note" };
    expect(updateFieldsBody(project, [renamed, due, added])).toEqual({
      fields: [
        {
          id: "ctx",
          name: "Place",
          type: "select",
          options: [{ id: "home", name: "Home" }, { id: "work", name: "Work" }, { name: "Gym" }],
        },
        { id: "due", name: "Due", type: "date", levels: [2, 3] },
        { name: "Note", type: "text" },
      ],
    });
  });

  it("leaves levels out when every level has the field, and options of a field that is no longer a select", () => {
    const draft = { ...newFieldDraft("new-0", 4), name: "Note", options: [{ key: "new-1", name: "x" }] };
    expect(updateFieldsBody(project, [{ ...due, levels: [0, 1, 2, 3] }, draft])).toEqual({
      fields: [{ id: "due", name: "Due", type: "date" }, { name: "Note", type: "text" }],
    });
  });

  it("sends an empty list when every field was removed", () => {
    expect(updateFieldsBody(project, [])).toEqual({ fields: [] });
  });
});

describe("validateFieldDrafts", () => {
  it("accepts saved fields", () => {
    expect(validateFieldDrafts(fieldDraftsFrom(project))).toEqual({});
  });

  it("keys errors like the API", () => {
    expect(
      validateFieldDrafts([
        { ...due, name: " ", levels: [] },
        { ...ctx, options: [{ key: "a", name: "Home" }, { key: "b", name: "home " }, { key: "c", name: "" }] },
        { ...newFieldDraft("n", 4), name: "context" },
        { ...newFieldDraft("m", 4), name: "Mood", type: "select" },
        { ...newFieldDraft("l", 4), name: "x".repeat(41) },
      ]),
    ).toEqual({
      "fields[0].name": "is required",
      "fields[0].levels": "must name at least one level",
      "fields[1].options[1].name": "is already used by another option",
      "fields[1].options[2].name": "is required",
      "fields[2].name": "is already used by another field",
      "fields[3].options": "must have between 1 and 50 options",
      "fields[4].name": "must be at most 40 characters",
    });
  });
});

describe("removedNames", () => {
  it("names saved fields and options that are gone, not new ones", () => {
    expect(removedNames(project, [due, ctx])).toEqual([]);
    expect(removedNames(project, [{ ...ctx, options: [ctx.options[0]] }])).toEqual(["Due", "Context: Work"]);
  });
});

describe("moveEntry", () => {
  it("swaps with the neighbour and stops at the ends", () => {
    expect(moveEntry(["a", "b", "c"], 1, -1)).toEqual(["b", "a", "c"]);
    expect(moveEntry(["a", "b", "c"], 1, 1)).toEqual(["a", "c", "b"]);
    expect(moveEntry(["a", "b"], 0, -1)).toEqual(["a", "b"]);
    expect(moveEntry(["a", "b"], 1, 1)).toEqual(["a", "b"]);
  });
});

describe("levels", () => {
  it("picks the fields of a level and names the levels of a field", () => {
    expect(fieldsOnLevel(project, 0).map((f) => f.id)).toEqual(["ctx"]);
    expect(fieldsOnLevel(project, 3).map((f) => f.id)).toEqual(["due", "ctx"]);
    expect(fieldLevelsLabel(project.fields[0], project.levels)).toBe("Deliverable, Task");
    expect(fieldLevelsLabel(project.fields[1], project.levels)).toBe("Every level");
  });
});
