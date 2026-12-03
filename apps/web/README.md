# Solosprint web

Next.js (App Router) app with TypeScript and Tailwind CSS.

## Running

Requirements: Node 24+ and pnpm. With Corepack (bundled with Node), run
`corepack enable` once, or prefix the commands below with `corepack`.

```bash
cd apps/web
pnpm install
pnpm dev        # http://localhost:3000
```

## Scripts

| Script           | What it does                                          |
| ---------------- | ----------------------------------------------------- |
| `pnpm dev`       | Dev server with Turbopack                             |
| `pnpm build`     | Production build                                      |
| `pnpm lint`      | ESLint                                                |
| `pnpm typecheck` | Generates Next route types, then runs `tsc --noEmit`  |
| `pnpm gen:api`   | Regenerates `src/lib/api/schema.d.ts` from the contract |
| `pnpm gen:tokens`| Regenerates `src/styles/tokens.css` from `design/tokens.json` |

## API types

TypeScript types for the API are generated from
[`api-spec/openapi.yaml`](../../api-spec/openapi.yaml) with
`openapi-typescript`. After changing the contract, run `pnpm gen:api` and
commit the result: CI fails if the generated file is out of date.

```ts
import type { Schemas } from "@/lib/api";

type Readiness = Schemas["Readiness"]; // { status: "ready" | "unavailable" }
```

## Design tokens

Colours, type, radius and fonts come from
[`design/tokens.json`](../../design/tokens.json) through the generated
`src/styles/tokens.css`. Use the semantic utilities (`bg-surface`,
`text-ink-muted`, `bg-brand text-on-brand`, `text-title`, `rounded-md`)
instead of Tailwind's palette. Details and the full list:
[`design/README.md`](../../design/README.md).

## Planned

- Board with drag and drop (`dnd-kit`)
- Backlog tree with configurable level labels
