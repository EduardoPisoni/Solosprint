// Sprint dates without React. Dates are calendar days as the API sends
// them, "YYYY-MM-DD"; as strings they compare in date order. Arithmetic
// runs on UTC midnights, so no time zone or DST change can shift a day.
import type { Schemas } from "@/lib/api";

type Sprint = Schemas["Sprint"];

/** The longest sprint the API accepts, both ends included. */
export const MAX_SPRINT_DAYS = 92;
/** Length of a suggested sprint: one week. */
export const DEFAULT_SPRINT_DAYS = 7;

const DAY_MS = 86_400_000;
const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

/** The calendar day of `now` where the user is, as YYYY-MM-DD. */
export function localDate(now: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/** UTC midnight of a YYYY-MM-DD day, or NaN when it is not a real day. */
function toTime(date: string): number {
  if (!ISO_DATE.test(date)) return NaN;
  const time = Date.parse(`${date}T00:00:00Z`);
  // Date.parse rolls 2027-02-30 over to March; the round trip catches it.
  return Number.isNaN(time) || new Date(time).toISOString().slice(0, 10) !== date ? NaN : time;
}

export function isValidDate(date: string): boolean {
  return !Number.isNaN(toTime(date));
}

export function addDays(date: string, days: number): string {
  return new Date(toTime(date) + days * DAY_MS).toISOString().slice(0, 10);
}

/** Days from start to end, both included: 1 for a one-day sprint. */
export function lengthInDays(start: string, end: string): number {
  return Math.round((toTime(end) - toTime(start)) / DAY_MS) + 1;
}

/** 0 for Sunday to 6 for Saturday. */
function weekday(date: string): number {
  return new Date(toTime(date)).getUTCDay();
}

export type SprintStatus = "planned" | "active" | "finished";

export function sprintStatus(sprint: Pick<Sprint, "startDate" | "endDate">, today: string): SprintStatus {
  if (today < sprint.startDate) return "planned";
  if (today > sprint.endDate) return "finished";
  return "active";
}

export const statusLabel: Record<SprintStatus, string> = {
  planned: "Planned",
  active: "Active",
  finished: "Finished",
};

export type SprintGroups = { active: Sprint[]; planned: Sprint[]; finished: Sprint[] };

/**
 * Sprints by status: the active one (sprints cannot overlap, so at most
 * one), the planned ones soonest first, the finished ones latest first.
 */
export function groupSprints(sprints: readonly Sprint[], today: string): SprintGroups {
  const sorted = [...sprints].sort((a, b) => (a.startDate < b.startDate ? -1 : a.startDate > b.startDate ? 1 : 0));
  const groups: SprintGroups = { active: [], planned: [], finished: [] };
  for (const sprint of sorted) groups[sprintStatus(sprint, today)].push(sprint);
  groups.finished.reverse();
  return groups;
}

/**
 * The sprint that unfinished work of `sprint` naturally moves to: the
 * active one if `sprint` is not it, otherwise the next planned one.
 */
export function nextSprint(sprints: readonly Sprint[], sprint: Sprint, today: string): Sprint | undefined {
  const { active, planned } = groupSprints(sprints, today);
  return [...active, ...planned].find((s) => s.id !== sprint.id && s.startDate > sprint.startDate);
}

/**
 * Dates and name for a new sprint: a week starting the day after the last
 * sprint ends, or on the next Monday (today, if it is one) when there are
 * no sprints or the last one is over.
 */
export function suggestSprint(
  sprints: readonly Sprint[],
  today: string,
): { name: string; startDate: string; endDate: string } {
  const lastEnd = sprints.reduce<string | undefined>((last, s) => (!last || s.endDate > last ? s.endDate : last), undefined);
  let start = lastEnd && lastEnd >= today ? addDays(lastEnd, 1) : today;
  if (!lastEnd || lastEnd < today) start = addDays(start, (8 - weekday(start)) % 7);
  return { name: `Sprint ${sprints.length + 1}`, startDate: start, endDate: addDays(start, DEFAULT_SPRINT_DAYS - 1) };
}

/** The sprint that shares a day with start..end, other than `exceptId`. */
export function overlappingSprint(
  sprints: readonly Sprint[],
  start: string,
  end: string,
  exceptId?: string,
): Sprint | undefined {
  return sprints.find((s) => s.id !== exceptId && s.startDate <= end && s.endDate >= start);
}

const dayFormat = new Intl.DateTimeFormat("en", { month: "short", day: "numeric", timeZone: "UTC" });
const dayYearFormat = new Intl.DateTimeFormat("en", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });

/** "Jan 4 – 10, 2027", "Dec 28, 2026 – Jan 3, 2027". */
export function formatRange(start: string, end: string): string {
  return dayYearFormat.formatRange(new Date(toTime(start)), new Date(toTime(end)));
}

/** "Jan 4". */
export function formatDay(date: string): string {
  return dayFormat.format(new Date(toTime(date)));
}

/** Where an active sprint is: "Day 3 of 7 · 5 days left". */
export function progressLabel(sprint: Pick<Sprint, "startDate" | "endDate">, today: string): string {
  const total = lengthInDays(sprint.startDate, sprint.endDate);
  const day = lengthInDays(sprint.startDate, today);
  const left = total - day;
  const rest = left === 0 ? "last day" : left === 1 ? "1 day left" : `${left} days left`;
  return `Day ${day} of ${total} · ${rest}`;
}
