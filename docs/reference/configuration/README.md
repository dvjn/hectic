# Config Reference

Hectic projects are configured and extended in Lua: work types, fields, workflows, cycles, automations that react to changes, and the views that show it all.

## Pages

- [Project](project.md): `h.project`, work types and hierarchy.
- [Fields](fields.md): custom and computed fields.
- [Workflows](workflows.md): statuses, transitions, guards and `requires`.
- [Cycles](cycles.md): sprints, Shape Up cycles and cool-downs, linking tasks to them, and goals.
- [Automations](automations.md): `before` and `after` hooks, scheduled jobs and commands.
- [Views](views.md): lists, boards and backlogs.
- [Tasks](tasks.md): the task object, creating and changing tasks.
- [Queries](queries.md): finding tasks with `h.tasks` and `task:children`.
- [Values](values.md): times, dates, durations, users and `h.none`.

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

Everything shown in the UI is labelled in the configuration: types, statuses, fields, views and kinds of cycle each take a required `label`. Hectic never makes up a display name from a key.

Hectic checks the whole configuration when it loads: unknown keys, references to undeclared types, fields, statuses or workflows, and queries on unknown or computed fields are all errors. A configuration with errors is reported with its line and message, and the last working version stays in effect.

## The Lua Environment

Configurations are written in Luau, a dialect of Lua, and run in a sandbox:

- Available: `string`, `table`, `math`, `utf8`, `require("hectic")`, and the presets under `require("hectic.fields")`.
- Not available: `io`, `os`, `load`, `debug`, and `require` of anything else.
- Each run of a hook, guard, computed field, job or command has a time and memory limit. Going over it is an error in that run.
- Nothing is shared between runs: there are no globals to keep state in.

## How a Change Is Made

Every change to a task, whether made in the UI, through the API, or by a hook, job or command, goes through the same steps:

1. `before` hooks run on the proposed change and may edit or reject it.
2. `requires` and guards check the result.
3. The change is saved and recorded in the task's history.
4. `after` hooks run.

Lua code changes tasks only through these steps. See [Automations](automations.md) for how changes made by hooks run hooks of their own.
