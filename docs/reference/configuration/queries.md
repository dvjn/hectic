# Queries

`h.tasks`, `task:children` and `cycle:tasks` take a query: a table of conditions that must all hold.

```lua
h.tasks { status = "review", updated_at = h.lt(h.now() - h.days(14)) }
task:children { status = { "todo", "doing" } }
h.tasks { type = "bug", tags = "urgent" }
```

Saved views and API filters use the same conditions.

## Keys

- Task attributes: `key`, `title`, `type`, `status`, `tags`, `parent`, `created_at`, `updated_at` and `status_changed_at`.
- Custom fields, by name.

Computed fields cannot be queried. An unknown key is an error.

View queries also accept `h.me()`, the person looking at the view. See [Views](views.md#the-viewer).

`status` matches the status name in any workflow that has it.

`tags`, and fields that hold several values, match when any of their values matches: `{ tags = "urgent" }` finds tasks tagged `urgent`, and `{ tags = { "urgent", "bug" } }` finds tasks with either tag.

## Values

| Value | Matches |
| --- | --- |
| A single value | Equal to it. |
| A list | Equal to any item in it. |
| `h.none` | No value. |
| `h.ne(v)` | Not equal to `v`, including no value. |
| `h.lt(v)`, `h.lte(v)` | Less than, or at most, `v`. |
| `h.gt(v)`, `h.gte(v)` | Greater than, or at least, `v`. |

The comparison operators work on numbers, dates and times. Tasks, users and cycles are given as objects: `{ parent = task }`, `{ assignee = h.user("dvjn") }` for an `assignee` field, `{ sprint = cycle.next }` for a `sprint` field.

## Queries on Linked Cycles

An `h.cycle` field also takes a query on the cycle itself, as a table: `{ sprint = { state = "running" } }` finds tasks in the running sprint. It takes the keys `h.cycles` takes; see [Cycles](cycles.md#querying-tasks-by-cycle).

## Results

A list of tasks ordered by creation, oldest first. An empty query matches every task in scope.

There is no `or`: run one query for each alternative and combine the results.
