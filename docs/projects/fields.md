# Fields

Every work item has a title, a description and tags. Everything else is a field: declared under `fields`, by name, and read and written through `item.fields.<name>`. Field kinds and presets come from `require("hectic.fields")`, imported as `f`. Common fields such as an assignee or a due date come ready-made as [field presets](#field-presets).

```lua
fields = {
  estimate = f.number { label = "Estimate", min = 0, types = { "story", "task" } },
  area = f.select {
    label = "Area",
    options = {
      { "api", label = "API" },
      { "web", label = "Web" },
      { "infra", label = "Infrastructure" },
    },
  },
  severity = f.select {
    label = "Severity",
    types = { "bug" },
    required = true,
    options = {
      { "low", label = "Low" },
      { "high", label = "High" },
      { "critical", label = "Critical" },
    },
  },
},
```

A field name may not repeat a built-in attribute name (`status`, `title`, `tags` and so on), because both share the query namespace.

## Options Every Stored Field Takes

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `label` | string | required | Display name. |
| `types` | list of type names | all types | Types that have this field. Other types never hold a value for it. |
| `statuses` | list of status names | all statuses | Statuses in which a work item has this field. In any other status it never holds a value: setting one is refused, and moving out clears it, which the move's history records. Can't be combined with `required`. |
| `required` | boolean | `false` | Must have a value when a work item is created, and cannot be cleared. |
| `automations` | function | none | Given the field's name, returns hooks, jobs and commands that come with the field. See [Writing your own](#writing-your-own). |

To require a field only on some transitions, use `requires` in the workflow instead. A transition can ask for or require a field with `statuses` only if the field applies in every status the transition moves to:

```lua
reason = f.text { label = "Close Reason", statuses = { "wontdo" } },
-- in the workflow:
{ from = "*", to = "wontdo", ask = { "reason", "comment" }, requires = { "reason" } },
```

## Kinds

### `f.text{...}`

A string. `multiline = true` shows a multi-line editor. Empty strings are stored as no value.

### `f.number{...}`

A number. `min` and `max` bound it, inclusive. `integer = true` rejects fractions.

### `f.select{...}`

One of a fixed list of options. Each option is an entry: its key first, then a required `label`.

```lua
area = f.select {
  label = "Area",
  options = {
    { "api", label = "API" },
    { "web", label = "Web" },
    { "infra", label = "Infrastructure" },
  },
},
```

- The key is the value code and queries use: `item.fields.area == "api"`, `{ area = "web" }`.
- The label is what the UI shows. It can change at any time; changing a key is a change to existing work items.
- The list order is the display and sort order: sorting by `severity` gives low, high, critical.

### `f.date{...}`

A calendar date with no time of day. In Lua it is a date value; see [Values](values.md).

### `f.list{...}`

An ordered list of short text items, edited one item per row. `min` and `max` bound how many items it holds. An empty list counts as no value, so `required` and `requires` need at least one item.

```lua
no_gos = f.list { label = "No-Gos", min = 1 },
```

In Lua it is a list of strings. In queries it matches when any item matches, like `tags`.

### `f.user{...}`

A person. `multiple = true` holds several. In Lua it is a user value, or a list of them; see [Values](values.md#users).

### `f.work_item{...}`

A reference to another work item in the project. `to` limits which types it can point to; `multiple = true` holds several.

```lua
key_result = f.work_item { label = "Key Result", to = { "key_result" }, types = { "story" } },
```

In Lua it is a work item, or a list of them; `nil` when it holds none. The work item it points to doesn't show it, unless the field has an [inverse](#inverse).

A field that holds one is in the work item's side panel. Fields with `multiple` are lists under its description, in Links.

For what a work item is part of, such as the story a task is under, use its [parent](project.md#hierarchy).

`choices` is a query for the work items its picker offers, such as `choices = { status = { "planned", "active" } }` for sprints still to come. Without it, the picker offers every work item of the `to` types. It only shapes the picker: a rule that refuses other work items belongs in a `before` hook.

#### Inverse

`inverse` names the field that shows the same thing from the other work item:

```lua
blocks = f.work_item { label = "Blocks", multiple = true, inverse = "blocked_by" },
blocked_by = f.work_item { label = "Blocked By", multiple = true },

sprint = f.work_item { label = "Sprint", types = { "story", "bug" }, to = { "sprint" }, inverse = "stories" },
stories = f.work_item { label = "Stories", multiple = true },

related = f.work_item { label = "Related", multiple = true, inverse = "related" },
```

When APP-1 blocks APP-2, APP-2 is blocked by APP-1. Both are fields like any other: people change either one, and views, queries and Lua read either one. A field that names itself reads the same from both work items.

- Write `inverse` on one of the two. That one's `types` and `to` hold for the other turned around, so leave them out there. Everything else, such as `multiple` and `choices`, each field sets for itself.
- Changing one field changes the other work item too, in the same change: both histories note it, and `work_item.update` hooks run for both. On the other work item, `before` hooks can refuse the change but not edit it.
- The other work item's rules hold. If a story must have a sprint, it can't be taken out of the sprint's stories.
- Without `multiple`, a field holds one. Adding a story to a sprint takes it out of the one it was in.
- A work item can't point to itself, and a field holds at most 500.
- A work item can't be deleted while a field that holds one points to it, as a sprint with stories. Fields of several drop it.
- Saving a config that adds an `inverse` fills in both fields from what either one holds.

A guard that keeps blocked work from starting, and a query for what's blocked:

```lua
local function not_blocked(item)
  for _, blocker in item.fields.blocked_by or {} do
    if blocker.status ~= "done" then
      return false, ("Blocked by %s"):format(blocker.key)
    end
  end
end

blocked = h.view { label = "Blocked", layout = "list", query = { blocked_by = { status = q.ne("done") } } },
```

#### In Queries

In queries a work item field also takes a query on the work item it points to: `{ sprint = { status = "active" } }` finds work items in the active sprint. Sprints, releases and milestones are built this way; see [Planning](planning.md).

## Computed Fields

```lua
progress = f.computed {
  label = "Progress",
  value = function(item)
    local total = work_items.count { parent = item }
    if total == 0 then
      return nil
    end
    return work_items.count { parent = item, status = "done" } / total
  end,
},
```

`f.computed{ label, value }` declares a field whose value is `value(item)`. `label` is required, as on every field. The function may return a string, number, boolean, date, time, duration or `nil`.

- Values are calculated when a work item is read. They are never stored.
- Computed fields are read-only: assigning `item.fields.<name>` is an error.
- Computed fields cannot be used in queries. A query naming one is an error.
- Lists and boards can sort by computed fields; the sort happens after the values are calculated.
- Keep computed functions free of side effects: they may run at any time, any number of times.

## Field Presets

Presets are ready-made fields that bring what they need with them: the field itself, and the hooks that make it useful. They come from `hectic.fields` with the field kinds. Give each a name:

```lua
fields = {
  assignee = f.assignee { assign_on = { "doing" } },
  due = f.due {},
  estimate = f.estimate { scale = { 1, 2, 3, 5, 8 }, types = { "story" } },
},
```

Every preset sets a `label` of its own ("Assignee", "Due", "Estimate"), and takes the [options every stored field takes](#options-every-stored-field-takes), so `label` can replace it.

### `f.assignee{...}`

An `f.user` field for who is doing the work.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `multiple` | boolean | `false` | Allow several assignees. |
| `assign_on` | list of status names | none | Moving an unassigned work item into one of these statuses assigns whoever moved it. |

### `f.due{...}`

An `f.date` field for when the work is due.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `overdue_tag` | string | none | Tag added every morning to work items past their date, and removed once they are done. |
| `done` | list of status names | none | Statuses that count as done for `overdue_tag`. |

### `f.estimate{...}`

An `f.number` field for the size of the work.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `scale` | list of numbers | any number from 0 | The values allowed, such as `{ 1, 2, 3, 5, 8 }`. |

### Writing Your Own

A preset is a function that returns a field. A field's `automations` option is called with the name the field was given, so its hooks can read the right field:

```lua
local function reviewer(opts)
  return f.user {
    label = "Reviewer",
    automations = function(name)
      return {
        h.before {
          name = "Fill on Start",
          on = "work_item.transition",
          to = opts.on,
          run = function(item)
            if not item.fields[name] then
              return false, "Pick a reviewer first"
            end
          end,
        },
      }
    end,
  }
end

fields = {
  reviewer = reviewer { on = "review" },
},
```

A field's automations run as if they were listed in the project's `automations`, before the project's own.
