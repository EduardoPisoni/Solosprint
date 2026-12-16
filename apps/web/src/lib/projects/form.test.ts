import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import {
  createProjectBody,
  emptyProjectForm,
  normalizeKey,
  projectFormFrom,
  suggestKey,
  updateProjectBody,
  validateProjectForm,
} from "./form";

const project: Schemas["Project"] = {
  id: "6650f0c2a1b2c3d4e5f60718",
  key: "LIFE",
  name: "Personal goals 2027",
  levels: ["Goal", "Project", "Deliverable", "Task"],
  columns: [],
  rules: { wipLimits: "warn", parentFollowsChildren: false, estimateBeforeStart: false },
  fields: [],
  version: 3,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
};

describe("normalizeKey", () => {
  it("keeps letters only, upper-cased", () => {
    expect(normalizeKey("li-fe 2")).toBe("LIFE");
  });
});

describe("suggestKey", () => {
  it("uses initials of a multi-word name", () => {
    expect(suggestKey("Personal goals 2027")).toBe("PG");
  });

  it("uses the start of a single word", () => {
    expect(suggestKey("Fitness")).toBe("FITN");
  });

  it("suggests nothing shorter than a valid key", () => {
    expect(suggestKey("a 2027")).toBe("");
    expect(suggestKey("Go 2027")).toBe("GO");
  });

  it("is empty for an empty name", () => {
    expect(suggestKey("   ")).toBe("");
  });
});

describe("validateProjectForm", () => {
  it("accepts a valid form", () => {
    expect(validateProjectForm({ ...emptyProjectForm(), key: "LIFE", name: "Life" }, "create")).toEqual({});
  });

  it("names each invalid field like the API does", () => {
    const errors = validateProjectForm({ key: "L", name: "  ", levels: ["Goal", "", "x".repeat(41), "Task"] }, "create");
    expect(errors).toEqual({
      key: "must be 2 to 10 letters",
      name: "is required",
      "levels[1]": "is required",
      "levels[2]": "must be at most 40 characters",
    });
  });

  it("does not check the key when editing", () => {
    expect(validateProjectForm({ ...projectFormFrom(project), key: "" }, "edit")).toEqual({});
  });
});

describe("createProjectBody", () => {
  it("trims and normalizes", () => {
    expect(createProjectBody({ key: "life", name: " Life ", levels: [" Goal", "Project ", "Deliverable", "Task"] })).toEqual({
      key: "LIFE",
      name: "Life",
      levels: ["Goal", "Project", "Deliverable", "Task"],
    });
  });
});

describe("updateProjectBody", () => {
  it("is null when nothing changed", () => {
    expect(updateProjectBody(project, { ...projectFormFrom(project), name: " Personal goals 2027 " })).toBeNull();
  });

  it("sends only the fields that changed", () => {
    expect(updateProjectBody(project, { ...projectFormFrom(project), name: "Goals" })).toEqual({ name: "Goals" });
    const levels = ["Goal", "Project", "Milestone", "Task"];
    expect(updateProjectBody(project, { ...projectFormFrom(project), levels })).toEqual({ levels });
  });
});
