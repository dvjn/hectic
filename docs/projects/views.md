# Views

A view shows a set of work items: as a list, a board, or a backlog you order by hand. Views are declared under `views` and shared by everyone in the project.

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
| `layout` | `"list"`, `"board"` or `"backlog"` | required | How the work items are shown. |
| `label` | string | required | Display name. |
| `query` | query | every work item | Which work items are in the view. See [Queries](queries.md). |
| `show` | list of names | title only | Attributes and fields shown on each row or card. Computed fields are allowed. |
| `sort` | list of names | creation order | `list` only. Prefix a name with `-` for descending: `{ "-due", "key" }`. |
| `columns` | name or list | required for `board` | See [Columns](#columns). |
| `swimlanes` | name or list | none | `board` only. Rows across the columns, given like `columns`. |
| `sections` | name or list | none | `list` and `backlog` only. Splits the rows into sections, given like `columns`. See [Sections](#sections). |
| `new` | list of types | every type | The types the view creates, the first by default. See [Creating Work Items](#creating-work-items). |
| `filters` | list | none | Named narrowings of the view, shown as tabs over it, the first by default. See [Filters](#filters). |

## Creating Work Items

`new` lists the types a view creates. The first is the default; the others are a choice when creating.

```lua
plan = h.view {
  label = "Plan",
  layout = "backlog",
  new = { "feature", "bug", "release" },
  ...
},
```

## Filters

```lua
releases = h.view {
  label = "Releases",
  layout = "list",
  query = { type = "release" },
  filters = {
    { "upcoming", label = "Upcoming", where = { status = { "planned", "open", "frozen" } } },
    { "shipped", label = "Shipped", where = { status = "shipped" } },
    { "all", label = "All" },
  },
},
```

`filters` splits a view into tabs over it. Each filter starts with its name, unique within the view, and takes:

| Key | Type | Meaning |
| --- | --- | --- |
| `label` | string | required. The tab's text. |
| `where` | query | Which of the view's work items the filter keeps, in the same language as `query`, `q.me()` included. Without it, the filter shows the whole view. |

The first filter is what the view opens on. Each has its own address, `?filter=shipped`, so a tab can be linked to or opened in a new one. A filter only narrows: a board keeps its columns, swimlanes and drops, and sections and paging work on the work items the filter keeps.

## Layouts

- `list`: rows, in `sort` order.
- `board`: cards in columns, and in swimlanes if set. Cards in each column keep the order people drag them into.
- `backlog`: a single list ordered by hand. New work items that match the query join at the bottom; work items that stop matching leave it.

Each view keeps its own order. Moving a work item in one backlog or board does not move it in another.

## Columns

### By an Attribute or Field

```lua
columns = "status",
```

One column for each value: each status of the workflows of the types the query names (every workflow when it names none), in workflow order, each option of a select field, each person, each tag, or each parent work item. Works for `status`, `tags`, `parent`, and `f.select`, `f.user` and `f.work_item` fields.

- `parent`: one column per work item the view's work items are children of.
- `f.work_item`: one column per work item the view's work items point to, and, when the field has `to`, per open work item of those types: every sprint not yet over, say. A work item is open while its status has a transition out of it.

Grouping by `parent` or an `f.work_item` field also takes a table, to show the target work item in each heading and to choose the targets:

```lua
sections = { by = "sprint", show = { "status", "starts_on", "ends_on", "goal" }, work_items = { status = { "planned", "active" } } },
```

| Key | Meaning |
| --- | --- |
| `by` | The attribute or field to group by. |
| `show` | What each heading shows of the work item it stands for. |
| `work_items` | A query choosing the target work items, in place of the open ones. Work items the view's work items point to are always kept, so none goes missing. |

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
| `where` | query | Which of the view's work items go in this column. |
| `drop` | table | Attributes or `fields` that dropping a card here sets, such as `fields = { area = "api" }`. |

A work item that matches no column is not shown. A work item that matches several shows in the first.

Statuses come from `where`. A card dropped on a column can move into any status its `where` names, through any transition that leads there from the card's status:

- One transition: the card moves.
- Several: the board asks which, listing named transitions by label and the rest as "Move to" the status.
- None: the column refuses the card.

Dropping a card in its own column offers moves into the column's other statuses, so Doing → Review works within In Progress. A column that doesn't name statuses never changes a card's status.

When `where` holds a single value for a field, `drop` can be left out: dropping sets that value. `drop` can't set `status`.

### Rules for One Board

A change made from a board records it in `change.source`, so a hook can apply only there:

```lua
h.before {
  name = "WIP Limit on the Board",
  on = "work_item.transition",
  to = "doing",
  run = function(item, change)
    if change.source.view == "board" and work_items.count { status = "doing" } >= 3 then
      return false, "The board allows 3 cards in doing"
    end
  end,
},
```

`change.source` has `kind`:

- `"user"`: someone made the change, with `view` naming the view when they made it from one, or `app` naming the [agent](../agents.md) they made it through.
- `"hook"`: an `after` hook made it, with `name` naming the hook.
- `"job"` or `"command"`: a scheduled job, `h.timed` among them, or a command made it, with `name` naming it.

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

## Sections

```lua
backlog = h.view {
  label = "Backlog",
  layout = "backlog",
  query = { type = { "story", "bug" }, status = { "todo", "doing", "review" } },
  sections = { by = "sprint", show = { "status", "ends_on" } },
  show = { "status", "points" },
},
```

`sections` splits a list or backlog into sections, one under the other. It takes the same values as `columns`, and makes the same groups: a sprint backlog with `sections = "sprint"`, a triage list with `sections = "priority"`, epics with their stories with `sections = "parent"`, or a roadmap by milestone with an `f.work_item` field.

- Each section heads its rows with its name and how many work items it holds. When `show` lists a number field, the first one is totalled.
- Dragging a row into another section sets that section's value, the same way a drop on a column does, through hooks, guards and `requires`.
- Sections by `parent` or an `f.work_item` field are headed by the target work item's title, then its `show`: "Sprint 2 Active · Ends Dec 10, 2026 · 4 items · 16 points". Dates read with their field's label. Add `"key"` to `show` to put the key before the title.
- A list keeps its `sort` within each section.
