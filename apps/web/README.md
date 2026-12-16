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
| `pnpm test`      | Unit tests (Vitest)                                   |
| `pnpm typecheck` | Generates Next route types, then runs `tsc --noEmit`  |
| `pnpm gen:api`   | Regenerates `src/lib/api/schema.d.ts` from the contract |
| `pnpm gen:tokens`| Regenerates `src/styles/tokens.css` from `design/tokens.json` |

## Talking to the API

The browser calls `/api/*` on the web app's own origin; `next.config.ts`
rewrites it to the Go API at `API_URL` (default `http://localhost:8080`,
see `.env.example`). The API needs no CORS, and its URL is read at build
time.

Use the typed client and wrap each call in `unwrap`, which returns the body
or throws an `ApiError` carrying the RFC 9457 problem:

```ts
import { api, ifMatch, unwrap } from "@/lib/api";

const { projects } = await unwrap(api.GET("/projects"));

await unwrap(
  api.PATCH("/projects/{projectId}/items/{itemId}", {
    params: { path: { projectId, itemId }, header: { "If-Match": ifMatch(item.version) } },
    body: { title: "Book the dentist" },
  }),
);
```

- Writes need `If-Match`; `ifMatch(version)` builds it from the `version`
  in the body.
- `error.isStale` (409 or 412) means the data on screen is out of date:
  reload it. `error.fieldErrors` holds the invalid fields of a 422.
- `errorMessage(error)` turns any error into text for the user.

Data fetching uses TanStack Query (`app/providers.tsx`). Queries don't
retry 4xx; mutations never retry, since a blind retry of a write would
only hit 412.

## Live updates

Each tab keeps one WebSocket to the API's change feed (`GET /events`,
ADR-0004), opened by `LiveUpdates` in `app/providers.tsx`. Events only
say what is stale: `lib/events` turns them into query invalidations, so
data is always read through the REST API as above.

- The socket goes straight to the API at `NEXT_PUBLIC_API_WS_URL`
  (default `ws://localhost:8080/events`), not through the rewrite. It is
  inlined at build time, and the API's `WEB_ORIGINS` must list this
  app's origin.
- A change the cache already holds at that version (a tab's own write,
  read back) is skipped. History and reports are read again on every
  change, since every change adds to them. On connect, reconnect and `resync` every query
  is invalidated, since changes may have been missed.
- It reconnects with backoff (1 s doubling to 30 s, with jitter), and at
  once when the browser comes back online. The header shows the state.

## UI components

`src/components/ui`: `Button`, `Field` with `Input` and `Textarea`,
`Dialog` (native `<dialog>`), `EmptyState`, `ErrorNotice` and `Spinner`,
built on the design tokens.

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

## Screens

- `/`: projects. List, create (name, key, level labels) and edit name and
  level labels. Data and form logic live in `src/lib/projects`.
- `/projects/[projectId]`: a project's overview. Progress, items per level
  and per board column (with WIP limits), workflow rules, custom fields,
  and editing. The project's pages
  share a layout (`ProjectShell`) with the header and tabs; they read the
  project with `useCurrentProject()`.
- `/projects/[projectId]/backlog`: every item as a tree in rank order.
  Create items at any level or under a parent, edit them (including moving
  the subtree to a new parent), reorder among siblings, delete with the
  subtree. Tree and form logic live in `src/lib/items`. The item form
  shows the project's custom fields for the item's level.
  Drag a row by its handle (dnd-kit) to reorder it; drag it sideways to
  change its parent. The drop always respects the level rule (a parent sits
  higher than its child) and shows at once, before the API answers. The
  drop logic is in `src/lib/items/dnd.ts`.
- `/projects/[projectId]/reports`: burndown of a sprint (`?sprint=` picks
  one) and velocity of the last finished sprints, in points or items
  (ADR-0005). The API computes both; days end at midnight in the
  browser's time zone. The charts are plain SVG (`components/reports`),
  each with a keyboard-readable tooltip and a table view; the data
  shaping lives in `src/lib/reports`.

## Planned

- Board with drag and drop (`dnd-kit`)
