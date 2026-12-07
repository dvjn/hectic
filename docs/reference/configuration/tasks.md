# Tasks

## The Task Object

| Attribute | Type | Writable | Meaning |
| --- | --- | --- | --- |
| `key` | string | no | `APP-12`, or `SPRINT-4` for a type with a key of its own. |
| `number` | number | no | The number in the key. Given before `before` hooks run on creation, so they can name the task from it. |
| `title` | string | yes | Never empty once created: a `before` hook on `task.create` may fill in an empty one. |
| `description` | string or `nil` | yes | Markdown. |
| `type` | type name | no | Fixed at creation. |
| `status` | status name | no | Change with `task:transition`. |
| `tags` | list of strings | yes | Free-form labels. Empty list when there are none. |
| `parent` | task or `nil` | yes | Must be allowed by the hierarchy. |
| `fields` | table | per field | Custom and computed fields, by name. |
| `created_at` | time | no | |
| `updated_at` | time | no | Last change of any kind. |
| `status_changed_at` | time | no | Last transition, or creation. |

"Writable" means assignable in a `before` hook and settable through `task:update`. Unset values read as `nil`.

## Methods

### `task:children(query)`

The task's direct children matching an optional query, as a list. See [Queries](queries.md).

### `task:transition(status, opts)`

Moves the task to `status`, through the first transition listed that allows it. `opts` is optional:

- `via`: the name of the transition to use instead. The move fails if that transition doesn't allow it.
- `comment`: a comment attached to the change.
- `fields`: field values to set in the same change, for `ask` and `requires`.

```lua
task:transition("doing", { via = "send_back", comment = "Tests fail on Safari" })
```

Fails if no transition allows the move, or if a hook, guard or `requires` rejects it. A failure raises a Lua error, so the calling hook, job or command stops unless it uses `pcall`.

### `task:update(attrs, opts)`

Sets writable attributes and fields in one change:

```lua
task:update { tags = { "urgent" }, fields = { area = "web" } }
task:update({ fields = { sprint = next_sprint } }, { comment = "Carried over" })
```

`q.none` clears a value: `task:update { fields = { sprint = q.none } }`. `opts` takes `comment`. Fails the same way `task:transition` does.

## Functions

### `tasks.find(query, opts)`

The project's tasks matching the query, as a list, oldest first. See [Queries](queries.md). `opts` is optional:

- `sort`: names as a view's `sort` takes them, `"-"` for descending: `{ "starts_on" }`, `{ "-priority", "key" }`. Select fields sort in their options' order; tasks without a value come last either way.
- `limit`: at most this many tasks.

```lua
local next_sprint = tasks.find({ type = "sprint", status = "planned" }, { sort = { "starts_on" }, limit = 1 })[1]
```

### `tasks.count(query)`

The number of the project's tasks matching the query. It counts without loading the tasks, so use it whenever only the number matters, rather than `#tasks.find(query)` or `#task:children(query)`. Count a task's children with `parent`:

```lua
if tasks.count { parent = task, status = OPEN } > 0 then
  return false, "Finish the subtasks first"
end
```

### `tasks.create{...}`

Creates a task and returns it.

```lua
tasks.create { type = "task", parent = task, title = line }
```

Takes `type` and `title`, which are required, plus any writable attribute and `fields`. The task starts in its workflow's `initial` status.

## Time-Boxes

Sprints, releases and other time-boxes are tasks of their own types, linked through `f.task` fields. See [Time-Boxes](time-boxes.md).
