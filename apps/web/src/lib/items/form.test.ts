import { describe, expect, it } from "vitest";
import { createItemBody, itemFormFrom, newItemForm, parseEstimate, updateItemBody, validateItemForm } from "./form";
import { workItem } from "./test-data";

describe("parseEstimate", () => {
  it("reads numbers, with a comma or a point", () => {
    expect(parseEstimate("3")).toBe(3);
    expect(parseEstimate(" 0,5 ")).toBe(0.5);
    expect(parseEstimate("0")).toBe(0);
  });

  it("is null when empty and undefined when invalid", () => {
    expect(parseEstimate("  ")).toBeNull();
    expect(parseEstimate("-1")).toBeUndefined();
    expect(parseEstimate("two")).toBeUndefined();
  });
});

describe("validateItemForm", () => {
  it("accepts a title alone", () => {
    expect(validateItemForm({ ...newItemForm(3), title: "Book the dentist" })).toEqual({});
  });

  it("names each invalid field like the API does", () => {
    expect(validateItemForm({ ...newItemForm(3), title: " ", estimate: "-2" })).toEqual({
      title: "is required",
      estimate: "must be a number of 0 or more",
    });
    expect(validateItemForm({ ...newItemForm(3), title: "x".repeat(201) }).title).toBe("must be at most 200 characters");
  });
});

describe("createItemBody", () => {
  it("sends only what was filled in", () => {
    expect(createItemBody({ ...newItemForm(3), title: " Book the dentist " })).toEqual({ level: 3, title: "Book the dentist" });
  });

  it("sends parent, estimate, description and column when given", () => {
    expect(
      createItemBody({ level: 2, title: "Plan", description: "Notes", estimate: "2", parentId: "g", columnId: "c2", sprintId: "s1", fields: {} }),
    ).toEqual({ level: 2, title: "Plan", description: "Notes", estimate: 2, parentId: "g", columnId: "c2", sprintId: "s1" });
  });
});

describe("updateItemBody", () => {
  const item = workItem({ id: "a", level: 3, parentId: "g", ancestors: ["g"], estimate: 2 });

  it("is null when nothing changed", () => {
    expect(updateItemBody(item, itemFormFrom(item))).toBeNull();
  });

  it("sends only the fields that changed", () => {
    expect(updateItemBody(item, { ...itemFormFrom(item), title: "New", estimate: "" })).toEqual({ title: "New", estimate: null });
  });

  it("sends parentId null to make the item a root", () => {
    expect(updateItemBody(item, { ...itemFormFrom(item), parentId: "" })).toEqual({ parentId: null });
  });

  it("plans into a sprint, and sends sprintId null to take the item out", () => {
    expect(updateItemBody(item, { ...itemFormFrom(item), sprintId: "s1" })).toEqual({ sprintId: "s1" });
    const planned = workItem({ id: "b", sprintId: "s1" });
    expect(updateItemBody(planned, { ...itemFormFrom(planned), sprintId: "" })).toEqual({ sprintId: null });
  });

  it("sends a new column", () => {
    expect(updateItemBody(item, { ...itemFormFrom(item), columnId: "c3" })).toEqual({ columnId: "c3" });
  });
});
