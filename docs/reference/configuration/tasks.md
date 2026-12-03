# Tasks

## The Task Object

| Attribute | Type | Writable | Meaning |
| --- | --- | --- | --- |
| `key` | string | no | `APP-12`. |
| `title` | string | yes | Never empty. |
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
task:update({ fields = { sprint = cycle.next } }, { comment = "Carried over" })
```

`h.none` clears a value. `opts` takes `comment`. Fails the same way `task:transition` does.

## Functions

### `h.tasks(query)`

The project's tasks matching the query, as a list. See [Queries](queries.md).

### `h.create{...}`

Creates a task and returns it.

```lua
h.create { type = "task", parent = task, title = line }
```

Takes `type` and `title`, which are required, plus any writable attribute and `fields`. The task starts in its workflow's `initial` status.

### `h.reject(message)`

Returns a rejection, for a `before` hook or a guard to return.

## Cycles

Tasks link to cycles through `h.cycle` fields. Cycles, `h.cycles` and `h.create_cycle` are described in [Cycles](cycles.md).
