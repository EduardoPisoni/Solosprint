# ADR-0002: Design tokens in JSON, CSS generated and checked in CI

- Status: accepted
- Date: 2026-12-03

## Context

The visual identity (colours in two themes, type, spacing, radius) is
defined once in a design system. The web app needs it as CSS variables and
as Tailwind v4 utilities, and both must stay in step with the source.
Hand-copied values drift.

## Decision

- `design/tokens.json` is the single source of truth.
- `scripts/build-tokens.mjs` (plain Node, no dependencies) generates
  `apps/web/src/styles/tokens.css`: raw CSS variables per theme plus a
  Tailwind `@theme` that maps them to utilities.
- The generated file is committed, so the app builds without a codegen
  step, and CI runs the script with `--check` to fail on drift.
- Dark mode follows the OS by default and can be forced with
  `data-theme` on `<html>`.

## Consequences

- A token change is one JSON edit plus a regenerate, reviewed in one diff.
- Components use semantic names (`bg-surface`, `text-ink-muted`), so a
  palette change never touches component code.
- The script is ours to maintain. If the token set outgrows it, Style
  Dictionary is the natural replacement, reading the same JSON.
