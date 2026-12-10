# ADR-0004: Real time and history

- Status: accepted
- Date: 2026-12-10

## Context

Phase 2 adds two features on top of the board from ADR-0003:

- **Real time.** A change made in one tab or device shows up in every
  other open tab without a reload.
- **History.** Every change is kept: who changed what, when, from which
  value to which. Deleted items leave a record (ADR-0003 promised this),
  and Phase 3 reports (burndown, velocity) need to know when an item
  changed column, sprint or estimate.

What we have today:

- The Go service layer is the only writer of the database (ADR-0003).
  Single-document writes run without a transaction; moving a subtree,
  deleting a subtree and deleting a sprint run in one.
- Some user actions change many documents. Moving an item rewrites
  `ancestors` and bumps the version of every descendant; deleting a
  sprint sends its items back to the backlog.
- The web app reads through TanStack Query and, after each of its own
  writes, reads the affected list again rather than patching its cache.
- The browser reaches the API only through a rewrite on the web app's
  origin (`/api/*`), so the API needs no CORS. In production the web app
  is planned on Vercel and the API on Render, possibly with more than one
  instance.
- MongoDB 8 runs as a replica set, so change streams and transactions
  are available locally and on Atlas.

## Decision

### One history log, written with the change

Each write appends entries to a new `history` collection **in the same
transaction** as the change itself. Every write that has a history entry
becomes a transaction, including today's single-document ones.

We considered deriving history from change streams on the data
collections instead. We rejected it for three reasons:

- A change stream says which fields changed, not what the user did. A
  subtree move would show up as many updates to `ancestors`, with
  nothing to say they belong to one drag.
- It carries no actor. Once accounts exist (Phase 4), history must say
  who made the change.
- A consumer that writes history from a stream is a second writer that
  can fall behind or miss events if it is down longer than the oplog
  window. Writing in the transaction gives exactly one entry per change,
  or none if the change fails.

The entry shape:

```json
{
  "_id": "ObjectId",
  "ownerId": "ObjectId",
  "projectId": "ObjectId",
  "actionId": "ObjectId",
  "at": "ISODate",
  "actorId": "ObjectId",
  "action": "item.updated",
  "entity": { "kind": "item", "id": "ObjectId", "number": 42, "version": 4 },
  "changes": [
    { "field": "columnId", "from": "ObjectId", "to": "ObjectId" },
    { "field": "completedAt", "from": null, "to": "ISODate" }
  ],
  "snapshot": null
}
```

- **One entry per document changed.** The history of `LIFE-42` is then a
  single indexed query. Entries written by one request share an
  `actionId`, so the UI can show "deleted a subtree of 5 items" as one
  line.
- **Actions.** `<kind>.<verb>`, with kinds `project`, `item` and
  `sprint` and verbs `created`, `updated` and `deleted`. A drag is an
  `item.updated` whose changes name `rank`, `parentId` or `columnId`;
  the UI words it as a move.
- **Changes list the fields the user controls.** These are the item's
  title, description, parent, column, sprint, rank and estimate, plus
  `completedAt`, which reports need. They are the project's name, levels
  and columns, and the sprint's name, goal and dates. Bookkeeping fields
  (`version`, `updatedAt`, `ancestors`, `itemCounter`) are left out.
  `ancestors` follows from `parentId`, so a subtree move writes one
  entry, for the item that was dragged, and none for its descendants.
- **Snapshots.** `created` and `deleted` entries carry the full document
  in `snapshot` and no `changes`. `updated` entries carry `changes` and
  no snapshot. A deleted item can be shown, and later restored, from its
  last entry.
- **Side effects get their own entries.** When a sprint is deleted, each
  of its items gets an `item.updated` entry (`sprintId` to `null`) under
  the same `actionId` as the `sprint.deleted` entry.
- **The actor** is `DevOwnerID` until accounts exist, like `ownerId`
  today, so Phase 4 needs no migration.
- **Retention.** Entries are kept forever and never edited. At personal
  scale this is a few thousand small documents a year.

Indexes:

| Index                                          | Serves                        |
| ---------------------------------------------- | ----------------------------- |
| `{ projectId: 1, "entity.id": 1, _id: -1 }`    | History of one item or sprint |
| `{ projectId: 1, _id: -1 }`                    | Activity feed of a project    |

The API exposes history read-only: `GET /projects/{projectId}/history`,
filtered by `entity` and paged backwards with a `before` cursor (an
entry id).

### Real time from a change stream on `history`

The history log is the only feed the real-time layer reads. Each API
instance opens **one** change stream on the `history` collection
(inserts only) and fans events out in memory to the WebSocket
connections it holds.

- **One stream per instance, not per connection.** Change streams cost
  the database a cursor each, so connections share the instance's
  stream.
- **Why a change stream and not an in-process event bus.** With more
  than one API instance, a write handled by one instance must reach
  tabs connected to another. Every instance reads the same stream, so
  this works without adding Redis or another broker.
- **Order.** The stream returns entries in commit order, and entries of
  one transaction arrive together, so a tab never sees half of an
  action.
- **Resume.** The instance keeps the stream's last resume token in
  memory and reopens the stream from it after a transient error. If the
  token is no longer in the oplog, it opens a new stream from now and
  sends every connection a `resync` message (see below).

### WebSocket, one per tab, straight to the API

The browser opens one WebSocket per tab at `GET /events`. The server
pushes; the client never sends data on it. Writes keep going through the
REST API, with `If-Match` as before.

- **WebSocket over SSE.** Data only flows server to client, so SSE would
  also fit. We keep WebSockets, as planned in the README, because they
  leave room for client messages later (presence, "someone is editing
  this item") without a second channel.
- **Library.** Go's standard library has no WebSocket server, so the API
  takes `github.com/coder/websocket`, which is small, maintained and
  takes `context.Context`.
- **Direct connection.** The socket goes from the browser straight to
  the API at `NEXT_PUBLIC_API_WS_URL`, not through the `/api/*` rewrite.
  A long-lived connection through the web host's proxy would be bound by
  that host's limits on connection length and upgrades, which we do not
  control. REST calls keep using the rewrite.
- **Origin check.** Browsers do not apply CORS to WebSockets, so the API
  accepts the upgrade only from origins in a new `WEB_ORIGINS` setting
  (`http://localhost:3000` by default).
- **Scope.** A connection receives the events of every project its
  owner has. That is one user's data, so filtering per project would
  only add a subscribe protocol. Without accounts every connection gets
  the dev owner's events; Phase 4 ties the connection to a user.
- **Keepalive and slow clients.** The server pings every 30 seconds so
  idle proxies do not close the socket. Each connection has a bounded
  send buffer. A client that lets it fill is disconnected rather than
  slowing the others down, and it catches up through the reconnect path.

The message the client receives:

```json
{
  "type": "change",
  "projectId": "…",
  "actionId": "…",
  "action": "item.updated",
  "entity": { "kind": "item", "id": "…", "version": 4 }
}
```

It carries ids and versions, not field values. The client already knows
how to read data and the API owns the rules for derived fields (ranks,
`ancestors`, `completedAt`), so the client uses events only to know
**what is stale**:

- On a `change`, it invalidates the matching TanStack Query keys, which
  is what it already does after its own writes. If its cache already
  holds that entity at the event's version or a newer one, it skips the
  refetch. That is how the echo of a tab's own write is ignored.
- On connect, on reconnect and on `resync`, it invalidates everything,
  since it may have missed events while it was disconnected. It does not
  replay missed events: a refetch is simpler and always correct.
- It reconnects with exponential backoff and jitter, capped at 30
  seconds.

The OpenAPI contract documents `GET /events` and the message schema, so
the web app's types come from the same source as the REST types.

### Rollout

Phase 2 lands in this order, one pull request each:

1. API: the `history` collection, entries written in every write
   transaction, and `GET /projects/{projectId}/history`.
2. API: the change stream hub and `GET /events`.
3. Web: the WebSocket client, wired to TanStack Query invalidation, and
   a connection indicator.
4. Web: the history panel on an item and the project activity feed.

## Consequences

- Every write is now a transaction. That costs a little latency per
  write, which is not noticeable at this scale, and the repository layer
  gets a single write path that always appends history.
- History and real time share one source, so a tab can never show a
  change that the history lacks, or the other way round.
- Phase 3 can rebuild burndown and velocity from `columnId`,
  `completedAt`, `sprintId` and `estimate` changes, instead of
  snapshotting the board every day.
- Writes made outside the service, such as a manual fix in `mongosh` or
  a migration like the rank backfill, leave no history and push no
  event. That is acceptable while the service is the only writer, and
  migrations should write history when what they change matters to a
  user.
- A refetch on every event costs more reads than applying the event to
  the cache. At personal scale this is fine. If it shows up, events can
  start carrying the changed fields without changing the protocol's
  shape.
- The API now holds long-lived connections. Shutdown must close them
  cleanly. On Render, an instance restart drops every socket and clients
  reconnect and resync, which is the normal path anyway.
- Phase 4 has to authenticate a socket opened from another origin. The
  plan is a short-lived ticket fetched over REST, through the rewrite,
  and passed when the socket opens. Cookies of the web origin do not
  reach the API's origin.
- `ADR-0003` said each user action changes one item document, "which
  keeps change streams a direct feed of what happened". This ADR moves
  that role to the history log, where one action is one or more entries
  sharing an `actionId`.

## Amendments

### 2026-12-10: history storage details

Implementing the history log settled two points:

- **Transactions nest by joining.** Repository methods that already ran
  their own transaction (moving or deleting a subtree, deleting a
  sprint) now join the caller's when there is one, so the change and its
  entries still commit as one.
- **No stored `snapshot: null`.** Updates leave the field out of the
  stored entry, because the Go driver cannot encode an empty raw
  document. The API still returns `"snapshot": null` for them.
