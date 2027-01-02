# Workflows

A workflow is the set of statuses a work item can be in and the moves between them. Each type follows one workflow, `default` unless the type names another.

```lua
workflows = {
  default = h.workflow {
    initial = "todo",
    statuses = {
      { "todo", label = "To Do" },
      { "doing", label = "Doing" },
      { "review", label = "Review" },
      { "done", label = "Done" },
      { "wontdo", label = "Won't Do" },
    },
    transitions = {
      { from = "todo", to = "doing" },
      { from = "doing", to = { "todo", "review" } },
      { from = "review", to = { "doing", "done" }, guard = no_open_children },
      { from = "*", to = "wontdo", requires = { "reason" } },
    },
  },
},
```

## `h.workflow{...}`

| Key | Type | Required | Meaning |
| --- | --- | --- | --- |
| `initial` | status name | yes | Status of a newly created work item. |
| `statuses` | list | yes | Statuses, in order. See below. |
| `transitions` | list | yes | Allowed moves. |

## Statuses

Each status is an entry: its name first, then its options.

```lua
{ "wontdo", label = "Won't Do" },
```

| Key | Type | Required | Meaning |
| --- | --- | --- | --- |
| first item | string | yes | The status name, used by code, queries and transitions. Lowercase `snake_case`. |
| `label` | string | yes | Display name. |
| `icon` | string | no | See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | no | See [Icons and Colors](project.md#icons-and-colors). |

- The list order is the workflow's order: board columns and sorting by `status` follow it.
- Names are unique within a workflow, and scoped to it: two workflows may both have a `done` status.
- A label can change at any time. Renaming a status is a change to existing work items.

## Groups of Statuses

Hectic gives statuses no meaning beyond their workflow: which ones count as open, started or finished depends on who is asking. A board for developers may treat `dev_complete` as done while a QA board treats it as to do.

Name the groups you need as Lua values and use them in queries, hook filters and views:

```lua
local OPEN = { "todo", "doing", "review" }
local FINISHED = { "done", "wontdo" }

item:children { status = OPEN }
h.after {
  name = "Close the Children",
  on = "work_item.transition",
  to = FINISHED,
  run = function(item) ... end,
}
```

Status names are matched by name in every workflow, so one list can cover several workflows.

## Transitions

```lua
transitions = {
  { "start", label = "Start Work", from = "todo", to = "doing" },
  { "submit", label = "Submit for Review", from = "doing", to = "review" },
  { "approve", label = "Approve", from = "review", to = "done", guard = no_open_children },
  {
    "send_back",
    label = "Send Back",
    from = "review",
    to = "doing",
    ask = { "comment" },
    requires = { "comment" },
  },
  { from = "*", to = "wontdo", ask = { "reason", "comment" }, requires = { "reason" } },
},
```

| Key | Type | Meaning |
| --- | --- | --- |
| first item | string | Optional name. See [Named transitions](#named-transitions). |
| `label` | string | Required when the transition is named. |
| `icon` | string | Only for a named transition. See [Icons and Colors](project.md#icons-and-colors). |
| `color` | string | Only for a named transition. See [Icons and Colors](project.md#icons-and-colors). |
| `from` | status name, list, or `"*"` | Statuses the move starts from. `"*"` is any status. |
| `to` | status name, list, or `"*"` | Statuses the move goes to. `"*"` is any status. |
| `ask` | list of names | What the move's form shows, in order. See [`ask`](#ask). |
| `requires` | list of names | What must have a value after the move. See [`requires`](#requires). |
| `guard` | function | Optional check. See [Guards](#guards). |

A move is allowed when some transition matches both its `from` and `to`. A move to the work item's current status is not a transition and is ignored.

Each move goes through exactly one transition: the one named, or else the first one listed that matches. Only that transition's `ask`, `requires` and `guard` apply.

### Named Transitions

A named transition is an action, such as "Approve" or "Send Back", rather than just a target status.

- The work item page shows the named transitions available from the work item's status as buttons, by their labels.
- Two named transitions can lead to the same status with different forms and checks: "Resolve" and "Reject" can both go to `closed`.
- Names are unique within a workflow and are lowercase `snake_case`.
- The change records the name in `change.transition`, hooks can filter on it, and history shows the label.

Unnamed transitions are plain status moves, made by dragging a card or from the status picker. When a dragged card matches several named transitions, the UI asks which one.

### Guards

```lua
local function no_open_children(item, change)
  local open = work_items.count { parent = item, status = OPEN }
  if open > 0 then
    return false, ("%d open child work items"):format(open)
  end
end
```

A guard receives the proposed work item and the change (see [Automations](automations.md#the-change-object)). It returns `false, message` to block the move, or nothing or `true` to allow it, so it can return its condition directly: `return open == 0, "open child work items"`. Guards cannot edit the work item.

### `ask`

Lists what the form for the move shows, in order: field names, `description`, `tags`, and `"comment"`.

- Fields show their current values and can be changed as part of the move.
- `"comment"` asks for a comment, which goes with the change as `change.comment`.
- A transition with no `ask` and nothing missing for `requires` has no form: the move happens at once.

### `requires`

Names fields, `description`, `tags` or `"comment"`. Each must have a value once the move is made. Anything in `requires` but not in `ask` is asked for only when it is empty.

Code supplies the same values without a form: `item:transition(to, { fields = { ... }, comment = "..." })`.

## Order of Checks

For a transition, `before` hooks run first and may fill in values. Then `requires` and guards check the result. See [How a change is made](README.md#how-a-change-is-made).
