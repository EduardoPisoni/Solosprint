"use client";

import { useState, type KeyboardEvent } from "react";
import type { Schemas } from "@/lib/api";
import { formatAmount, niceTicks, velocityOf, type Unit } from "@/lib/reports";
import { formatRange } from "@/lib/sprints";
import { CHART_HEIGHT, ChartTable, ChartTooltip, Legend, YGrid, markColor, useWidth, type LegendEntry } from "./chart-parts";

type SprintVelocity = Schemas["SprintVelocity"];

const MARGIN = { top: 24, right: 8, bottom: 28, left: 40 };
const BAR = 24;
const GAP = 2;

const series = {
  committed: { label: "Committed", color: markColor.reference },
  completed: { label: "Completed", color: markColor.done },
} as const;

const legend: LegendEntry[] = [
  { ...series.committed, mark: "bar" },
  { ...series.completed, mark: "bar" },
];

/** A column with a rounded data end and a square foot on the baseline. */
function columnPath(x: number, y: number, width: number, height: number): string {
  const r = Math.min(4, width / 2, height);
  return `M${x},${y + height}V${y + r}Q${x},${y} ${x + r},${y}H${x + width - r}Q${x + width},${y} ${x + width},${y + r}V${y + height}Z`;
}

/** Committed and completed per finished sprint, oldest on the left. */
export function VelocityChart({ sprints, unit }: { sprints: readonly SprintVelocity[]; unit: Unit }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [active, setActive] = useState<number | null>(null);

  const n = sprints.length;
  const values = sprints.map((s) => velocityOf(s, unit));
  const right = width - MARGIN.right;
  const bottom = CHART_HEIGHT - MARGIN.bottom;
  const ticks = niceTicks(Math.max(0, ...values.flatMap((v) => [v.committed, v.completed])));
  const top = ticks[ticks.length - 1];
  const band = n > 0 ? (right - MARGIN.left) / n : 0;
  const bar = Math.max(4, Math.min(BAR, (band - GAP) / 2 - 8));
  const y = (v: number) => bottom - (v / top) * (bottom - MARGIN.top);
  const center = (i: number) => MARGIN.left + band * (i + 0.5);
  // Names that do not fit their band are cut; the tooltip and table have them whole.
  const maxChars = Math.max(3, Math.floor(band / 7));
  const short = (name: string) => (name.length > maxChars ? `${name.slice(0, maxChars - 1)}…` : name);

  function onKeyDown(e: KeyboardEvent) {
    const moves: Record<string, (i: number) => number> = {
      ArrowLeft: (i) => i - 1,
      ArrowRight: (i) => i + 1,
      Home: () => 0,
      End: () => n - 1,
    };
    const move = moves[e.key];
    if (!move) return;
    e.preventDefault();
    setActive((i) => Math.min(Math.max(move(i ?? n - 1), 0), n - 1));
  }

  const summary = `Velocity of the last ${n} finished sprints: ${sprints
    .map((s, i) => `${s.name} completed ${formatAmount(values[i].completed, unit)} of ${formatAmount(values[i].committed, unit)}`)
    .join("; ")}.`;
  const shown = active !== null ? sprints[active] : null;

  return (
    <figure className="flex flex-col gap-3">
      <Legend entries={legend} />
      <div ref={ref} className="relative" style={{ height: CHART_HEIGHT }}>
        {width > 0 && (
          <svg
            width={width}
            height={CHART_HEIGHT}
            className="block rounded-md outline-none focus-visible:outline-2 focus-visible:outline-brand"
            tabIndex={0}
            role="img"
            aria-label={`${summary} Use the arrow keys to read each sprint.`}
            onFocus={() => setActive(n - 1)}
            onBlur={() => setActive(null)}
            onKeyDown={onKeyDown}
          >
            <YGrid ticks={ticks} y={y} left={MARGIN.left} right={right} />
            <g aria-hidden="true">
              {sprints.map((s, i) => {
                const { committed, completed } = values[i];
                const dim = active !== null && active !== i;
                const left = center(i) - bar - GAP / 2;
                return (
                  <g key={s.sprintId} opacity={dim ? 0.45 : 1} className="transition-opacity duration-[120ms]">
                    {committed > 0 && (
                      <path d={columnPath(left, y(committed), bar, bottom - y(committed))} fill={series.committed.color} />
                    )}
                    {completed > 0 && (
                      <path d={columnPath(left + bar + GAP, y(completed), bar, bottom - y(completed))} fill={series.completed.color} />
                    )}
                    {/* The completed value on its cap: the one number each sprint is read for. */}
                    <text
                      x={left + bar + GAP + bar / 2}
                      y={y(completed) - 6}
                      textAnchor="middle"
                      className="fill-ink text-label tabular-nums"
                    >
                      {Math.round(completed * 100) / 100}
                    </text>
                    <text x={center(i)} y={CHART_HEIGHT - 8} textAnchor="middle" className="fill-ink-muted text-label">
                      {short(s.name)}
                    </text>
                    {/* The hit area: the sprint's whole band. */}
                    <rect
                      x={center(i) - band / 2}
                      y={0}
                      width={band}
                      height={CHART_HEIGHT}
                      fill="transparent"
                      onPointerEnter={() => setActive(i)}
                      onPointerLeave={() => setActive(null)}
                    />
                  </g>
                );
              })}
            </g>
          </svg>
        )}
        {shown && (
          <ChartTooltip
            x={center(active!)}
            width={width}
            title={`${shown.name} · ${formatRange(shown.startDate, shown.endDate)}`}
            rows={[
              { ...series.completed, value: formatAmount(values[active!].completed, unit) },
              { ...series.committed, value: formatAmount(values[active!].committed, unit) },
            ]}
          />
        )}
      </div>
      <figcaption className="sr-only">{summary}</figcaption>
      <ChartTable
        caption="Velocity per finished sprint"
        columns={["Sprint", "Committed", "Completed"]}
        rows={sprints.map((s, i) => [
          `${s.name} (${formatRange(s.startDate, s.endDate)})`,
          formatAmount(values[i].committed, unit),
          formatAmount(values[i].completed, unit),
        ])}
      />
    </figure>
  );
}
