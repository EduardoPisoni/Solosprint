import { describe, expect, it } from "vitest";
import { sprint } from "@/lib/sprints/test-data";
import { reportSprint } from "./sprint";

const old = sprint({ id: "old", startDate: "2026-12-21", endDate: "2026-12-27" });
const last = sprint({ id: "last", startDate: "2026-12-28", endDate: "2027-01-03" });
const now = sprint({ id: "now", startDate: "2027-01-04", endDate: "2027-01-10" });
const next = sprint({ id: "next", startDate: "2027-01-11", endDate: "2027-01-17" });
const later = sprint({ id: "later", startDate: "2027-01-18", endDate: "2027-01-24" });

describe("reportSprint", () => {
  it("opens on the sprint asked for", () => {
    expect(reportSprint([old, now, next], "2027-01-05", "old")?.id).toBe("old");
  });

  it("falls back to the active sprint", () => {
    expect(reportSprint([old, now, next], "2027-01-05", "gone")?.id).toBe("now");
  });

  it("prefers the latest finished sprint to a planned one", () => {
    expect(reportSprint([later, old, last, next], "2027-01-05")?.id).toBe("last");
  });

  it("takes the next planned sprint when none has run", () => {
    expect(reportSprint([later, next], "2027-01-05")?.id).toBe("next");
    expect(reportSprint([], "2027-01-05")).toBeUndefined();
  });
});
