# Automations

`automations` is a list of hooks, scheduled jobs and commands. They run in the order they are listed.

## Hooks

```lua
h.before {
  name = "Default Area",
  on = "task.create",
  run = function(task, change) ... end,
}
h.after {
  name = "Notify on Done",
  on = "task.transition",
  to = "done",
  run = function(task, change) ... end,
}
```

`h.before { ... }` and `h.after { ... }` declare a hook.

| Key | Type | Meaning |
| --- | --- | --- |
| `name` | string | Required. Names the hook in history: a change it makes with nobody behind it reads "Carry Over Unfinished Work moved …", and one made for a person reads "Priya moved … · by Carry Over Unfinished Work". |
| `on` | event name | Required. See [Events](#events). |
| `run` | function | Required. Called with the task and the change. |
| `types`, `from`, `to`, `transition`, `fields` | names | Optional. See [Filters](#filters). |

### Events

Events are named `object.action`.

| Event | When | `before` | `after` |
| --- | --- | --- | --- |
| `task.create` | A task is created. | yes | yes |
| `task.update` | Attributes other than status, or fields, change. | yes | yes |
| `task.transition` | The status changes. | yes | yes |
| `task.delete` | A task is deleted. | yes | yes |

- Hooks receive the task and the change.
- Status changes only through transitions, so a transition fires `task.transition` and never `task.update`.
- A task with children, or one other tasks point to through a task field (a sprint with stories planned into it), can't be deleted until they're moved. `task.delete` hooks don't run for it.
- A sprint starting or a release shipping is a transition of a task too: hook it with `on = "task.transition", types = { "sprint" }, to = "active"`. See [Time-Boxes](time-boxes.md).

### Filters

The keys besides `name`, `on` and `run` filter a hook to the events it is about. Hooks whose filter doesn't match are skipped without running.

```lua
h.after {
  name = "Finish the Pitch",
  on = "task.transition",
  types = { "scope" },
  to = "done",
  run = function(scope, change) ... end,
}
h.before {
  name = "Bet Sets the Cycle",
  on = "task.update",
  types = { "pitch" },
  fields = { "cycle" },
  run = function(pitch, change) ... end,
}
h.after {
  name = "Carry Over Unfinished Work",
  on = "task.transition",
  types = { "sprint" },
  to = "done",
  run = function(sprint, change) ... end,
}
```

| Key | Events | Matches when |
| --- | --- | --- |
| `types` | `task.*` | The task's type is in the list. |
| `from`, `to` | `task.transition` | The previous or new status is the name, or one in the list. |
| `transition` | `task.transition` | The move went through the named transition, or one in the list. |
| `fields` | `task.update` | Any of the named fields or attributes is part of the change. |

All keys given must match. A key that doesn't apply to the event is an error.

### `before` Hooks

Run on the proposed change, before it is saved.

- The object is the proposed one. Assigning to it edits the change: `task.fields.area = "web"`, `table.insert(task.tags, "urgent")`.
- Returning `false, message` cancels the whole change. The message is shown to whoever made it. Returning `false` alone cancels it with a message naming the hook: "refused by Code Freeze".
- Returning nothing or `true` lets the change go ahead, and any message after `true` is ignored. A guard can therefore return its condition directly: `return open == 0, "open child tasks"`.
- Each hook sees the edits made by the hooks listed before it.
- An error in a `before` hook rejects the change, with the error as the message.
- On `delete`, the object is the one about to be deleted, and only rejecting has an effect.

`before` hooks cannot call `task:transition`, `task:update` or `tasks.create`. Their only effect is on the proposed change.

### `after` Hooks

Run once the change is saved, for side effects only.

- The object is the saved one and is read-only. To change it, or anything else, call `task:transition`, `task:update` or `tasks.create`.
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
| `actor` | all | The user who started the chain, or `nil` for jobs. |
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
h.schedule {
  name = "Send Back Stale Reviews",
  when = "daily 03:00",
  run = function()
    for _, task in ipairs(tasks.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }) do
      task:transition("doing", { comment = "Stale in review for 14 days" })
    end
  end,
},
```

`h.schedule { name = ..., when = ..., run = ... }` runs `run()` on a schedule. `name` is required and names the job in history: its changes read "Send Back Stale Reviews moved …". `when` is one of:

- `"hourly"`, at minute 0.
- `"daily HH:MM"`.
- `"weekly <weekday> HH:MM"`, for example `"weekly monday 09:00"`.
- A five-field cron expression.

Each change a job makes starts its own chain, with no actor.

- A job runs once for each time it comes due. If the app was down then, it runs once when it's back, not once for every time it missed.
- A job added to a config waits for its first scheduled time.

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

A command is an action a user runs on a task, from its button next to the task's transitions, or from the task's menu.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `name` | string | required | Its button's label, and in history after the person who ran it. Unique within the project. |
| `types` | list of type names | all types | Types the command is offered for. |
| `input` | a field kind | none | Asks the user for one value before running. |
| `run` | function | required | Called with the task and the input value. |

Changes a command makes run as the user who invoked it, so they see the same guards and rejections that user would. A rejection or error is shown to the user.
