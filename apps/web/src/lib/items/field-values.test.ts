import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import { changedFieldValues, fieldInputsFrom, newFieldValues, parseFieldInput, validateFieldInputs } from "./field-values";
import { createItemBody, itemFormFrom, newItemForm, updateItemBody, validateItemForm } from "./form";
import { workItem } from "./test-data";

const note: Schemas["Field"] = { id: "note", name: "Note", type: "text" };
const cost: Schemas["Field"] = { id: "cost", name: "Cost", type: "number" };
const due: Schemas["Field"] = { id: "due", name: "Due", type: "date" };
const urgent: Schemas["Field"] = { id: "urgent", name: "Urgent", type: "checkbox" };
const context: Schemas["Field"] = { id: "ctx", name: "Context", type: "select", options: [{ id: "home", name: "Home" }] };
const fields = [note, cost, due, urgent, context];

describe("parseFieldInput", () => {
  it("reads each type", () => {
    expect(parseFieldInput(note, " call first ")).toBe("call first");
    expect(parseFieldInput(cost, "-2,5")).toBe(-2.5);
    expect(parseFieldInput(due, "2027-01-15")).toBe("2027-01-15");
    expect(parseFieldInput(urgent, "true")).toBe(true);
    expect(parseFieldInput(urgent, "")).toBe(false);
    expect(parseFieldInput(context, "home")).toBe("home");
  });

  it("is null when blank and undefined when invalid", () => {
    for (const f of [note, cost, due, context]) expect(parseFieldInput(f, " ")).toBeNull();
    expect(parseFieldInput(cost, "two")).toBeUndefined();
    expect(parseFieldInput(due, "2027-02-30")).toBeUndefined();
    expect(parseFieldInput(note, "x".repeat(501))).toBeUndefined();
  });
});

describe("validateFieldInputs", () => {
  it("keys errors like the API, for the given fields only", () => {
    expect(validateFieldInputs(fields, { cost: "two" })).toEqual({ "fields.cost": "must be a number" });
    expect(validateFieldInputs([note], { cost: "two" })).toEqual({});
  });
});

describe("newFieldValues", () => {
  it("sends only what was filled in", () => {
    expect(newFieldValues(fields, {})).toBeUndefined();
    expect(newFieldValues(fields, { note: " ", cost: "0", urgent: "true", gone: "x" })).toEqual({ cost: 0, urgent: true });
  });
});

describe("changedFieldValues", () => {
  const saved = { note: "call first", cost: 3, urgent: true, ctx: "home" };

  it("is undefined when nothing changed", () => {
    expect(changedFieldValues(fields, saved, fieldInputsFrom(saved))).toBeUndefined();
    expect(changedFieldValues(fields, { urgent: false }, fieldInputsFrom({ urgent: false }))).toBeUndefined();
    expect(changedFieldValues(fields, {}, {})).toBeUndefined();
  });

  it("sets, clears and unchecks", () => {
    expect(changedFieldValues(fields, saved, { note: "call first", cost: "", urgent: "", ctx: "", due: "2027-01-15" })).toEqual({
      cost: null,
      due: "2027-01-15",
      urgent: false,
      ctx: null,
    });
  });
});

describe("the item form with custom fields", () => {
  it("carries them through checks and bodies", () => {
    const form = { ...newItemForm(3), title: "Dentist", fields: { cost: "two" } };
    expect(validateItemForm(form, [cost])).toEqual({ "fields.cost": "must be a number" });
    expect(createItemBody({ ...form, fields: { cost: "2" } }, [cost])).toEqual({ level: 3, title: "Dentist", fields: { cost: 2 } });

    const item = workItem({ id: "a", fields: { cost: 2 } });
    expect(updateItemBody(item, itemFormFrom(item), [cost])).toBeNull();
    expect(updateItemBody(item, { ...itemFormFrom(item), fields: { cost: "" } }, [cost])).toEqual({ fields: { cost: null } });
    // A field the form does not show is not sent.
    expect(updateItemBody(item, { ...itemFormFrom(item), fields: { cost: "" } }, [])).toBeNull();
  });
});
