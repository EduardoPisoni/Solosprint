"use client";

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { cx } from "@/lib/cx";

/** Chart height, plot and axes included. */
export const CHART_HEIGHT = 260;

/**
 * Colours of the marks, by the job they do. Each is a token, so dark mode
 * gets its own step. Text never wears them; the line or swatch beside it
 * carries the identity.
 */
export const markColor = {
  /** The one series a chart is about. */
  focus: "var(--color-brand)",
  /** Work done. */
  done: "var(--color-flow)",
  /** Context the focus series is read against. */
  context: "var(--color-ink-muted)",
  /** A reference, such as the ideal line. */
  reference: "var(--color-line-strong)",
  grid: "var(--color-line)",
  surface: "var(--color-surface-raised)",
} as const;

/**
 * Measures an element's width, so the chart draws at its real size and its
 * text stays at its real size too. Zero until measured.
 */
export function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    setWidth(el.getBoundingClientRect().width);
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  return [ref, width] as const;
}

/** A legend entry: a short line for a line series, a square for bars. */
export type LegendEntry = { label: string; color: string; mark: "line" | "bar"; thin?: boolean };

export function Legend({ entries }: { entries: readonly LegendEntry[] }) {
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-small text-ink-muted">
      {entries.map((e) => (
        <li key={e.label} className="flex items-center gap-1.5">
          <svg width="16" height="10" aria-hidden="true">
            {e.mark === "line" ? (
              <line x1="1" x2="15" y1="5" y2="5" stroke={e.color} strokeWidth={e.thin ? 1.5 : 2} strokeLinecap="round" />
            ) : (
              <rect x="3" y="0" width="10" height="10" rx="2" fill={e.color} />
            )}
          </svg>
          {e.label}
        </li>
      ))}
    </ul>
  );
}

/** One line of a tooltip: the value first and strong, the series after. */
export type TooltipRow = { label: string; value: string; color: string };

/**
 * The readout for the hovered or focused point, placed above the chart at
 * `x` and kept inside its width. Screen readers hear it as it changes.
 */
export function ChartTooltip({
  x,
  width,
  title,
  rows,
}: {
  x: number;
  width: number;
  title: string;
  rows: readonly TooltipRow[];
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [box, setBox] = useState(0);
  useLayoutEffect(() => setBox(ref.current?.offsetWidth ?? 0), [title, rows]);
  const left = Math.min(Math.max(x - box / 2, 0), Math.max(width - box, 0));

  return (
    <div
      ref={ref}
      role="status"
      className="pointer-events-none absolute top-0 z-10 flex min-w-36 flex-col gap-1 rounded-md border border-line bg-surface-raised px-3 py-2 shadow-sm"
      style={{ left }}
    >
      <span className="text-label text-ink-muted">{title}</span>
      {rows.map((r) => (
        <span key={r.label} className="flex items-center gap-2 text-small">
          <svg width="12" height="4" aria-hidden="true">
            <line x1="1" x2="11" y1="2" y2="2" stroke={r.color} strokeWidth="2" strokeLinecap="round" />
          </svg>
          <span className="font-medium text-ink tabular-nums">{r.value}</span>
          <span className="text-ink-muted">{r.label}</span>
        </span>
      ))}
    </div>
  );
}

/** The chart's numbers as a table, behind a disclosure: nothing is only in the picture. */
export function ChartTable({
  caption,
  columns,
  rows,
}: {
  caption: string;
  columns: readonly string[];
  rows: readonly (readonly ReactNode[])[];
}) {
  return (
    <details className="text-small">
      <summary className="w-fit cursor-pointer rounded-sm text-ink-muted hover:text-ink">Show as table</summary>
      <div className="mt-2 overflow-x-auto">
        <table className="w-full border-collapse text-left">
          <caption className="sr-only">{caption}</caption>
          <thead>
            <tr>
              {columns.map((c, i) => (
                <th key={c} scope="col" className={cx("border-b border-line py-1.5 pr-4 font-medium text-ink", i > 0 && "text-right")}>
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((cells, r) => (
              <tr key={r}>
                {cells.map((cell, i) =>
                  i === 0 ? (
                    <th key={i} scope="row" className="border-b border-line py-1.5 pr-4 font-normal text-ink">
                      {cell}
                    </th>
                  ) : (
                    <td key={i} className="border-b border-line py-1.5 pr-4 text-right text-ink tabular-nums">
                      {cell}
                    </td>
                  ),
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </details>
  );
}

/** The y axis: hairline gridlines at each tick, with its value on the left. */
export function YGrid({
  ticks,
  y,
  left,
  right,
  format = String,
}: {
  ticks: readonly number[];
  y: (v: number) => number;
  left: number;
  right: number;
  format?: (v: number) => string;
}) {
  return (
    <g aria-hidden="true">
      {ticks.map((t) => (
        <g key={t}>
          <line x1={left} x2={right} y1={y(t)} y2={y(t)} stroke={markColor.grid} strokeWidth="1" shapeRendering="crispEdges" />
          <text x={left - 8} y={y(t)} dy="0.32em" textAnchor="end" className="fill-ink-muted text-label tabular-nums">
            {format(t)}
          </text>
        </g>
      ))}
    </g>
  );
}
