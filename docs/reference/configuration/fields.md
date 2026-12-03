# Fields

Every task has a title, a description and tags. Everything else is a field: declared under `fields`, by name, and read and written through `task.fields.<name>`. Common fields such as an assignee or a due date come ready-made as [field presets](#field-presets).

```lua
fields = {
  estimate = h.number { label = "Estimate", min = 0, types = { "story", "task" } },
  area = h.select {
    label = "Area",
    options = {
      { "api", label = "API" },
      { "web", label = "Web" },
      { "infra", label = "Infrastructure" },
    },
  },
  severity = h.select {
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
| `required` | boolean | `false` | Must have a value when a task is created, and cannot be cleared. |
| `automations` | function | none | Given the field's name, returns hooks, jobs and commands that come with the field. See [Writing your own](#writing-your-own). |

To require a field only on some transitions, use `requires` in the workflow instead.

## Kinds

### `h.text{...}`

A string. `multiline = true` shows a multi-line editor. Empty strings are stored as no value.

### `h.number{...}`

A number. `min` and `max` bound it, inclusive. `integer = true` rejects fractions.

### `h.select{...}`

One of a fixed list of options. Each option is an entry: its key first, then a required `label`.

```lua
area = h.select {
  label = "Area",
  options = {
    { "api", label = "API" },
    { "web", label = "Web" },
    { "infra", label = "Infrastructure" },
  },
},
```

- The key is the value code and queries use: `task.fields.area == "api"`, `{ area = "web" }`.
- The label is what the UI shows. It can change at any time; changing a key is a change to existing tasks.
- The list order is the display and sort order: sorting by `severity` gives low, high, critical.

### `h.date{...}`

A calendar date with no time of day. In Lua it is a date value; see [Values](values.md).

### `h.list{...}`

An ordered list of short text items, edited one item per row. `min` and `max` bound how many items it holds. An empty list counts as no value, so `required` and `requires` need at least one item.

```lua
no_gos = h.list { label = "No-Gos", min = 1 },
```

In Lua it is a list of strings. In queries it matches when any item matches, like `tags`.

### `h.user{...}`

A person. `multiple = true` holds several. In Lua it is a user value, or a list of them; see [Values](values.md#users).

### `h.task{...}`

A reference to another task in the project. `to` limits which types it can point to; `multiple = true` holds several.

```lua
key_result = h.task { label = "Key Result", to = { "key_result" }, types = { "story" } },
```

In Lua it is a task, or a list of them. The reference goes one way: the task pointed to doesn't see it, except through a query such as `h.tasks { key_result = kr }`.

### `h.cycle{...}`

A cycle of one kind. `kind` is required:

```lua
sprint = h.cycle { label = "Sprint", kind = "sprint", types = { "story", "bug" } },
```

In Lua it is a cycle. In queries it also takes a query on the cycle, such as `{ sprint = { state = "running" } }`. See [Cycles](cycles.md#linking-tasks-to-cycles).

## Computed Fields

```lua
progress = h.computed {
  label = "Progress",
  value = function(task)
    local kids = task:children()
    if #kids == 0 then
      return nil
    end
    return #task:children { status = "done" } / #kids
  end,
},
```

`h.computed{ label, value }` declares a field whose value is `value(task)`. `label` is required, as on every field. The function may return a string, number, boolean, date, time, duration or `nil`.

- Values are calculated when a task is read. They are never stored.
- Computed fields are read-only: assigning `task.fields.<name>` is an error.
- Computed fields cannot be used in queries. A query naming one is an error.
- Lists and boards can sort by computed fields; the sort happens after the values are calculated.

### When Values Are Recalculated

Hectic notes what a computed field's function reads: attributes, fields, `task:children{...}` and the like, and `h.now()` or `h.today()`. The value is recalculated only when something it read has changed. A function that reads the clock is time-based, and its value is recalculated every time it is shown.

Keep computed functions free of side effects: they may run at any time, any number of times.

## Field Presets

Presets are ready-made fields that bring what they need with them: the field itself, and the hooks that make it useful. Import them from `hectic.fields` and give each a name:

```lua
local f = require("hectic.fields")

fields = {
  assignee = f.assignee { assign_on = { "doing" } },
  due = f.due {},
  estimate = f.estimate { scale = { 1, 2, 3, 5, 8 }, types = { "story" } },
},
```

Every preset sets a `label` of its own ("Assignee", "Due", "Estimate"), and takes the [options every stored field takes](#options-every-stored-field-takes), so `label` can replace it.

### `f.assignee{...}`

A `h.user` field for who is doing the work.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `multiple` | boolean | `false` | Allow several assignees. |
| `assign_on` | list of status names | none | Moving an unassigned task into one of these statuses assigns whoever moved it. |

### `f.due{...}`

A `h.date` field for when the work is due.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `overdue_tag` | string | none | Tag added every morning to tasks past their date, and removed once they are done. |
| `done` | list of status names | none | Statuses that count as done for `overdue_tag`. |

### `f.estimate{...}`

A `h.number` field for the size of the work.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `scale` | list of numbers | any number from 0 | The values allowed, such as `{ 1, 2, 3, 5, 8 }`. |

### Writing Your Own

A preset is a function that returns a field. A field's `automations` option is called with the name the field was given, so its hooks can read the right field:

```lua
local function reviewer(opts)
  return h.user {
    label = "Reviewer",
    automations = function(name)
      return {
        h.before("task.transition", { to = opts.on }, function(task)
          if not task.fields[name] then
            return h.reject("Pick a reviewer first")
          end
        end),
      }
    end,
  }
end

fields = {
  reviewer = reviewer { on = "review" },
},
```

A field's automations run as if they were listed in the project's `automations`, before the project's own.
