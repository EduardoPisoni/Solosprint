# ADR-0003: Data model for projects, work items and sprints

- Status: accepted
- Date: 2026-12-03

## Context

Phase 1 needs a persistent model for the board. The requirements that
shape it:

- A four-level hierarchy (Epic → Feature → PBI → Task) whose level names
  each project can rename, e.g. Goal → Project → Deliverable → Task.
- Boards with custom status columns, and burndown, which needs to know
  which columns count as done.
- Weekly sprints that items are planned into.
- Drag and drop: reordering a card must be cheap.
- Real time and full history come in Phase 2 through MongoDB change
  streams, so a change to one item should be a change to one document.
- Several tabs or devices edit the same data, so lost updates must be
  detected.

The database is MongoDB (single-node replica set locally, Atlas in
production), which gives us multi-document transactions when needed.

## Decision

### Collections

Three collections. Data that is small, bounded and always read together is
embedded; data that grows without bound or changes on its own is a
separate collection.

| Collection   | Holds                                  | Embeds                         |
| ------------ | -------------------------------------- | ------------------------------ |
| `projects`   | A board: its levels, columns, counter  | Level labels, status columns   |
| `work_items` | Every item, at every level             | Ancestor ids                   |
| `sprints`    | Time boxes of a project                | Nothing                        |

Fields are camelCase in BSON, matching the JSON the API returns. Ids are
ObjectIds, sent as hex strings. Timestamps are UTC. Sprint dates are plain
calendar dates (`YYYY-MM-DD` strings), since a sprint ends on a day, not
an instant.

### `projects`

```json
{
  "_id": "ObjectId",
  "ownerId": "ObjectId",
  "key": "LIFE",
  "name": "Personal goals 2027",
  "levels": ["Goal", "Project", "Deliverable", "Task"],
  "columns": [
    { "id": "ObjectId", "name": "To do",  "category": "todo" },
    { "id": "ObjectId", "name": "Doing",  "category": "in_progress", "wipLimit": 3 },
    { "id": "ObjectId", "name": "Done",   "category": "done" }
  ],
  "itemCounter": 42,
  "version": 7,
  "createdAt": "ISODate",
  "updatedAt": "ISODate"
}
```

- **Levels**: the hierarchy is always four levels deep; `levels` holds
  only their names, index 0 being the top. Depth is fixed so that queries,
  validation and the UI stay simple; only the labels are configurable.
- **Columns**: array order is board order. Each column has a stable `id`,
  so renaming or reordering never touches items. `category` (`todo`,
  `in_progress`, `done`) is what reports and workflow rules read, so a
  project can have any number of columns and still get a burndown. At
  least one column per category is required, so every item can be closed.
- **Key and counter**: `key` (2–10 uppercase letters, unique per owner)
  plus a per-project sequence give items readable ids such as `LIFE-42`.
  The next number is taken with an atomic `$inc` on `itemCounter`.
- **Owner**: there is no authentication yet. `ownerId` is stored from day
  one, set to a fixed development user, so adding accounts later
  (Phase 4) does not need a migration.

### `work_items`

```json
{
  "_id": "ObjectId",
  "projectId": "ObjectId",
  "number": 42,
  "level": 3,
  "title": "Book the dentist",
  "description": "",
  "parentId": "ObjectId | null",
  "ancestors": ["ObjectId (root)", "…", "ObjectId (parent)"],
  "columnId": "ObjectId",
  "sprintId": "ObjectId | null",
  "rank": "a0V",
  "estimate": 2,
  "version": 3,
  "createdAt": "ISODate",
  "updatedAt": "ISODate",
  "completedAt": "ISODate | null"
}
```

- **One collection for all levels.** Every level has the same fields; the
  difference is the `level` number. One shape means one repository, one
  API resource and one change stream.
- **Hierarchy as parent plus ancestors.** `parentId` is the direct parent,
  `ancestors` the full path from the root. A whole subtree is one indexed
  query (`ancestors: <id>`) and a breadcrumb needs no recursion. With a
  depth of four the array is at most three ids.
- **Parent rule.** A parent must sit at a higher level than its child
  (`parent.level < child.level`); skipping levels is allowed, so a Task
  can hang straight off a Goal. Any item may also have no parent. Both
  fit personal use, where not every task belongs to a deliverable.
- **Moving a subtree.** Changing `parentId` rewrites `ancestors` on the
  item and all its descendants in one transaction.
- **Status is a column id.** `columnId` must name a column of the
  project. `completedAt` is set when an item enters a `done` column and
  cleared when it leaves, which is what burndown and velocity need.
- **Ordering with fractional ranks.** `rank` is a string that sorts
  lexicographically (LexoRank style). Dropping a card between two others
  writes a rank between theirs, so a drag updates one document rather
  than renumbering a column. Ranks are rebalanced in the rare case that
  two neighbours leave no room between them.
- **Sprint and estimate.** `sprintId` and `estimate` (story points, any
  non-negative number) are allowed at every level. Which levels are
  planned and how burndown avoids counting a parent and its children
  twice is decided with the sprints feature, not fixed in the schema.
- **Deletion.** Deleting an item that has children is refused unless the
  request asks to delete the subtree. Deletes are hard deletes; from
  Phase 2 on, the history log keeps a record of what was removed.

### `sprints`

```json
{
  "_id": "ObjectId",
  "projectId": "ObjectId",
  "name": "Sprint 12",
  "goal": "Ship the board",
  "startDate": "2027-01-04",
  "endDate": "2027-01-10",
  "version": 1,
  "createdAt": "ISODate",
  "updatedAt": "ISODate"
}
```

Sprints of one project may not overlap. Whether a sprint is planned,
active or finished follows from its dates, so there is no stored state to
keep in sync.

### Concurrency

Every document has a `version` that each write increments. Updates filter
on `{ _id, version }`; if no document matches, someone else changed it
first. The API exposes the version as an `ETag`, takes it back through
`If-Match` and answers `412 Precondition Failed` on a mismatch, so a stale
tab cannot silently overwrite a newer edit.

Single-document writes need no transaction. Transactions are used only for
writes that must touch several documents together: moving a subtree,
deleting a subtree, deleting a column (its items move to a target column
given in the request).

### Indexes

| Collection   | Index                                         | Serves                         |
| ------------ | --------------------------------------------- | ------------------------------ |
| `projects`   | `{ ownerId: 1, key: 1 }` unique               | List projects, unique keys     |
| `work_items` | `{ projectId: 1, number: 1 }` unique          | Look up `LIFE-42`              |
| `work_items` | `{ projectId: 1, parentId: 1, rank: 1 }`      | Backlog tree, children in order |
| `work_items` | `{ projectId: 1, ancestors: 1 }`              | Subtree reads and moves        |
| `work_items` | `{ projectId: 1, sprintId: 1, columnId: 1, rank: 1 }` | Sprint board            |
| `sprints`    | `{ projectId: 1, startDate: 1 }`              | Sprint list, overlap check     |

Indexes are created by the API at startup (`createIndexes` is
idempotent), so a fresh database needs no manual step.

### Validation

Rules that span documents (parent level, column belongs to the project,
sprint overlap) live in the Go service layer, the only writer. A MongoDB
`$jsonSchema` validator is not used for now: it would duplicate the Go
rules and cannot check them across documents anyway.

## Consequences

- Renaming levels or columns is a single update to the project; items are
  untouched.
- The board, the backlog tree and a subtree are each one indexed query.
- Each user action changes one item document, which keeps change streams
  (Phase 2) a direct feed of what happened.
- Moving a subtree costs a transaction over its descendants. With a depth
  of four and personal-scale data that is small.
- The fixed depth of four is the main limit. If projects need more or
  fewer levels, `levels` can grow into a variable-length array and the
  validation follows it; stored items keep working because they only hold
  a level number.
- Fractional ranks need a rebalance routine, which is a small piece of
  code to test well.
- Burndown history is not stored here. It is derived from `completedAt`
  for now and from the history log once Phase 2 adds it.

## Amendments

### 2026-12-04: ranks need no rebalance, and are unique per project

Implementing drag and drop settled two points the decision left open:

- **No rebalance routine.** Ranks use a variable-length integer part
  followed by a fraction (as in the `a0V` example above). There is always
  room for a key between two others, so the "no room between neighbours"
  case cannot happen. Keys only grow: appending to either end keeps them a
  few characters long, and repeated drops at the same spot add about one
  character per six moves. Rebalancing would also rewrite many items and
  bump their versions, failing other tabs' pending edits with `412`, so it
  is left out until key length is shown to matter.
- **One rank space per project.** Each item has a single rank, unique
  within its project (a unique index on `{ projectId, rank }`). Every list
  (a column, a parent's children, the backlog) is that one order,
  filtered. A move names the item's neighbours in the list the user sees;
  with one neighbour, the other bound is the adjacent rank in the whole
  project. When two concurrent writes pick the same rank, the unique index
  refuses the second and the API retries with another rank, so equal ranks
  never need a tiebreak.

### 2026-12-08: sprint rules

Implementing the sprints API settled the points the decision left to it:

- **Any level can be planned.** `sprintId` is accepted at every level,
  as the schema already allowed. How burndown avoids counting a parent and
  its children twice is decided with burndown, which only reads data.
- **Dates.** Both dates are included, so a one-week sprint runs Monday to
  Sunday and the next one can start the following Monday. A sprint is 1 to
  92 days long; the cap only catches typos such as a wrong year.
- **No status in the API.** Planned, active or finished depends on which
  day "today" is, which depends on the user's time zone, so clients work
  it out from the dates.
- **Deleting a sprint keeps its items.** They go back to the backlog in
  the same transaction, and their versions go up so that a stale tab
  cannot write the deleted sprint back.
- **Checks without a transaction.** Overlap, and that an item's sprint
  exists, are checked before the write, so two concurrent requests could
  slip past them. With one user per account the window is a double click;
  if it matters later, sprint writes can bump a field of the project to
  serialize them.
- **One more index.** `{ projectId: 1, sprintId: 1, columnId: 1, rank: 1 }`
  from the table above also serves the `sprintId` filter on item lists,
  including `sprintId=none` for the backlog.
