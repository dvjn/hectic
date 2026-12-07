# Hectic

**Your process, not ours.**

A project manager you configure in Lua.

```lua
local h = require("hectic")
local work_items = require("hectic.work_items")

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
    h.before {
      name = "WIP Limit",
      on = "work_item.transition",
      to = "doing",
      run = function()
        if work_items.count { status = "doing" } >= 3 then
          return false, "Finish something first: 3 cards in progress"
        end
      end,
    },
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

### Time-Boxes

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

### Queries

Ask anything about your work from code.

```lua
local overdue = work_items.find { status = { "todo", "doing" }, due = q.lt(q.today()) }
local this_sprint = work_items.find { sprint = { status = "active" } }
local in_progress = work_items.count { status = "doing" }
```

### Computed fields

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

### Scheduled jobs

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

- **[Kanban](examples/kanban.lua):** continuous flow, a WIP limit, bug triage, and stale-review cleanup.
- **[Scrum](examples/scrum.lua):** two-week sprints with goals, estimates, and unfinished work rolling over.
- **[Shape Up](examples/shape-up.lua):** six-week cycles, pitches, the betting table, scopes on the hill, and cool-downs.

Every key is in the [configuration reference](docs/reference/configuration/README.md).

## Status

- **Designed:** the configuration language, documented in the reference.
- **Working:** sign-in through OpenID Connect.
- **Next:** the engine that runs configurations, then work items, boards and views.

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
