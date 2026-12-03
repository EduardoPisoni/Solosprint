# ADR-0001: Single monorepo for API, web and infrastructure

- Status: accepted
- Date: 2026-12-03

## Context

Solosprint has a Go API, a Next.js web app, an OpenAPI contract and
Terraform for a reference AWS setup. The project is developed by one person
and doubles as a portfolio piece, so reviewers should be able to understand
the whole system from a single link.

## Decision

Keep everything in one repository:

- `apps/api` — Go API, with its own `go.mod`
- `apps/web` — Next.js app
- `api-spec` — OpenAPI contract, source of the TypeScript client types
- `infra` — Terraform
- `docs/adr` — architecture decision records

CI workflows run per app, filtered by path, so a change in one app does not
build the others. No monorepo build tool (Turborepo, Nx) is used for Go.

## Consequences

- A feature that touches API, contract and UI lands in one pull request.
- The contract and the code that implements it cannot drift apart unnoticed.
- Hosting providers must point at a subdirectory (`apps/api`, `apps/web`),
  which Render and Vercel both support.
- If the API ever gains independent clients, splitting it out is a
  `git subtree split` away.
