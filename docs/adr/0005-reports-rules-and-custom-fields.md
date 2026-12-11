# ADR-0005: Reports, workflow rules and custom fields

- Status: accepted
- Date: 2026-12-11

## Context

Phase 3 adds three features on top of the board (ADR-0003) and the
history log (ADR-0004):

- **Reports.** A burndown per sprint and velocity across sprints.
- **Workflow rules.** The board can act on its own, or refuse a move,
  instead of only showing hints.
- **Custom fields.** A project can add fields to its items, such as a
  due date or a context ("home", "work").

What we have today:

- Items carry `columnId`, `completedAt`, `sprintId`, `estimate` and
  `parentId`. `completedAt` is set when an item enters a `done` column
  and cleared when it leaves.
- Every change writes history entries in the same transaction, with the
  `from` and `to` of each field the user controls, including the five
  above. Creates and deletes carry a full snapshot. History started with
  Phase 2, so items created before it have no `item.created` entry.
- Any level can be planned into a sprint. ADR-0003 left open how
  burndown avoids counting a parent and its children twice.
- Sprint dates are calendar dates, both included. The API does not know
  the user's time zone, so clients work out a sprint's status.
- WIP limits are stored on columns. Only the web app reads them, to
  show a warning on the board.
- The web app refetches on every change event (ADR-0004), so anything
  that reads items or history stays fresh without new events.

## Decision

### Reports are computed on read, by replaying history backwards

No report data is stored. A report request reads the project's current
items, sprints and history, and works out the state of the board at the
end of each day it needs.

The replay starts from **today's state and walks history backwards**,
newest entry first:

- an `item.updated` entry sets each changed field back to its `from`;
- an `item.deleted` entry puts the snapshot back;
- an `item.created` entry removes the item.

We considered replaying forwards from an empty board. It fails on
items created before Phase 2, which have no `created` entry to start
from. Walking backwards treats such an item as unchanged before its
oldest entry, which is the best we know about it.

We considered storing a daily snapshot of each sprint instead. It needs
a scheduled job, it cannot show a day the job missed, and a fix to the
counting rules would not reach past days. History already holds every
change, so recomputing is always correct and needs no new writer.

The replay is a pure function in a new package, `internal/report`. It
takes items, sprints and entries and returns series, so it is tested
with tables, without a database. It reads entries from the oldest day
the report needs: a range on `_id`, built from that day's time, over the
existing `{ projectId: 1, _id: -1 }` index. No new index is needed.

### Which items count

An item counts toward a sprint when it is planned into that sprint and
**none of its descendants is planned into the same sprint**. The finest
level the user planned is what burns down, and a parent never adds to
its children.

- Points are the counted items' estimates. An item with no estimate
  adds 0 points but still counts as one item.
- A parent whose estimate is ignored because its children are planned
  is listed in the response (`ignoredEstimates`), so the UI can say so.
  Otherwise its points would vanish without notice.
- Done means `completedAt` is set, as ADR-0003 planned. The column a
  done item sits in does not matter.

### Days and time zones

A burndown has one point per sprint day, taken at the end of that day.
Which instant ends a day depends on the user's time zone, so report
endpoints take a `tz` query parameter (an IANA name such as
`America/Sao_Paulo`, `UTC` by default). The web app sends the browser's
zone. Once accounts exist (Phase 4), the zone can become a user setting
and the parameter a fallback.

### Endpoints

`GET /projects/{projectId}/sprints/{sprintId}/burndown?tz=…`

```json
{
  "sprintId": "…",
  "days": [
    { "date": "2027-01-04", "scopePoints": 13, "donePoints": 0, "scopeItems": 6, "doneItems": 0 },
    { "date": "2027-01-05", "scopePoints": 15, "donePoints": 5, "scopeItems": 7, "doneItems": 2 },
    { "date": "2027-01-06", "scopePoints": null, "donePoints": null, "scopeItems": null, "doneItems": null }
  ],
  "ignoredEstimates": [{ "id": "…", "key": "LIFE-12" }]
}
```

- Scope is reported per day, not only at the start. Work added during
  the sprint shows up as a step in the scope line instead of hiding
  inside the remaining line.
- Remaining is `scope − done`. The client draws it and the ideal line
  from these numbers; the API does not send derived series.
- Days after today, in `tz`, are `null`.

`GET /projects/{projectId}/velocity?tz=…&limit=6`

```json
{
  "sprints": [
    { "sprintId": "…", "name": "Sprint 11", "committedPoints": 15, "completedPoints": 12,
      "committedItems": 7, "completedItems": 6 }
  ]
}
```

- It lists the last `limit` finished sprints (1 to 20, 6 by default),
  oldest first. A sprint is finished when its end date is before today
  in `tz`.
- **Committed** is what counted at the end of the sprint's first day.
  Planning is often done on day one, so the start of the day would show
  an empty sprint. **Completed** is what counted at the end of the last
  day and was done.
- The average is left to the client, which can choose how many sprints
  to average.

The OpenAPI contract documents both endpoints. The web app gets a
Reports page per project. Report queries are invalidated by any item or
sprint event of the project, like the board's.

### Charts in the web app

The web app draws the charts as SVG components of its own, with no chart
library. Two line charts and one bar chart do not justify a dependency,
and our own SVG uses the design tokens directly.

### Workflow rules are a fixed set of options, not a rules engine

A project gets a `rules` object with a few built-in rules, each off by
default:

```json
{
  "rules": {
    "wipLimits": "warn",
    "parentFollowsChildren": false,
    "estimateBeforeStart": false
  }
}
```

- **`wipLimits`**, `warn` or `block`. `warn` is today's behaviour. With
  `block`, the API refuses with `409 Conflict` a move that would put a
  column over its limit. The count covers every item of the project in
  the column, at every level, in a sprint or not, because a card in
  Doing outside the sprint is still work in progress. The board switches
  to the same count, so the warning and the refusal agree.
- **`parentFollowsChildren`**. When an item enters an `in_progress`
  column, a parent still in `todo` moves to the parent's leftmost
  `in_progress` column. When every child of a parent is done, the parent
  moves to its leftmost `done` column. When a child of a done parent
  leaves `done`, the parent moves back to the leftmost `in_progress`
  column. Each moved parent can move its own parent in turn, up to the
  top of the hierarchy.
- **`estimateBeforeStart`**. An item with no estimate cannot enter an
  `in_progress` or `done` column. The API answers `422` with an
  `estimate` field error, so the UI can open the estimate input.

We considered a general rules engine (triggers, conditions, actions) and
an allowed-transitions graph between columns. Both need an editor and
answer questions a team of one rarely asks. A fixed set covers the
behaviour that personal boards need, and each new rule is a small,
tested piece of the service. The object can grow when a rule earns it.

How the rules run:

- **In the service, inside the write's transaction.** The service is
  the only writer (ADR-0003), so rules cannot be bypassed by a client.
  The rule checks and the parent moves read and write within the same
  transaction as the change. A concurrent write to a parent makes
  MongoDB raise a write conflict, which the transaction retries.
- **Moves made by a rule are history entries of their own**, under the
  same `actionId` as the change that caused them, the way ADR-0004
  records the side effects of deleting a sprint. The activity feed can
  then say "LIFE-3 moved to Done because its last task was finished".
  Each entry gets `"cause": "rule:parentFollowsChildren"`; entries the
  user made directly have no `cause`.
- **Rules do not block moves made by rules.** A parent moved into a
  full column by `parentFollowsChildren` is not refused for its WIP
  limit. Blocking it would make finishing a task fail for a reason the
  user did not touch.
- **Rules are not applied to the past.** Turning a rule on changes no
  item. It acts on the next write.
- Moving a parent bumps its version, so a tab editing it gets `412`, as
  for any other change. Real-time events refresh that tab first in most
  cases.

### Custom fields are defined on the project and stored on the item

A project gets a `fields` array, embedded like its columns:

```json
{
  "fields": [
    { "id": "ObjectId", "name": "Due", "type": "date", "levels": [2, 3] },
    { "id": "ObjectId", "name": "Context", "type": "select",
      "options": [{ "id": "ObjectId", "name": "Home" }, { "id": "ObjectId", "name": "Work" }] }
  ]
}
```

- **Types:** `text` (up to 500 characters), `number`, `date` (a
  `YYYY-MM-DD` calendar date, like sprint dates), `select` (one option)
  and `checkbox`. That covers what personal items need without a type
  for every case.
- **Levels.** `levels` names the levels that show the field; leaving it
  out means every level. A due date can belong to tasks only.
- **Stable ids.** Fields and select options have ids, so renaming them
  touches no item, as with columns.
- **Limits.** At most 20 fields per project and 50 options per select.
- **No required fields.** A required field would make every existing
  item invalid and slow down quick capture, which matters more in a
  personal tool.
- **A field's type cannot change.** Converting values is lossy and
  rarely what the user means. The user deletes the field and adds a new
  one.

Items get a `fields` object keyed by field id:

```json
{ "fields": { "<field id>": "2027-01-15", "<field id>": "<option id>" } }
```

- A map rather than an array of `{ fieldId, value }` pairs, so a write
  can set or unset one field with `$set` and `$unset` on its path.
- The item `PATCH` takes `fields` as a merge patch: a key with a value
  sets it, a key with `null` unsets it, keys left out stay as they are.
  The service checks each value against the field's type, options and
  levels.
- **History** records each change as `fields.<field id>`, so the item
  history and the activity feed show custom fields like built-in ones.
  The UI looks up the name in the project, and shows "deleted field"
  when the field is gone.
- **Deleting a field or an option does not rewrite items.** The values
  stay in storage. The API leaves out values of unknown fields and
  options when it returns an item, and drops them the next time the item
  is written. Removing them at once would update every item that has a
  value and bump its version, failing open edits with `412`, which is
  the reason ADR-0003's ranks amendment gave for skipping a rebalance.
- **No filtering or sorting by custom field** in this phase, so no
  index on `fields`. If filters come later, a wildcard index on
  `fields.$**` serves them without a schema change.

Reports keep using `estimate` only. A custom number field does not feed
burndown or velocity.

### Rollout

Phase 3 lands in this order, one pull request each. Reports come first
because they change no schema.

1. API: `internal/report`, the burndown and velocity endpoints.
2. Web: the Reports page with burndown and velocity charts.
3. API: project `rules`, the three rules, `cause` on history entries.
4. Web: rule settings on the project page, the blocked-move and
   missing-estimate messages, rule moves in the activity feed.
5. API: field definitions on the project, values on items, the merge
   patch and its history.
6. Web: field settings on the project page, field inputs on the item,
   field changes in history.

## Consequences

- Reports are always consistent with history, and a fix to the
  counting rules changes past sprints too. There is no job to run and
  no stored series to migrate.
- A report reads all history since the oldest day it needs. A burndown
  reads one or two weeks of entries; velocity over six weekly sprints,
  about six weeks. At personal scale that is a few hundred entries. If
  it ever gets slow, finished sprints can be cached, since their past no
  longer changes except through a rule fix.
- The backward replay depends on history being complete. A manual edit
  in `mongosh` or a migration that writes no history makes past days
  wrong, which ADR-0004 already warns about. Migrations that touch
  `columnId`, `completedAt`, `sprintId`, `estimate` or `parentId` must
  write history.
- Burndown for sprints that ended before Phase 2 is approximate: items
  are taken as they were at their oldest entry, or as they are now.
- The counting rule ignores a parent's estimate when its children are
  planned. The UI has to show `ignoredEstimates`, or users will wonder
  where their points went.
- Rules make one request change several items. The board and the
  activity feed already handle that through `actionId` and real-time
  invalidation.
- Workflow rules stay simple by design. A user who wants a rule we do
  not offer has to ask for it; that is the trade for not shipping a rules
  editor.
- Stale custom field values can sit in storage until their item is next
  written. They are never returned, so this only costs a little space.
- The project document grows with fields and rules. With caps of 20
  fields and 50 options each, it stays far below MongoDB's document
  limit.
