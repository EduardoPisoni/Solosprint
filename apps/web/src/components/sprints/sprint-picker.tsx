"use client";

import { Select } from "@/components/ui";
import type { Schemas } from "@/lib/api";
import { sprintStatus, statusLabel } from "@/lib/sprints";

type Sprint = Schemas["Sprint"];

/** Picks one of the project's sprints, latest first, each with its status. */
export function SprintPicker({
  sprints,
  today,
  value,
  onChange,
}: {
  sprints: readonly Sprint[];
  today: string;
  value: string;
  onChange: (id: string) => void;
}) {
  // Latest first: the sprints worth switching to are at the top.
  const sorted = [...sprints].sort((a, b) => (a.startDate > b.startDate ? -1 : 1));
  return (
    <div className="w-56">
      <Select aria-label="Sprint" value={value} onChange={(e) => onChange(e.target.value)}>
        {sorted.map((s) => (
          <option key={s.id} value={s.id}>
            {`${s.name} · ${statusLabel[sprintStatus(s, today)]}`}
          </option>
        ))}
      </Select>
    </div>
  );
}
