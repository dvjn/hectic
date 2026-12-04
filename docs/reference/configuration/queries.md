# Queries

`tasks.find`, `tasks.count`, `task:children` and `cycle:tasks` take a query: a table of conditions that must all hold.

```lua
tasks.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }
task:children { status = { "todo", "doing" } }
tasks.count { type = "bug", tags = "urgent" }
```

Saved views and API filters use the same conditions.

Queries run only inside hooks, guards, computed fields, commands and scheduled jobs; see [Modules](README.md#modules).

## Keys

- Task attributes: `key`, `title`, `type`, `status`, `tags`, `parent`, `created_at`, `updated_at` and `status_changed_at`.
- Custom fields, by name.

Computed fields cannot be queried. An unknown key is an error.

View queries also accept `q.me()`, the person looking at the view. See [Views](views.md#the-viewer).

`status` matches the status name in any workflow that has it.

`tags`, and fields that hold several values, match when any of their values matches: `{ tags = "urgent" }` finds tasks tagged `urgent`, and `{ tags = { "urgent", "bug" } }` finds tasks with either tag.

## Values

| Value | Matches |
| --- | --- |
| A single value | Equal to it. |
| A list | Equal to any item in it. |
| `q.none` | No value. It stands in for `nil`, which a table cannot hold: `{ assignee = nil }` is the same as `{}`. It also clears a value in `task:update` and `cycle:update`. |
| `q.ne(v)` | Not equal to `v`, including no value. |
| `q.lt(v)`, `q.lte(v)` | Less than, or at most, `v`. |
| `q.gt(v)`, `q.gte(v)` | Greater than, or at least, `v`. |
| `q.now()`, `q.today()` | The moment or day the query runs, shifted with durations: `q.lt(q.now() - time.days(14))`. See [Values](values.md#times-dates-and-durations). |

The comparison operators work on numbers, dates and times. Tasks, users and cycles are given as objects: `{ parent = task }`, `{ assignee = users.get("dvjn") }` for an `assignee` field, `{ sprint = cycle.next }` for a `sprint` field. A task can also be given by its key and a user by handle: `{ parent = "APP-12" }`, `{ assignee = "dvjn" }`.

## Queries on Linked Cycles

An `f.cycle` field also takes a query on the cycle itself, as a table: `{ sprint = { state = "running" } }` finds tasks in the running sprint. It takes the keys `cycles.find` takes; see [Cycles](cycles.md#querying-tasks-by-cycle).

## Results

A list of tasks ordered by creation, oldest first. An empty query matches every task in scope.

To count without loading the tasks, use [`tasks.count`](tasks.md#taskscountquery).

There is no `or`: run one query for each alternative and combine the results.
