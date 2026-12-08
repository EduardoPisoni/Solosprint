// The sprint form, without React: values as the inputs hold them, the
// checks the API also makes, and the request bodies.
import type { Schemas } from "@/lib/api";
import { MAX_SPRINT_DAYS, formatRange, isValidDate, lengthInDays, overlappingSprint } from "./dates";

type Sprint = Schemas["Sprint"];

export const MAX_SPRINT_NAME = 100;
export const MAX_SPRINT_GOAL = 500;

export type SprintFormValues = { name: string; goal: string; startDate: string; endDate: string };
export type SprintFormErrors = Record<string, string>;

export function sprintFormFrom(sprint: Sprint): SprintFormValues {
  return { name: sprint.name, goal: sprint.goal, startDate: sprint.startDate, endDate: sprint.endDate };
}

/**
 * The API's rules, checked before sending, including overlap with the
 * other sprints on screen. `editingId` is the sprint being edited, which
 * cannot overlap itself.
 */
export function validateSprintForm(
  values: SprintFormValues,
  sprints: readonly Sprint[],
  editingId?: string,
): SprintFormErrors {
  const errors: SprintFormErrors = {};
  const name = values.name.trim();
  if (!name) errors.name = "is required";
  else if (name.length > MAX_SPRINT_NAME) errors.name = `must be at most ${MAX_SPRINT_NAME} characters`;
  if (values.goal.trim().length > MAX_SPRINT_GOAL) errors.goal = `must be at most ${MAX_SPRINT_GOAL} characters`;

  if (!values.startDate) errors.startDate = "is required";
  else if (!isValidDate(values.startDate)) errors.startDate = "must be a valid date";
  if (!values.endDate) errors.endDate = "is required";
  else if (!isValidDate(values.endDate)) errors.endDate = "must be a valid date";
  if (errors.startDate || errors.endDate) return errors;

  const days = lengthInDays(values.startDate, values.endDate);
  if (days < 1) errors.endDate = "must not be before the start date";
  else if (days > MAX_SPRINT_DAYS) errors.endDate = `must make a sprint of at most ${MAX_SPRINT_DAYS} days`;
  else {
    const other = overlappingSprint(sprints, values.startDate, values.endDate, editingId);
    if (other) errors.endDate = `overlaps ${other.name} (${formatRange(other.startDate, other.endDate)})`;
  }
  return errors;
}

export function createSprintBody(values: SprintFormValues): Schemas["CreateSprint"] {
  const body: Schemas["CreateSprint"] = {
    name: values.name.trim(),
    startDate: values.startDate,
    endDate: values.endDate,
  };
  if (values.goal.trim()) body.goal = values.goal.trim();
  return body;
}

/** Only the fields that changed, or null when nothing did. */
export function updateSprintBody(sprint: Sprint, values: SprintFormValues): Schemas["UpdateSprint"] | null {
  const body: Schemas["UpdateSprint"] = {};
  const name = values.name.trim();
  const goal = values.goal.trim();
  if (name !== sprint.name) body.name = name;
  if (goal !== sprint.goal) body.goal = goal;
  if (values.startDate !== sprint.startDate) body.startDate = values.startDate;
  if (values.endDate !== sprint.endDate) body.endDate = values.endDate;
  return Object.keys(body).length > 0 ? body : null;
}
