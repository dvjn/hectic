# Automations

`automations` is a list of hooks, scheduled jobs and commands. They run in the order they are listed.

## Hooks

```lua
h.before("task.create", function(task, change) ... end)
h.after("task.transition", { to = "done" }, function(task, change) ... end)
```

`h.before(event, filter, fn)` and `h.after(event, filter, fn)` declare a hook. The filter is optional: `h.before(event, fn)` runs on every event of that name.

### Events

Events are named `object.action`.

| Event | When | `before` | `after` |
| --- | --- | --- | --- |
| `task.create` | A task is created. | yes | yes |
| `task.update` | Attributes other than status, or fields, change. | yes | yes |
| `task.transition` | The status changes. | yes | yes |
| `task.delete` | A task is deleted. | yes | yes |
| `cycle.create` | A cycle is created. | yes | yes |
| `cycle.update` | A cycle's dates or fields change. | yes | yes |
| `cycle.delete` | A cycle is deleted. | yes | yes |
| `cycle.start` | A cycle's first day begins. | no | yes |
| `cycle.end` | A cycle's last day ends. | no | yes |

- Hooks receive the object (the task or the cycle) and the change.
- Status changes only through transitions, so a transition fires `task.transition` and never `task.update`.
- Deleting a cycle clears it from every task linked to it. Each of those tasks gets a `task.update`.
- `cycle.start` and `cycle.end` mark time passing, which cannot be rejected, so they have no `before` hooks. Declaring one is an error. Their change has no `old` and no `actor`.

### Filters

A filter limits a hook to the events it is about. Hooks whose filter doesn't match are skipped without running.

```lua
h.after("task.transition", { types = { "scope" }, to = "done" }, function(scope, change) ... end)
h.before("task.update", { types = { "pitch" }, fields = { "cycle" } }, function(pitch, change) ... end)
h.after("cycle.end", { kind = "sprint" }, function(sprint, change) ... end)
```

| Key | Events | Matches when |
| --- | --- | --- |
| `types` | `task.*` | The task's type is in the list. |
| `from`, `to` | `task.transition` | The previous or new status is the name, or one in the list. |
| `transition` | `task.transition` | The move went through the named transition, or one in the list. |
| `fields` | `task.update`, `cycle.update` | Any of the named fields or attributes is part of the change. |
| `kind` | `cycle.*` | The cycle's kind is the name, or one in the list. |

All keys given must match. A key that doesn't apply to the event is an error.

### `before` Hooks

Run on the proposed change, before it is saved.

- The object is the proposed one. Assigning to it edits the change: `task.fields.area = "web"`, `table.insert(task.tags, "urgent")`.
- Returning `false, message` cancels the whole change. The message is shown to whoever made it. Returning `false` alone cancels it with a message naming the hook and its line.
- Returning nothing or `true` lets the change go ahead, and any message after `true` is ignored. A guard can therefore return its condition directly: `return open == 0, "open child tasks"`.
- Each hook sees the edits made by the hooks listed before it.
- An error in a `before` hook rejects the change, with the error as the message.
- On `delete`, the object is the one about to be deleted, and only rejecting has an effect.

`before` hooks cannot call `task:transition`, `task:update`, `cycle:update`, `tasks.create` or `cycles.create`. Their only effect is on the proposed change.

### `after` Hooks

Run once the change is saved, for side effects only.

- The object is the saved one and is read-only. To change it, or anything else, call `task:transition`, `task:update`, `cycle:update`, `tasks.create` or `cycles.create`.
- On `delete`, the object is a read-only copy of what was deleted.
- An error in an `after` hook does not undo the saved change, and the other `after` hooks still run. It is recorded in the object's history, next to the change.

### The Change Object

| Key | Events | Meaning |
| --- | --- | --- |
| `old` | `update`, `transition`, `delete` | The object as it was saved before this change. `nil` on `create`. |
| `from` | `task.transition` | Previous status name. |
| `to` | `task.transition` | New status name. |
| `transition` | `task.transition` | Name of the transition the move went through, or `nil` if it is unnamed. |
| `comment` | all | Comment attached to the change, or `nil`. |
| `actor` | all | The user who started the chain, or `nil` for jobs and time events. |
| `source` | all | Where the change came from. See [Views](views.md#rules-for-one-board). |

The change object is read-only.

### Hooks That Make Changes

A change made from an `after` hook, a job or a command is a full change: it goes through `before` hooks, `requires` and guards, and runs `after` hooks of its own. Changes made this way form a chain.

- A chain may be at most 5 changes deep. The change that would go deeper fails with an error listing the chain, for example `a chain may be at most 5 changes deep: APP-7 → review, APP-7 → doing, APP-7 → review, APP-7 → doing, APP-7 → review, APP-7 → doing`. Like any failed change, it raises an error in the hook that made it.
- A change that changes nothing (a transition to the current status, a field set to its current value) does not run hooks and does not count toward the depth.
- The same task may change more than once in a chain. A hook that moves a task to `review` and another that moves it on to `done` is fine.
- Every change in the chain records the user who started it and the hook, job or command that made it.

## Scheduled Jobs

```lua
h.schedule("daily 03:00", function()
  for _, task in ipairs(tasks.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }) do
    task:transition("doing", { comment = "Stale in review for 14 days" })
  end
end),
```

`h.schedule(when, fn)` runs `fn()` on a schedule. `when` is one of:

- `"hourly"`, at minute 0.
- `"daily HH:MM"`.
- `"weekly <weekday> HH:MM"`, for example `"weekly monday 09:00"`.
- A five-field cron expression.

Each change a job makes starts its own chain, with no actor.

## Commands

```lua
h.command {
  name = "Split into Subtasks",
  types = { "story" },
  input = f.text { label = "One Subtask per Line", multiline = true },
  run = function(task, input)
    for line in input:gmatch("[^\n]+") do
      tasks.create { type = "task", parent = task, title = line }
    end
  end,
},
```

A command is an action a user runs on a task from the command palette, the API, the CLI or MCP.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `name` | string | required | Shown in the palette. Unique within the project. |
| `types` | list of type names | all types | Types the command is offered for. |
| `input` | a field kind | none | Asks the user for one value before running. |
| `run` | function | required | Called with the task and the input value. |

Changes a command makes run as the user who invoked it, so they see the same guards and rejections that user would. A rejection or error is shown to the user.
