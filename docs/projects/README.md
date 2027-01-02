# Projects

Each Hectic project is configured and extended in one Lua file: work types, fields, workflows, planning, automations that react to changes, and the views that show it all. A new project starts from a small working config; edit it from the project menu with Configure Project.

## Pages

- [Project](project.md): `h.project`, work types and hierarchy.
- [Fields](fields.md): custom and computed fields.
- [Workflows](workflows.md): statuses, transitions, guards and `requires`.
- [Planning](planning.md): sprints, Shape Up cycles, releases and milestones, as work item types, moving on their dates when they have them.
- [Automations](automations.md): `before` and `after` hooks, scheduled jobs and commands.
- [Views](views.md): lists, boards, backlogs and calendars, and what cards show.
- [Work Items](work-items.md): the work item object, creating and changing work items.
- [Queries](queries.md): finding work items with `work_items.find` and `item:children`.
- [Values](values.md): times, dates, durations and users.

## A Minimal Project

A configuration returns a single `h.project{...}` value.

```lua
local h = require("hectic")

return h.project {
  key = "APP",
  name = "App",
  types = {
    task = { label = "Task" },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "done", label = "Done" },
      },
      transitions = {
        { from = "*", to = "*" },
      },
    },
  },
}
```

Everything shown in the UI is labelled in the configuration: types, statuses, fields and views each take a required `label`. Hectic never makes up a display name from a key.

Hectic checks the whole configuration when it loads: unknown keys, references to undeclared types, fields, statuses or workflows, and queries on unknown or computed fields are all errors. A configuration with errors is reported with its line and message, and the last working version stays in effect.

## A Tour

### Work Types

Model your work the way your team talks about it.

```lua
types = {
  epic = { label = "Epic", icon = "mountain", children = { "story", "bug" } },
  story = { label = "Story", icon = "book", children = { "task" } },
  bug = { label = "Bug", icon = "bug", children = { "task" }, workflow = "triage" },
  task = { label = "Task", icon = "check" },
},
```

### Workflows

Shape how work moves and what it needs before it moves.

```lua
transitions = {
  { from = "todo", to = "doing" },
  { from = "doing", to = "review" },
  { from = "review", to = "done", guard = no_open_children },
  { from = "*", to = "wontdo", requires = { "reason" } },
},
```

### Planning

Plan in sprints, Shape Up cycles, releases, or a rhythm of your own. A sprint is a type with dates and a workflow, keyed on its own, that moves on its dates.

```lua
types = {
  story = { label = "Story" },
  sprint = { label = "Sprint", workflow = "sprint", key = "SPRINT" }, -- SPRINT-1, SPRINT-2, …
},

fields = {
  sprint = f.work_item { label = "Sprint", to = { "sprint" }, types = { "story" } },
  starts_on = f.date { label = "Starts", types = { "sprint" } },
  ends_on = f.date { label = "Ends", types = { "sprint" } },
},

automations = {
  h.timed {
    name = "Sprint Dates",
    types = { "sprint" },
    moves = {
      { field = "ends_on", after = true, from = "active", to = "done" },
      { field = "starts_on", from = "planned", to = "active" },
    },
  },
},
```

### Hooks

React to anything that happens to a work item, and decide what happens next.

```lua
h.before {
  name = "Owner for Critical Bugs",
  on = "work_item.transition",
  types = { "bug" },
  to = "fixing",
  run = function(bug)
    if bug.fields.severity == "critical" and not bug.fields.assignee then
      return false, "Critical bugs need an assignee before work starts"
    end
  end,
},

h.after {
  name = "Start the Parent",
  on = "work_item.transition",
  types = { "task" },
  to = "doing",
  run = function(task)
    if task.parent and task.parent.status == "todo" then
      task.parent:transition("doing", { comment = ("Started via %s"):format(task.key) })
    end
  end,
},
```

### Queries

Hooks, guards, computed fields and jobs can look across the project's work items.

```lua
local overdue = work_items.find { status = { "todo", "doing" }, due = q.lt(q.today()) }
local this_sprint = work_items.find { sprint = { status = "active" } }
local in_progress = work_items.count { status = "doing" }
```

### Computed Fields

Fields that work themselves out from the work item.

```lua
progress = f.computed {
  label = "Progress",
  value = function(item)
    local total = work_items.count { parent = item }
    if total > 0 then
      return work_items.count { parent = item, status = "done" } / total
    end
  end,
},
```

### Scheduled Jobs

Work that happens on its own over time.

```lua
h.schedule {
  name = "Send Back Stale Reviews",
  when = "daily 03:00",
  run = function()
    for _, item in ipairs(work_items.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }) do
      item:transition("doing", { comment = "Stale in review for 14 days" })
    end
  end,
},
```

## Templates

Whole configs to start from:

- **[Kanban](../../examples/kanban.lua):** continuous flow, a WIP limit, bug triage, and stale-review cleanup.
- **[Scrum](../../examples/scrum.lua):** two-week sprints with goals, estimates, and unfinished work rolling over.
- **[Shape Up](../../examples/shape-up.lua):** six-week cycles, pitches, the betting table, scopes on the hill, and cool-downs.

## Modules

Hectic's functions come in modules, grouped by when they can be used. The reference uses these names, and its snippets assume these imports:

```lua
local h = require("hectic")
local f = require("hectic.fields")
local q = require("hectic.query")
local time = require("hectic.time")
local work_items = require("hectic.work_items")
local users = require("hectic.users")
```

While the config loads:

- `h`: `project`, `workflow`, `view`, `filter`, `card` (with `row`, `text`, `chip` and `divider`), `command`, `before`, `after`, `schedule` and `timed`. See [Project](project.md), [Workflows](workflows.md), [Views](views.md), [Automations](automations.md) and [Planning](planning.md).
- `f`: field kinds (`text`, `number`, `select`, `date`, `list`, `user`, `item`, `computed`) and presets (`assignee`, `due`, `estimate`). See [Fields](fields.md).

Anywhere:

- `q`: query operators (`ne`, `lt`, `lte`, `gt`, `gte`), `none`, and the clock, `now` and `today`. Its `me` works only in view queries. See [Queries](queries.md).
- `time`: durations, `hours`, `days` and `weeks`. See [Values](values.md).

Only inside hooks, guards, computed fields, commands and scheduled jobs:

- `work_items`: `find`, `count` and `create`. See [Work Items](work-items.md).
- `users`: `get`. See [Values](values.md#users).

Calling one of these while the config loads, at the top level of the file or while building a table, is an error:

```
config.lua:12: work_items.find is only available inside hooks, guards, computed fields, commands and scheduled jobs
```

Each run already knows its project and the person acting, so they are never passed in.

Any local name works: `local WorkItems = require("hectic.work_items")` keeps `work_items` free for a variable.

A hook or guard rejects a change by returning `false` and a message, and allows it by returning nothing or `true`. See [Automations](automations.md#before-hooks).

## The Lua Environment

Configurations are written in Luau, a dialect of Lua, and run in a sandbox:

- Available: `string`, `table`, `math` (without `random`), `utf8`, and the modules above.
- Not available: `io`, `os`, `load`, `debug`, and `require` of anything else.
- Each run of a hook, guard, computed field, job or command has a time and memory limit. Going over it is an error in that run.
- Nothing is shared between runs: there are no globals to keep state in.

## How a Change Is Made

Every change to a work item, whether made in the UI, through the API, or by a hook, job or command, goes through the same steps:

1. `before` hooks run on the proposed change and may edit or reject it.
2. `requires` and guards check the result.
3. The change is saved and recorded in the work item's history.
4. `after` hooks run.

Lua code changes work items only through these steps. See [Automations](automations.md) for how changes made by hooks run hooks of their own.
