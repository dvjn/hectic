# Config Reference

Hectic projects are configured and extended in Lua: work types, fields, workflows, time-boxes, automations that react to changes, and the views that show it all.

## Pages

- [Project](project.md): `h.project`, work types and hierarchy.
- [Fields](fields.md): custom and computed fields.
- [Workflows](workflows.md): statuses, transitions, guards and `requires`.
- [Time-Boxes](time-boxes.md): sprints, Shape Up cycles, releases and milestones, as types that move on their dates.
- [Automations](automations.md): `before` and `after` hooks, scheduled jobs and commands.
- [Views](views.md): lists, boards and backlogs.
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

- `h`: `project`, `workflow`, `view`, `command`, `before`, `after`, `schedule` and `timed`. See [Project](project.md), [Workflows](workflows.md), [Views](views.md), [Automations](automations.md) and [Time-Boxes](time-boxes.md).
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
