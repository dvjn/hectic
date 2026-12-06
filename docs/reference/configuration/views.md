# Views

A view shows a set of tasks: as a list, a board, or a backlog you order by hand. Views are declared under `views` and shared by everyone in the project.

```lua
views = {
  board = h.view {
    label = "Board",
    layout = "board",
    query = { type = { "story", "bug" } },
    columns = "status",
    swimlanes = "assignee",
    show = { "assignee", "estimate", "tags" },
  },

  bugs = h.view {
    label = "Bugs",
    layout = "backlog",
    query = { type = "bug", status = { "new", "confirmed" } },
    show = { "severity", "area" },
  },
},

home = "board",
```

`home` names the view a project opens on.

## `h.view{...}`

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `layout` | `"list"`, `"board"` or `"backlog"` | required | How the tasks are shown. |
| `label` | string | required | Display name. |
| `query` | query | every task | Which tasks are in the view. See [Queries](queries.md). |
| `show` | list of names | title only | Attributes and fields shown on each row or card. Computed fields are allowed. |
| `sort` | list of names | creation order | `list` only. Prefix a name with `-` for descending: `{ "-due", "key" }`. |
| `columns` | name or list | required for `board` | See [Columns](#columns). |
| `swimlanes` | name or list | none | `board` only. Rows across the columns, given like `columns`. |

## Layouts

- `list`: rows, in `sort` order.
- `board`: cards in columns, and in swimlanes if set. Cards in each column keep the order people drag them into.
- `backlog`: a single list ordered by hand. New tasks that match the query join at the bottom; tasks that stop matching leave it.

Each view keeps its own order. Moving a task in one backlog or board does not move it in another.

## Columns

### By an Attribute or Field

```lua
columns = "status",
```

One column for each value: each status in workflow order, each option of a select field, each person, each tag, or each parent task. Works for `status`, `tags`, `parent`, and `f.select`, `f.user`, `f.task` and `f.cycle` fields. An `f.cycle` field gives one column per cycle of its kind that isn't past.

Dropping a card in a column sets that value: a transition for `status`, an update for the rest. The move goes through hooks, guards and `requires` like any other change, and is refused the same way.

### Declared One by One

```lua
columns = {
  { label = "To Do", where = { status = "todo" } },
  { label = "In Progress", where = { status = { "doing", "review" } } },
  { label = "Done", where = { status = { "done", "wontdo" } } },
},
```

| Key | Type | Meaning |
| --- | --- | --- |
| `label` | string | Column heading. |
| `where` | query | Which of the view's tasks go in this column. |
| `drop` | table | Attributes or `fields` that dropping a card here sets, such as `fields = { area = "api" }`. |

A task that matches no column is not shown. A task that matches several shows in the first.

Statuses come from `where`. A card dropped on a column can move into any status its `where` names, through any transition that leads there from the card's status:

- One transition: the card moves.
- Several: the board asks which, listing named transitions by label and the rest as "Move to" the status.
- None: the column refuses the card.

Dropping a card in its own column offers moves into the column's other statuses, so Doing → Review works within In Progress. A column that doesn't name statuses never changes a card's status.

When `where` holds a single value for a field, `drop` can be left out: dropping sets that value. `drop` can't set `status`.

### Rules for One Board

A change made from a board records it in `change.source`, so a hook can apply only there:

```lua
h.before("task.transition", { to = "doing" }, function(task, change)
  if change.source.view == "board" and tasks.count { status = "doing" } >= 3 then
    return false, "The board allows 3 cards in doing"
  end
end),
```

`change.source` has `kind`: `"user"` for a change someone made, with `view` naming the view when they made it from one, or `"hook"` for a change an `after` hook made.

## The Viewer

`q.me()` in a view's query stands for whoever is looking at it, so one view can show each person their own work:

```lua
mine = h.view {
  label = "My Work",
  layout = "list",
  query = { assignee = q.me(), status = { "todo", "doing", "review" } },
  sort = { "-updated_at" },
},
```

`q.me()` works only in view queries.
