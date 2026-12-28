# Queries

`work_items.find`, `work_items.count` and `item:children` take a query: a table of conditions that must all hold.

```lua
work_items.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }
item:children { status = { "todo", "doing" } }
work_items.count { type = "bug", tags = "urgent" }
```

Saved views and API filters use the same conditions.

Queries run only inside hooks, guards, computed fields, commands and scheduled jobs; see [Modules](README.md#modules).

## Keys

- Work item attributes: `key`, `title`, `type`, `status`, `tags`, `parent`, `created_at`, `updated_at` and `status_changed_at`.
- Custom fields, by name.

Computed fields cannot be queried. An unknown key is an error.

View queries and quick filters also accept `q.me()`, the person looking at the view. See [Views](views.md#the-viewer).

`status` matches the status name in any workflow that has it.

`tags`, and fields that hold several values, match when any of their values matches: `{ tags = "urgent" }` finds work items tagged `urgent`, and `{ tags = { "urgent", "bug" } }` finds work items with either tag.

## Values

| Value | Matches |
| --- | --- |
| A single value | Equal to it. |
| A list | Equal to any item in it. |
| `q.none` | No value. It stands in for `nil`, which a table cannot hold: `{ assignee = nil }` is the same as `{}`. It also clears a value in `item:update`. |
| `q.ne(v)` | Not equal to `v`, including no value. |
| `q.lt(v)`, `q.lte(v)` | Less than, or at most, `v`. |
| `q.gt(v)`, `q.gte(v)` | Greater than, or at least, `v`. |
| `q.now()`, `q.today()` | The moment or day the query runs, shifted with durations: `q.lt(q.now() - time.days(14))`. See [Values](values.md#times-dates-and-durations). |

The comparison operators work on numbers, dates and times. Work items and users are given as objects: `{ parent = item }`, `{ assignee = users.get("dvjn") }` for an `assignee` field, `{ sprint = next_sprint }` for a `sprint` field. A work item can also be given by its key and a user by handle: `{ parent = "APP-12" }`, `{ assignee = "dvjn" }`.

## Queries on Linked Work Items

`parent` and `f.work_item` fields also take a query on the work item they point to, as a table: `{ sprint = { status = "active" } }` finds work items in the active sprint, and `{ parent = { type = "epic", tags = "q3" } }` finds the children of Q3 epics. It takes the same keys as any query, and nests further.

## Results

A list of work items ordered by creation, oldest first. An empty query matches every work item in scope. `work_items.find` takes options to order and cut the list; see [`work_items.find`](work-items.md#work_itemsfindquery-opts).

To count without loading the work items, use [`work_items.count`](work-items.md#work_itemscountquery).

There is no `or`: run one query for each alternative and combine the results.
