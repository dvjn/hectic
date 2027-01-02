# Automations

`automations` is a list of hooks, scheduled jobs and commands. They run in the order they are listed.

## Hooks

```lua
h.before {
  name = "Default Area",
  on = "work_item.create",
  run = function(item, change) ... end,
}
h.after {
  name = "Notify on Done",
  on = "work_item.transition",
  to = "done",
  run = function(item, change) ... end,
}
```

`h.before { ... }` and `h.after { ... }` declare a hook.

| Key | Type | Meaning |
| --- | --- | --- |
| `name` | string | Required. Names the hook in history: a change it makes with nobody behind it reads "Carry Over Unfinished Work moved …", and one made for a person reads "Priya moved … · by Carry Over Unfinished Work". |
| `description` | string | Optional. What it does, in a sentence, for people and agents who can't read the config. |
| `on` | event name | Required. See [Events](#events). |
| `run` | function | Required. Called with the work item and the change. |
| `types`, `from`, `to`, `transition`, `fields` | names | Optional. See [Filters](#filters). |

### Events

Events are named `object.action`.

| Event | When | `before` | `after` |
| --- | --- | --- | --- |
| `work_item.create` | A work item is created. | yes | yes |
| `work_item.update` | Attributes other than status, or fields, change. | yes | yes |
| `work_item.transition` | The status changes. | yes | yes |
| `work_item.delete` | A work item is deleted. | yes | yes |

- Hooks receive the work item and the change.
- Status changes only through transitions, so a transition fires `work_item.transition` and never `work_item.update`.
- A work item with children, or one that others [point to](fields.md#fwork_item) (a sprint with stories planned into it), can't be deleted until they're moved. `work_item.delete` hooks don't run for it.
- A sprint starting or a release shipping is a transition of a work item too: hook it with `on = "work_item.transition", types = { "sprint" }, to = "active"`. See [Planning](planning.md).

### Filters

The keys besides `name`, `on` and `run` filter a hook to the events it is about. Hooks whose filter doesn't match are skipped without running.

```lua
h.after {
  name = "Finish the Pitch",
  on = "work_item.transition",
  types = { "scope" },
  to = "done",
  run = function(scope, change) ... end,
}
h.before {
  name = "Bet Sets the Cycle",
  on = "work_item.update",
  types = { "pitch" },
  fields = { "cycle" },
  run = function(pitch, change) ... end,
}
h.after {
  name = "Carry Over Unfinished Work",
  on = "work_item.transition",
  types = { "sprint" },
  to = "done",
  run = function(sprint, change) ... end,
}
```

| Key | Events | Matches when |
| --- | --- | --- |
| `types` | `item.*` | The work item's type is in the list. |
| `from`, `to` | `work_item.transition` | The previous or new status is the name, or one in the list. |
| `transition` | `work_item.transition` | The move went through the named transition, or one in the list. |
| `fields` | `work_item.update` | Any of the named fields or attributes is part of the change. |

All keys given must match. A key that doesn't apply to the event is an error.

### `before` Hooks

Run on the proposed change, before it is saved.

- The object is the proposed one. Assigning to it edits the change: `item.fields.area = "web"`, `table.insert(item.tags, "urgent")`.
- Returning `false, message` cancels the whole change. The message is shown to whoever made it. Returning `false` alone cancels it with a message naming the hook: "refused by Code Freeze".
- Returning nothing or `true` lets the change go ahead, and any message after `true` is ignored. A guard can therefore return its condition directly: `return open == 0, "open child work items"`.
- Each hook sees the edits made by the hooks listed before it.
- An error in a `before` hook rejects the change, with the error as the message.
- On `delete`, the object is the one about to be deleted, and only rejecting has an effect.

`before` hooks cannot call `item:transition`, `item:update` or `work_items.create`. Their only effect is on the proposed change.

### `after` Hooks

Run once the change is saved, for side effects only.

- The object is the saved one and is read-only. To change it, or anything else, call `item:transition`, `item:update` or `work_items.create`.
- On `delete`, the object is a read-only copy of what was deleted.
- An error in an `after` hook does not undo the saved change, and the other `after` hooks still run. It is recorded in the object's history, next to the change.

### The Change Object

| Key | Events | Meaning |
| --- | --- | --- |
| `old` | `update`, `transition`, `delete` | The object as it was saved before this change. `nil` on `create`. |
| `from` | `work_item.transition` | Previous status name. |
| `to` | `work_item.transition` | New status name. |
| `transition` | `work_item.transition` | Name of the transition the move went through, or `nil` if it is unnamed. |
| `comment` | all | Comment attached to the change, or `nil`. |
| `actor` | all | The user who started the chain, or `nil` for jobs. |
| `source` | all | Where the change came from. See [Views](views.md#rules-for-one-board). |

The change object is read-only.

### Hooks That Make Changes

A change made from an `after` hook, a job or a command is a full change: it goes through `before` hooks, `requires` and guards, and runs `after` hooks of its own. Changes made this way form a chain.

- A chain may be at most 5 changes deep. The change that would go deeper fails with an error listing the chain, for example `a chain may be at most 5 changes deep: APP-7 → review, APP-7 → doing, APP-7 → review, APP-7 → doing, APP-7 → review, APP-7 → doing`. Like any failed change, it raises an error in the hook that made it.
- A change that changes nothing (a transition to the current status, a field set to its current value) does not run hooks and does not count toward the depth.
- The same work item may change more than once in a chain. A hook that moves a work item to `review` and another that moves it on to `done` is fine.
- Every change in the chain records the user who started it and the hook, job or command that made it.

## Scheduled Jobs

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

`h.schedule { name = ..., when = ..., run = ... }` runs `run()` on a schedule. `name` is required and names the job in history: its changes read "Send Back Stale Reviews moved …". An optional `description` says what it does, as on hooks. `when` is one of:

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
  run = function(item, input)
    for line in input:gmatch("[^\n]+") do
      work_items.create { type = "task", parent = item, title = line }
    end
  end,
},
```

A command is an action a user runs on a work item, from its button next to the work item's transitions, or from the work item's menu.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `name` | string | required | Its button's label, and in history after the person who ran it. Unique within the project. |
| `icon` | string | none | See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | none | See [Icons and Colors](project.md#icons-and-colors). |
| `description` | string | none | What it does, in a sentence: shown when pointing at its button, and above its input. |
| `types` | list of type names | all types | Types the command is offered for. |
| `input` | a field kind | none | Asks the user for one value before running. |
| `run` | function | required | Called with the work item and the input value. |

Changes a command makes run as the user who invoked it, so they see the same guards and rejections that user would. A rejection or error is shown to the user.
