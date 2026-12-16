<img src="design/logos/solosprint-app-icon.svg" alt="" width="72" height="72">

# Solosprint

**Agile tooling, for a team of one.**

Solosprint takes the structure dev teams use to ship software (sprints,
backlog, boards with custom columns) and applies it to personal
organization. Plan goals, break them into projects and tasks, run weekly
sprints and watch your own burndown.

> Status: in development. The board, sprints, real time, history,
> reports, workflow rules and custom fields work; quality,
> observability and security come next. See the roadmap below.

## Features

- Work item hierarchy: Epic → Feature → PBI → Task, with a drag-and-drop
  backlog tree
- **Configurable level labels**: call them Goal → Project → Deliverable → Task,
  or anything you like, per project
- Boards with custom status columns and WIP limits
- Weekly sprints, with items planned into them
- Real-time updates across tabs and devices
- Full history of every change, as a project activity feed and per item
- Burndown per sprint and velocity across sprints, rebuilt from that history
- Workflow rules: WIP limits that warn or block, parents that follow their
  children across the board, and an estimate required before starting
- Custom fields per project: text, number, date, select or checkbox, on
  every level or only some

## Tech stack

| Layer    | Tech                                                    |
| -------- | ------------------------------------------------------- |
| API      | Go (`net/http`, `log/slog`), WebSockets                 |
| Database | MongoDB (change streams, aggregation pipelines)         |
| Web      | Next.js, TypeScript, Tailwind CSS, dnd-kit              |
| Infra    | Docker Compose locally; Render, Vercel, MongoDB Atlas   |

## Running locally

Requirements: Docker with Compose.

```bash
docker compose up --build
curl http://localhost:8080/health   # liveness: the process is up
curl http://localhost:8080/ready    # readiness: MongoDB is reachable
```

MongoDB runs as a single-node replica set (needed for change streams).
To connect from your machine with Compass or `mongosh`, use:

```
mongodb://localhost:27017/?directConnection=true
```

### API without Docker

```bash
cd apps/api
go run ./cmd/api
go test ./...
```

### Web app

Requirements: Node 24+ (pnpm comes through Corepack).

```bash
cd apps/web
corepack pnpm install
corepack pnpm dev   # http://localhost:3000
```

See [`apps/web/README.md`](apps/web/README.md).

## Repository layout

```
apps/api      Go API
apps/web      Next.js app
api-spec      OpenAPI contract
design        Design tokens, brand book and logos
scripts       Repository scripts (design token generation)
docs/adr      Architecture decision records
infra         Terraform (planned)
```

## Roadmap

- [x] Phase 0: foundation (repo, Docker, CI)
- [x] Phase 1: MVP board (hierarchy, sprints, custom columns, configurable labels)
- [x] Phase 2: real time and history
- [x] Phase 3: reports, workflow rules, custom fields
- [ ] Phase 4: quality, observability, security
- [ ] Phase 5: deploy and v1.0

## Architecture decisions

See [`docs/adr`](docs/adr).

## License

[MIT](LICENSE)
