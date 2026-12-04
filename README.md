# Hectic

**Your process, not ours.**

A project manager you configure in Lua.

```lua
local h = require("hectic")
local tasks = require("hectic.tasks")

return h.project {
  key = "APP",
  name = "App",
  types = {
    story = { label = "Story", children = { "task" } },
    task = { label = "Task" },
  },
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "doing", label = "Doing" },
        { "done", label = "Done" },
      },
      transitions = { { from = "*", to = "*" } },
    },
  },
  automations = {
    h.before("task.transition", { to = "doing" }, function()
      if tasks.count { status = "doing" } >= 3 then
        return false, "Finish something first: 3 cards in progress"
      end
    end),
  },
  views = {
    board = h.view { label = "Board", layout = "board", columns = "status" },
  },
}
```

## Features

The snippets below assume the usual imports; see [Modules](docs/reference/configuration/README.md#modules).

### Work types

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

### Cycles

Plan in sprints, Shape Up cycles, or a rhythm of your own.

```lua
cycles = {
  cycle = h.cycle_kind { label = "Cycle" },
  cooldown = h.cycle_kind {
    label = "Cool-Down",
    fields = { notes = f.text { label = "Notes", multiline = true } },
  },
},

fields = {
  cycle = f.cycle { label = "Cycle", kind = "cycle", types = { "pitch" } },
  cooldown = f.cycle { label = "Cool-Down", kind = "cooldown", types = { "chore" } },
},
```

### Queries

Ask anything about your work from code.

```lua
local overdue = tasks.find { status = { "todo", "doing" }, due = q.lt(q.today()) }
local this_sprint = tasks.find { sprint = { state = "running" } }
local in_progress = tasks.count { status = "doing" }
```

### Computed fields

Fields that work themselves out from the task.

```lua
progress = f.computed {
  label = "Progress",
  value = function(task)
    local total = tasks.count { parent = task }
    if total > 0 then
      return tasks.count { parent = task, status = "done" } / total
    end
  end,
},
```

### Hooks

React to anything that happens to a task, and decide what happens next.

```lua
h.before("task.transition", { types = { "bug" }, to = "fixing" }, function(bug)
  if bug.fields.severity == "critical" and not bug.fields.assignee then
    return false, "Critical bugs need an assignee before work starts"
  end
end),

h.after("task.transition", { types = { "task" }, to = "doing" }, function(task)
  if task.parent and task.parent.status == "todo" then
    task.parent:transition("doing", { comment = ("Started via %s"):format(task.key) })
  end
end),
```

### Scheduled jobs

Work that happens on its own over time.

```lua
h.schedule("daily 03:00", function()
  for _, task in ipairs(tasks.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }) do
    task:transition("doing", { comment = "Stale in review for 14 days" })
  end
end),
```

## Templates

- **[Kanban](examples/kanban.lua):** continuous flow, a WIP limit, bug triage, and stale-review cleanup.
- **[Scrum](examples/scrum.lua):** two-week sprints with goals, estimates, and unfinished work rolling over.
- **[Shape Up](examples/shape-up.lua):** six-week cycles, pitches, the betting table, scopes on the hill, and cool-downs.

Every key is in the [configuration reference](docs/reference/configuration/README.md).

## Status

- **Designed:** the configuration language, documented in the reference.
- **Working:** sign-in through OpenID Connect.
- **Next:** the engine that runs configurations, then tasks, boards and views.

## Development

Needs only [mise](https://mise.jdx.dev). Postgres and Jaeger are installed by the tasks that run them.

```sh
mise install
mise run build:luau # the Lua runtime, a Rust library the app links
mise run up         # db, mock SSO provider and app together
```

Or one per terminal:

```sh
mise run dev:db       # Postgres
mise run dev:sso      # mock SSO provider
mise run dev          # app, queue worker, Vite
mise run dev:tracing  # Jaeger, optional
```

Checks:

```sh
go test ./...         # needs dev:db running
go vet ./...
npm run check
npm run types:check
```

## License

[MIT](LICENSE.md)
