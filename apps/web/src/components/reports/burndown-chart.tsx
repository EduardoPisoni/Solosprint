"use client";

import { useState, type KeyboardEvent, type PointerEvent } from "react";
import { formatAmount, labelIndexes, niceTicks, type BurndownPoint, type Unit } from "@/lib/reports";
import { formatDay } from "@/lib/sprints";
import { CHART_HEIGHT, ChartTable, ChartTooltip, Legend, YGrid, markColor, useWidth, type LegendEntry } from "./chart-parts";

const MARGIN = { top: 16, bottom: 28, left: 40 };
/** Room on the right for the end labels, on charts wide enough for them. */
const LABEL_ROOM = 104;
const NARROW = 480;

const series = {
  remaining: { label: "Remaining", color: markColor.focus },
  scope: { label: "Scope", color: markColor.context },
  ideal: { label: "Ideal", color: markColor.reference },
} as const;

const legend: LegendEntry[] = [
  { ...series.remaining, mark: "line" },
  { ...series.scope, mark: "line" },
  { ...series.ideal, mark: "line", thin: true },
];

/**
 * Remaining work per day against the sprint's scope and an ideal line.
 * Scope is drawn on its own so that work added mid-sprint shows as a step
 * instead of hiding inside remaining (ADR-0005).
 */
export function BurndownChart({ points, unit, sprintName }: { points: readonly BurndownPoint[]; unit: Unit; sprintName: string }) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [active, setActive] = useState<number | null>(null);

  const n = points.length;
  const lastKnown = points.findLastIndex((p) => p.remaining !== null);
  const narrow = width < NARROW;
  const right = width - (narrow ? 16 : LABEL_ROOM);
  const bottom = CHART_HEIGHT - MARGIN.bottom;
  const max = Math.max(0, ...points.flatMap((p) => [p.scope ?? 0, p.ideal ?? 0]));
  const ticks = niceTicks(max);
  const top = ticks[ticks.length - 1];

  const step = n > 1 ? (right - MARGIN.left) / (n - 1) : 0;
  const x = (i: number) => (n > 1 ? MARGIN.left + i * step : (MARGIN.left + right) / 2);
  const y = (v: number) => bottom - (v / top) * (bottom - MARGIN.top);

  const path = (pick: (p: BurndownPoint) => number | null) =>
    points
      .map((p, i) => [i, pick(p)] as const)
      .filter((pair): pair is readonly [number, number] => pair[1] !== null)
      .map(([i, v], k) => `${k === 0 ? "M" : "L"}${x(i)},${y(v)}`)
      .join("");

  const amount = (v: number | null) => (v === null ? "–" : formatAmount(v, unit));
  const summary =
    lastKnown < 0
      ? `Burndown of ${sprintName}: no days yet.`
      : `Burndown of ${sprintName}: ${amount(points[lastKnown].remaining)} remaining of ${amount(points[lastKnown].scope)} on ${formatDay(points[lastKnown].date)}.`;

  function pick(clientX: number, target: Element) {
    const box = target.getBoundingClientRect();
    const i = n > 1 ? Math.round((clientX - box.left - MARGIN.left) / step) : 0;
    setActive(Math.min(Math.max(i, 0), n - 1));
  }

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
    setActive((i) => Math.min(Math.max(move(i ?? Math.max(lastKnown, 0)), 0), n - 1));
  }

  const end = lastKnown >= 0 ? points[lastKnown] : null;
  // End labels name the lines where they stop; when they would touch,
  // only the remaining line's label is kept and the legend does the rest.
  const endLabels =
    !narrow && end && end.remaining !== null && end.scope !== null
      ? Math.abs(y(end.remaining) - y(end.scope)) < 16
        ? [{ ...series.remaining, v: end.remaining }]
        : [
            { ...series.remaining, v: end.remaining },
            { ...series.scope, v: end.scope },
          ]
      : [];
  const labels = labelIndexes(n, Math.max(2, Math.floor((right - MARGIN.left) / 64)));
  const shown = active !== null ? points[active] : null;

  return (
    <figure className="flex flex-col gap-3">
      <Legend entries={legend} />
      <div ref={ref} className="relative" style={{ height: CHART_HEIGHT }}>
        {width > 0 && (
          <svg width={width} height={CHART_HEIGHT} className="block overflow-visible">
            <YGrid ticks={ticks} y={y} left={MARGIN.left} right={right} />
            <g aria-hidden="true">
              {labels.map((i) => (
                <text key={i} x={x(i)} y={CHART_HEIGHT - 8} textAnchor="middle" className="fill-ink-muted text-label">
                  {formatDay(points[i].date)}
                </text>
              ))}
              {active !== null && (
                <line x1={x(active)} x2={x(active)} y1={MARGIN.top} y2={bottom} stroke={markColor.reference} strokeWidth="1" />
              )}
              <path d={path((p) => p.ideal)} fill="none" stroke={series.ideal.color} strokeWidth="1.5" strokeLinecap="round" />
              <path d={path((p) => p.scope)} fill="none" stroke={series.scope.color} strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
              <path
                d={path((p) => p.remaining)}
                fill="none"
                stroke={series.remaining.color}
                strokeWidth="2"
                strokeLinejoin="round"
                strokeLinecap="round"
              />
              {end && end.remaining !== null && (
                <circle cx={x(lastKnown)} cy={y(end.remaining)} r="4" fill={series.remaining.color} stroke={markColor.surface} strokeWidth="2" />
              )}
              {shown && active !== lastKnown && shown.remaining !== null && (
                <circle cx={x(active!)} cy={y(shown.remaining)} r="4" fill={series.remaining.color} stroke={markColor.surface} strokeWidth="2" />
              )}
              {endLabels.map((l) => (
                <text key={l.label} x={x(lastKnown) + 10} y={y(l.v)} dy="0.32em" className="fill-ink text-small">
                  <tspan className="font-medium">{formatAmount(l.v, unit)}</tspan>
                  <tspan className="fill-ink-muted"> {l.label.toLowerCase()}</tspan>
                </text>
              ))}
            </g>
            {/* The hit area: the whole plot, so the pointer only has to be near a day. */}
            <rect
              x={0}
              y={0}
              width={width}
              height={CHART_HEIGHT}
              fill="transparent"
              tabIndex={0}
              role="img"
              aria-label={`${summary} Use the arrow keys to read each day.`}
              className="rounded-md outline-none focus-visible:outline-2 focus-visible:outline-brand"
              onPointerMove={(e: PointerEvent<SVGRectElement>) => pick(e.clientX, e.currentTarget)}
              onPointerLeave={() => setActive(null)}
              onFocus={() => setActive(Math.max(lastKnown, 0))}
              onBlur={() => setActive(null)}
              onKeyDown={onKeyDown}
            />
          </svg>
        )}
        {shown && (
          <ChartTooltip
            x={x(active!)}
            width={width}
            title={formatDay(shown.date)}
            rows={
              shown.remaining === null
                ? [{ ...series.ideal, value: amount(shown.ideal) }]
                : [
                    { ...series.remaining, value: amount(shown.remaining) },
                    { ...series.scope, value: amount(shown.scope) },
                    { label: "Done", color: markColor.done, value: amount(shown.done) },
                    { ...series.ideal, value: amount(shown.ideal) },
                  ]
            }
          />
        )}
      </div>
      <figcaption className="sr-only">{summary}</figcaption>
      <ChartTable
        caption={`Burndown of ${sprintName}, per day`}
        columns={["Day", "Remaining", "Scope", "Done", "Ideal"]}
        rows={points.map((p) => [formatDay(p.date), amount(p.remaining), amount(p.scope), amount(p.done), amount(p.ideal)])}
      />
    </figure>
  );
}
