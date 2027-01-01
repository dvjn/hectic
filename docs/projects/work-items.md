# Work Items

## The Work Item Object

| Attribute | Type | Writable | Meaning |
| --- | --- | --- | --- |
| `key` | string | no | `APP-12`, or `SPRINT-4` for a type with a key of its own. |
| `number` | number | no | The number in the key. Given before `before` hooks run on creation, so they can name the work item from it. |
| `title` | string | yes | Never empty once created: a `before` hook on `work_item.create` may fill in an empty one. |
| `description` | string or `nil` | yes | Markdown. |
| `type` | type name | no | Fixed at creation. |
| `status` | status name | no | Change with `item:transition`. |
| `tags` | list of strings | yes | Free-form labels. Empty list when there are none. |
| `parent` | work item or `nil` | yes | Must be allowed by the hierarchy. |
| `fields` | table | per field | Custom and computed fields, by name. |
| `created_at` | time | no | |
| `updated_at` | time | no | Last change of any kind. |
| `status_changed_at` | time | no | Last transition, or creation. |

"Writable" means assignable in a `before` hook and settable through `item:update`. Unset values read as `nil`.

## Methods

### `item:children(query)`

The work item's direct children matching an optional query, as a list. See [Queries](queries.md).

### `item:links(name, opts)`

The work items this one is linked to by the [link](project.md#links) of that name, as a list, in the order the links were made. `opts` is optional:

- `inverse`: `true` for the other side of the link. With `blocks`, `item:links("blocks")` are the work items it blocks, and `item:links("blocks", { inverse = true })` those that block it.

A guard that keeps blocked work from starting:

```lua
local function not_blocked(item)
  for _, blocker in item:links("blocks", { inverse = true }) do
    if blocker.status ~= "done" then
      return false, ("Blocked by %s"):format(blocker.key)
    end
  end
end
```

Fails if the config declares no link of that name, or the link has no `inverse` to ask for. Automations can read links, but not add or remove them.

### `item:transition(status, opts)`

Moves the work item to `status`, through the first transition listed that allows it. `opts` is optional:

- `via`: the name of the transition to use instead. The move fails if that transition doesn't allow it.
- `comment`: a comment attached to the change.
- `fields`: field values to set in the same change, for `ask` and `requires`.

```lua
item:transition("doing", { via = "send_back", comment = "Tests fail on Safari" })
```

Fails if no transition allows the move, or if a hook, guard or `requires` rejects it. A failure raises a Lua error, so the calling hook, job or command stops unless it uses `pcall`.

### `item:update(attrs, opts)`

Sets writable attributes and fields in one change:

```lua
item:update { tags = { "urgent" }, fields = { area = "web" } }
item:update({ fields = { sprint = next_sprint } }, { comment = "Carried over" })
```

`q.none` clears a value: `item:update { fields = { sprint = q.none } }`. `opts` takes `comment`. Fails the same way `item:transition` does.

## Functions

### `work_items.find(query, opts)`

The project's work items matching the query, as a list, oldest first. See [Queries](queries.md). `opts` is optional:

- `sort`: names as a view's `sort` takes them, `"-"` for descending: `{ "starts_on" }`, `{ "-priority", "key" }`. Select fields sort in their options' order; work items without a value come last either way.
- `limit`: at most this many work items.

```lua
local next_sprint = work_items.find({ type = "sprint", status = "planned" }, { sort = { "starts_on" }, limit = 1 })[1]
```

### `work_items.count(query)`

The number of the project's work items matching the query. It counts without loading the work items, so use it whenever only the number matters, rather than `#work_items.find(query)` or `#item:children(query)`. Count a work item's children with `parent`:

```lua
if work_items.count { parent = item, status = OPEN } > 0 then
  return false, "Finish the subtasks first"
end
```

### `work_items.create{...}`

Creates a work item and returns it.

```lua
work_items.create { type = "task", parent = item, title = line }
```

Takes `type` and `title`, which are required, plus any writable attribute and `fields`. The work item starts in its workflow's `initial` status.

## Planning

Sprints, releases and milestones are work items of their own types, linked through `f.work_item` fields. See [Planning](planning.md).
