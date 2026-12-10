# Hectic

A project manager for hackers and tinkerers, configured in Lua.

Each project is one Lua file declaring its work types, workflows, rules and views. Here's an example of what a simple kanban project configuration looks like:

```lua
local h = require("hectic")
local f = require("hectic.fields")
local work_items = require("hectic.work_items")

return h.project {
  key = "APP",
  name = "App",
  types = {
    story = { label = "Story", children = { "task" } },
    task = { label = "Task" },
  },
  fields = {
    assignee = f.assignee {},
    priority = f.select {
      label = "Priority",
      options = { { "low", label = "Low" }, { "normal", label = "Normal" }, { "high", label = "High" } },
    },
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
    board = h.view { label = "Board", layout = "board", columns = "status", show = { "assignee", "priority" } },
  },
}
```

## Documentation

- [Quick Start](docs/quick-start.md): run Hectic with Compose and create a first project.
- [Projects](docs/projects/README.md): a tour of a project's config, the templates, and the full reference.
- [Deployment](docs/deployment/README.md): the container image, Compose and Kubernetes.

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
mise run dev          # app, queue worker, scheduler, Vite
mise run dev:tracing  # Jaeger, optional
```

Checks, as CI runs them (the tests need `dev:db`):

```sh
mise run check        # all of them
mise run check:test   # or one; `mise tasks` lists the rest
```

## License

[MIT](LICENSE.md)
