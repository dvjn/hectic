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
| `icon` | string | none | See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | none | See [Icons and Colors](project.md#icons-and-colors). |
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

One of a fixed list of options. Each option is an entry: its key first, then a required `label` and optionally an [`icon` and a `color`](project.md#icons-and-colors).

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

Another work item in the project, or several: the sprint a story is planned into, the work items a bug blocks. For what a work item is part of, such as the story a task is under, use its [parent](project.md#hierarchy).

```lua
sprint = f.work_item { label = "Sprint", types = { "story", "bug" }, to = { "sprint" }, inverse = "stories" },
stories = f.work_item { label = "Stories", multiple = true },

blocks = f.work_item { label = "Blocks", multiple = true, inverse = "blocked_by" },
blocked_by = f.work_item { label = "Blocked By", multiple = true },

related = f.work_item { label = "Related", multiple = true, inverse = "related" },
```

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `to` | list of type names | all types | Types it can point to. |
| `multiple` | boolean | `false` | Holds several. |
| `choices` | query | every work item of the `to` types | The work items its picker offers, such as `{ status = { "planned", "active" } }` for sprints still to come. It only shapes the picker: a rule that refuses other work items belongs in a `before` hook. |
| `inverse` | field name | none | The field on the other work item that points back. |

A field that holds one is in the work item's side panel. Fields of several are listed under its description, in Links.

In Lua it is a work item, or a list of them; `nil` when it holds none:

```lua
local function not_blocked(item)
  for _, blocker in item.fields.blocked_by or {} do
    if blocker.status ~= "done" then
      return false, ("Blocked by %s"):format(blocker.key)
    end
  end
end
```

Queries take a work item, or a query on the ones it points to. `{ sprint = { status = "active" } }` is what's in the active sprint, and `{ blocked_by = { status = q.ne("done") } }` is what's blocked. Sprints, releases and milestones are built this way; see [Planning](planning.md).

**Pointing back.** Without `inverse`, the work item pointed to doesn't show it. With it, the two fields change together: put a story in a sprint and it's in the sprint's stories, or add it to the sprint's stories and its sprint is set. A field that names itself, as `related` does, reads the same from both.

- Write `inverse` on one of the two fields. Its `types` and `to` hold for the other turned around, so leave them out there.
- A field that holds one lets go of the one it had: a story added to a sprint leaves its last one.
- It's a change to both work items. Both histories note it, both are held to their own rules, and `work_item.update` hooks run for both. On the one pointed to, `before` hooks can refuse the change but not edit it.
- A work item can't point to itself, and a field holds at most 500.
- Adding `inverse` to a config fills in both fields from what either one holds.

**Deleting.** A work item that others point to can't be deleted until they're changed, as a sprint with stories in it. A field of several that has an inverse lets go of it instead: deleting a story takes it out of its sprint's stories.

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

`f.computed{ label, value }` declares a field whose value is `value(item)`. `label` is required, `icon` and `color` are optional, as on every field. The function may return a string, number, boolean, date, time, duration or `nil`.

- Values are calculated when a work item is read. They are never stored.
- Computed fields are read-only: assigning `item.fields.<name>` is an error.
- Computed fields cannot be used in queries. A query naming one is an error.
- A list view can [sort](views.md#sorting) by computed fields.
- A date shows as date fields do, a time with its day, and a duration in days, hours, minutes and seconds: `1d 12h`.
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
