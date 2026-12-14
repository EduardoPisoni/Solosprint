// The workflow rules form, without React: values from a project, checks
// that mirror the API's, and the PATCH that saves them. WIP limits live on
// the columns, but they belong with the rule that enforces them, so the
// form edits both.
import type { Schemas } from "@/lib/api";

type Project = Schemas["Project"];
type Rules = Schemas["Rules"];

export const MAX_WIP_LIMIT = 999;

export type RulesFormValues = Rules & {
  /** WIP limit per column id, as typed; empty for no limit. */
  limits: Record<string, string>;
};

export function rulesFormFrom(project: Project): RulesFormValues {
  return {
    ...project.rules,
    limits: Object.fromEntries(project.columns.map((c) => [c.id, c.wipLimit === undefined ? "" : String(c.wipLimit)])),
  };
}

/** A typed limit as the API wants it: a whole number from 1 to 999, null for none, undefined if invalid. */
export function parseWipLimit(raw: string): number | null | undefined {
  const text = raw.trim();
  if (!text) return null;
  const value = Number(text);
  return Number.isInteger(value) && value >= 1 && value <= MAX_WIP_LIMIT ? value : undefined;
}

/** Errors keyed like the API's: columns[i].wipLimit. */
export function validateRulesForm(project: Project, values: RulesFormValues): Record<string, string> {
  const errors: Record<string, string> = {};
  project.columns.forEach((c, i) => {
    if (parseWipLimit(values.limits[c.id] ?? "") === undefined) {
      errors[`columns[${i}].wipLimit`] = `must be a whole number from 1 to ${MAX_WIP_LIMIT}`;
    }
  });
  return errors;
}

/**
 * The changed rules, and the full column list when a limit changed (the
 * API takes columns only as a whole). Null when nothing changed.
 */
export function updateRulesBody(project: Project, values: RulesFormValues): Schemas["UpdateProject"] | null {
  const body: Schemas["UpdateProject"] = {};

  const rules: Schemas["RulesInput"] = {};
  if (values.wipLimits !== project.rules.wipLimits) rules.wipLimits = values.wipLimits;
  if (values.parentFollowsChildren !== project.rules.parentFollowsChildren) {
    rules.parentFollowsChildren = values.parentFollowsChildren;
  }
  if (values.estimateBeforeStart !== project.rules.estimateBeforeStart) {
    rules.estimateBeforeStart = values.estimateBeforeStart;
  }
  if (Object.keys(rules).length > 0) body.rules = rules;

  const columns = project.columns.map((c) => {
    const limit = parseWipLimit(values.limits[c.id] ?? "");
    return { id: c.id, name: c.name, category: c.category, ...(typeof limit === "number" && { wipLimit: limit }) };
  });
  if (columns.some((c, i) => c.wipLimit !== project.columns[i].wipLimit)) body.columns = columns;

  return Object.keys(body).length > 0 ? body : null;
}

/** Each rule in a line, for the project page. */
export function describeRules(project: Project): Array<{ name: string; on: boolean; detail: string }> {
  const limited = project.columns.filter((c) => c.wipLimit !== undefined);
  const limits =
    limited.length === 0 ? "No column has a limit yet." : limited.map((c) => `${c.name}: ${c.wipLimit}`).join(" · ");
  const { rules } = project;
  return [
    {
      name: "WIP limits",
      on: rules.wipLimits === "block",
      detail: `${rules.wipLimits === "block" ? "A full column refuses more cards." : "A full column shows a warning."} ${limits}`,
    },
    {
      name: "Parents follow their children",
      on: rules.parentFollowsChildren,
      detail: "A parent starts when one of its children starts, and is done when all of them are.",
    },
    {
      name: "Estimate before starting",
      on: rules.estimateBeforeStart,
      detail: "An item needs an estimate before it moves to an in-progress or done column.",
    },
  ];
}
