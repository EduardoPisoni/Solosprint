// Sprints for unit tests.
import type { Schemas } from "@/lib/api";

export function sprint(overrides: Partial<Schemas["Sprint"]> & { id: string }): Schemas["Sprint"] {
  return {
    projectId: "6650f0c2a1b2c3d4e5f60718",
    name: `Sprint ${overrides.id}`,
    goal: "",
    startDate: "2027-01-04",
    endDate: "2027-01-10",
    version: 1,
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-01T10:00:00Z",
    ...overrides,
  };
}
