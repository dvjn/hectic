# Views

A view shows a set of work items: as a list, a board, a backlog you order by hand, or a calendar. Views are declared under `views` and shared by everyone in the project.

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

`home` names the view a project opens on. A project that declares no views has two: `board`, a board by status, and `list`.

## `h.view{...}`

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `layout` | `"list"`, `"board"`, `"backlog"` or `"calendar"` | required | How the work items are shown. |
| `label` | string | required | Display name. |
| `icon` | string | none | See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | none | See [Icons and Colors](project.md#icons-and-colors). |
| `query` | query | every work item | Which work items are in the view. See [Queries](queries.md). |
| `show` | list of names | title only | Attributes and fields shown on each row or card. Computed fields are allowed. |
| `card` | `h.card{...}` | the project's | `board` only, in place of `show`. What its cards show, and how. See [Cards](#cards). |
| `sort` | list of names | creation order | `list` only. Prefix a name with `-` for descending: `{ "-due", "key" }`. See [Sorting](#sorting). |
| `starts` | name | none | `calendar` only. The day each work item starts on. See [Calendars](#calendars). |
| `ends` | name | none | `calendar` only. The day each work item ends on. A calendar needs `starts`, `ends` or both. |
| `columns` | name or list | required for `board` | See [Columns](#columns). |
| `swimlanes` | name or list | none | `board` only. Rows across the columns, given like `columns`. |
| `sections` | name or list | none | `list` and `backlog` only. Splits the rows into sections, given like `columns`. See [Sections](#sections). |
| `new` | list of types | every type | The types the view creates, the first by default. See [Creating Work Items](#creating-work-items). |
| `filters` | list of names | every filter | The quick filters the view offers, in this order; `{}` for none. See [Quick Filters](#quick-filters). |
| `filter_by` | list of names | every field | The fields the filter bar narrows by, and with `more`, those in its menu. See [Choosing the Fields](#choosing-the-fields). |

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

## Layouts

- `list`: rows, in `sort` order.
- `board`: [cards](#cards) in columns, and in swimlanes if set. A card dropped on a closed swimlane's heading goes to the column it's dropped under. Cards keep the order people drag them into: a line shows where a card will land, in its own cell or another. From the keyboard, Space picks up the focused card, ↑ and ↓ move it within a cell, ← and → to another column, Space or Enter drops it, and Esc puts it back.
- `backlog`: a single list ordered by hand, or in sections, each in that same order. Editors drag a row into place, or press Space to pick up the focused one, ↑ and ↓ to move it (past a section's first or last row, into the next section), and Space or Enter to drop it. New work items that match the query join at the bottom; work items that stop matching leave it, and come back to where they were. The order is the whole view's: a move while the filter bar narrows it puts the work item next to the rows it was dropped between.

- `calendar`: a month of days, each work item from its start to its end. See [Calendars](#calendars).

Each view keeps its own order. Moving a work item in one backlog or board does not move it in another.

## Sorting

A list's `sort` takes attributes and fields. Work items equal by the first name are ordered by the next, and in the end by creation, oldest first. Those without a value come last, with `-` too.

- `status` follows the workflow's order, and across several workflows the order of a board's [columns by status](#by-an-attribute-or-field). `type` and select fields follow the order they're listed in.
- `f.user` fields go by the person's name. `parent` and `f.work_item` fields go by the work item's key.
- Computed fields go by their value. Every work item in the view has it calculated, so a slow function makes a slow list.
- `description`, `tags`, `f.list` fields, and fields with `multiple = true` can't be sorted by.

[`work_items.find`](work-items.md#work_itemsfindquery-opts) sorts the same way, except that it doesn't take computed fields.

## Cards

A card is what a board draws for a work item, and what hovering a link to one previews.

```lua
return h.project {
  ...
  card = h.card {
    h.row { "key", "type", "status" },
    h.text { "title", lines = 2 },
    h.text { "description", lines = 2 },
    h.divider,
    h.row { "assignee", h.chip { "points", icon = "gauge" }, h.chip { "due", label = true, align = "right" } },
  },
}
```

```
┌──────────────────────────────────────┐
│ SHOP-12  Story  Doing                │
│ Save the cart between visits         │
│ Keep what's in it for 30 days, for   │
│ people signed in and for those who…  │
│ ──────────────────────────────────── │
│ Ana  [◔ 5]        [Due Dec 10, 2026] │
└──────────────────────────────────────┘
```

A card shows what it lists, in that order, a line for each entry. It takes the names `show` does, each once, and must have `title`.

| Entry | Shows |
| --- | --- |
| `"due"` | The value, as plain text. |
| `h.text { "due", ... }` | The same, with options: `lines`, the most lines it takes before it's cut short, and `align`. |
| `h.chip { "due", ... }` | The value in a small box on one line, for what's worth noticing. `label = true` puts the field's name before it, and `icon` and `color` replace the field's [icon](project.md#icons-and-colors). Takes `align` too. |
| `h.row { ... }` | Names, texts and chips side by side. What doesn't fit goes on the next line. |
| `h.divider` | A line across the card. |

- `align = "right"` puts an entry on the right; `"left"` is the default.
- Without `lines`, a text is shown in full, however long.
- An empty value takes no space, nor does a row or a divider left with nothing beside it.
- On a board, a card leaves out what its column or swimlane already says: the status in a column of one status, the assignee in a lane per assignee. Tags, and fields that hold several values, are always shown.
- Computed fields are calculated for each card a board shows, so a slow function makes a slow board.

The project's `card` is for all its boards and previews. A board can have its own; the previews there still show the project's:

```lua
board = h.view { label = "Board", layout = "board", columns = "status", card = h.card { "title", "assignee" } },
```

A board with `show` keeps the app's card, with what `show` lists under the title; `show` and `card` together are an error. Without a `card` anywhere, previews show the key, type, status, title and the start of the description. A board that uses the project's card shows no previews of its cards, since they'd say the same.

## Calendars

```lua
schedule = h.view {
  label = "Schedule",
  layout = "calendar",
  new = { "release" },
  query = { type = "release" },
  starts = "starts_on",
  ends = "ships_on",
  show = { "status" },
},
```

Each calendar names its own dates, so a project can have one calendar for development and another for QA, or one of due dates alone:

```lua
deadlines = h.view { label = "Deadlines", layout = "calendar", ends = "due" },
```

A calendar shows the weeks, Monday to Sunday, that hold a month, each work item from the day its `starts` holds to the day its `ends` holds, both days included. `starts` names an `f.date` field, or `created_at`, `updated_at` or `status_changed_at`; `ends` names an `f.date` field, and can't go with a timestamp. A timestamp falls on its day in UTC, the day `q.today()` reads.

- Each work item is a filled bar across its days. A bar that crosses a week continues on the next week's row, with an arrow at each end that isn't its own.
- A work item with one of the two dates is on that day alone, under the day's longer bars. Its title tip, and the day's list, say which date it has ("Ends Dec 2, no start").
- On a calendar with both `starts` and `ends`, a vertical line marks each date a work item has: on the left where it starts, on the right where it ends. A start alone has only the left one and fades out to the right; an end alone has only the right one and fades out to the left.
- An `ends` before the `starts` shows the work item on its start alone, with a warning, until someone fixes its dates.
- Each work item shows its title, then its `show`; `show = { "status" }` adds its status.
- A week shows four rows of work items. A day holding more shows three and "+N More", which lists all of that day's work items in a popover; they can be opened or dragged from there.
- The month is in the address, `?month=2026-12`, so a month can be linked to; the view opens on this month, and an address naming no month is not found. Today, and the arrows beside the month, move between months.
- Dragging a work item to another day moves the dates it has by as many days, so a bar keeps its length, and a work item with only an end moves its end. A bar moves by the day it's held by: the day under the pointer stays under it. The change goes through hooks, guards and `requires` like any other update, and is refused the same way.
- Work items with neither date are listed under the month, under No Date, a page at a time like a list's rows. The list starts closed; opening it is remembered in the browser. Dragging one onto a day sets its `starts`, or its `ends` on a calendar with no `starts`.
- With `new`, each day has a button that starts a work item on it, its `starts` filled in, or its `ends` on a calendar with no `starts`.
- A calendar by `created_at`, `updated_at` or `status_changed_at` shows when things happened: its work items can't be dragged, and it has no No Date list or day buttons.
- `columns`, `swimlanes`, `sections` and `sort` don't apply to a calendar. The filter bar does.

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
| `show` | What each heading shows of the work item it stands for. Computed fields are allowed. |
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
| `icon` | string | See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | See [Icons and Colors](project.md#icons-and-colors). |
| `where` | query | Which of the view's work items go in this column. |
| `drop` | table | What dropping a card here sets: `fields`, `tags` and `parent`. See below. |

A work item that matches no column is not shown. A work item that matches several shows in the first.

Statuses come from `where`. A card dropped on a column can move into any status its `where` names, through any transition that leads there from the card's status:

- One transition: the card moves.
- Several: the board asks which, listing named transitions by label and the rest as "Move to" the status.
- None: the column refuses the card.

Dropping a card in its own column offers moves into the column's other statuses, so Doing → Review works within In Progress. A column that doesn't name statuses never changes a card's status.

When `where` holds a single value for a field, `drop` can be left out: dropping sets that value. Otherwise `drop` says what to set:

```lua
{ label = "Checkout", where = { parent = "APP-12" }, drop = { parent = "APP-12", tags = { "shop" }, fields = { area = "web" } } },
```

- `tags` replaces the card's tags.
- `parent` takes a work item's key.
- `q.none` clears either one.
- `drop` can't set `status`.

A work item created with a column's "+" starts with the same values.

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

`q.me()` works only in view queries and [quick filters](#quick-filters).

## The Filter Bar

Above its work items, every view has a bar that narrows it further: by text in the title or key, by its fields, and by [quick filters](#quick-filters). The view [chooses the fields](#choosing-the-fields).

Within a field, a work item matches any of the values chosen; across fields, all of them. The bar is in the address, so a narrowed view can be linked to:

| Field | Values | In the address |
| --- | --- | --- |
| `status`, `type`, `f.select` | Names and keys | `status=todo,doing` |
| `f.user` | Handles, and `me` for whoever is looking | `assignee=me,ada` |
| `tags`, `f.list` | Tags or items, matching when a work item holds any of them | `tags=urgent,web` |
| `parent`, `f.work_item` | Work item keys | `sprint=SPRINT-4` |
| `f.date` | A range of days, or `before-today`, `today` or `next-7-days` | `due=before-today`, `due=2027-01-01..2027-01-31` |
| `f.number` | A range | `points=3..8` |

- `none` stands for no value, in every field but `status` and `type`: `due=before-today,none`.
- A range includes both its ends, and either can be left out: `points=3..`, `due=..2027-01-31`.
- `before-today`, `today` and `next-7-days` (today and the six days after it) move with the day `q.today()` reads, so a link keeps its meaning.
- In a tag or item, a comma is written `\,` and a backslash `\\`. A tag named "none" is `\none`.
- A value the project doesn't have, or that can't be read, is ignored.
- A work item field offers every work item it can point to, whatever its `choices`, so past sprints can be found too.

### Choosing the Fields

```lua
board = h.view {
  label = "Board",
  ...
  filter_by = { "assignee", "sprint", more = { "due", "tags" } },
},
```

- The names are on the bar, in this order, and those in `more` in its More menu. A field from the menu moves onto the bar once it's used.
- Without `more`, there's no menu. `{}` leaves only the text and the quick filters.
- What isn't listed isn't offered, and is ignored in an address.
- It takes `status`, `type`, `tags`, `parent`, and the field kinds in the table above.

A view without `filter_by` offers all of them: `status`, `type`, select and user fields, `tags`, `parent`, then work item, date, number and list fields. The first five are on the bar and the rest under More.

## Quick Filters

```lua
filters = {
  mine = h.filter { label = "Mine", where = { assignee = q.me() } },
  unassigned = h.filter { label = "Unassigned", where = { assignee = q.none } },
  overdue = h.filter { label = "Overdue", where = { due = q.lt(q.today()), status = { "todo", "doing" } } },
},
```

`filters`, beside `views` in the project, declares narrowings the views offer as toggles in their filter bar. Each takes:

| Key | Type | Meaning |
| --- | --- | --- |
| `label` | string | required. The toggle's text. |
| `icon` | string | See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | See [Icons and Colors](project.md#icons-and-colors). |
| `where` | query | required. Which work items the filter keeps, in the same language as a view's `query`, `q.me()` included. |

Every view offers all of them, in order of name, unless it names its own:

```lua
views = {
  board = h.view { label = "Board", ..., filters = { "overdue", "mine" } }, -- these two, in this order
  archive = h.view { label = "Archive", ..., filters = {} }, -- none
},
```

A view keeps the work items its own query, the bar's fields and text, and every filter that's on all match. The filters that are on are in the address, `?filters=mine,overdue`, so a narrowed view can be linked to; a filter the view doesn't offer is ignored there. Agents pass any of the project's to `search_work_items` by name.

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
