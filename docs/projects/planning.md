# Planning

Sprints, Shape Up cycles and cool-downs, releases and milestones are work items of a type of their own. Hectic has no separate kind of thing for them: each is built from the parts every work item has, and needs only the parts it uses. A release may have no dates at all.

| A sprint needs | Built from |
| --- | --- |
| Its own kind, like "Sprint" | A type: `sprint = { label = "Sprint", workflow = "sprint", key = "SPRINT" }` |
| Its own keys and numbers | The type's `key`: `SPRINT-1`, `SPRINT-2`. See [Project](project.md#types). |
| A name like "Sprint 4" | A `before` hook on `work_item.create` setting the title from `item.number`. |
| Dates, a goal | Fields on the type: `f.date`, `f.text`. |
| Upcoming, running, over | A workflow: its statuses and transitions, with `ask`, `requires` and guards. |
| Starting and ending on its dates | `h.timed`, below. |
| Work planned into it | A work item field pointing at the type: `f.work_item { to = { "sprint" } }`. |
| A list of that work on its page | The field's `inverse`. See [Fields](fields.md#fwork_item). |
| Rules such as "one at a time" | Hooks and guards. |
| A board of the running one | A view query through the work item field: `{ sprint = { status = "active" } }`. |
| A backlog per sprint | A view split into sections by the work item field. See [Views](views.md#sections). |

## A Sprint

```lua
types = {
  story = { label = "Story" },
  sprint = { label = "Sprint", icon = "timer", workflow = "sprint", key = "SPRINT" },
},

fields = {
  sprint = f.work_item { label = "Sprint", to = { "sprint" }, types = { "story" }, inverse = "stories" },
  stories = f.work_item { label = "Stories", multiple = true },
  starts_on = f.date { label = "Starts", types = { "sprint" }, required = true },
  ends_on = f.date { label = "Ends", types = { "sprint" }, required = true },
  goal = f.text { label = "Goal", types = { "sprint" } },
},

workflows = {
  sprint = h.workflow {
    initial = "planned",
    statuses = {
      { "planned", label = "Planned" },
      { "active", label = "Active" },
      { "done", label = "Done" },
    },
    transitions = {
      { "start", label = "Start Sprint", from = "planned", to = "active", ask = { "goal" }, requires = { "goal" } },
      { "end", label = "End Sprint", from = "active", to = "done" },
    },
  },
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

  h.before {
    name = "Name the Sprint",
    on = "work_item.create",
    types = { "sprint" },
    run = function(sprint)
      if sprint.title == "" then
        sprint.title = ("Sprint %d"):format(sprint.number)
      end
    end,
  },
},
```

- A sprint started early, or ended early, uses the buttons. On its dates it moves by itself.
- "Start Sprint" requires a goal, so a sprint without one waits on its start date until someone gives it one.
- Statuses match by name across workflows in queries. A sprint status named `done` is counted by `work_items.count { status = "done" }` unless the query also names a type.

## `h.timed{...}`

Moves work items through their workflow when a date of theirs comes.

| Key | Type | Meaning |
| --- | --- | --- |
| `name` | string | Required. Names the job in history: "Sprint Dates moved from Planned to Active". |
| `description` | string | Optional. What it does, as on [jobs](automations.md#scheduled-jobs). |
| `types` | type name or list | The work items it moves. Without it, every work item with the field. |
| `moves` | list | In order. Each is `{ field = ..., from = ..., to = ..., after = true? }`. |

A move takes each work item in `from` whose `field` is today or earlier (with `after`, before today) through a transition to `to`, as `item:transition` does.

- It is a preset built from primitives: a job running every minute with `h.schedule`, `work_items.find` and `item:transition`. A config can write the same job by hand.
- Moves run in the order listed, and again while any work item moved. A work item whose dates all passed while the app was down goes through every move in one run.
- Listing ends before starts closes the old sprint before the next one opens on the same day.
- A move a guard, `requires` or hook refuses is tried again on the next run. Its changes are recorded as coming from a job.

## One at a Time

Nothing keeps sprints, cycles or releases apart unless a config says so. Two teams' sprints may overlap, and a release can run across several sprints. To keep a type's dates apart:

```lua
local function apart(sprint)
  local overlapping = work_items.find {
    type = "sprint",
    starts_on = q.lte(sprint.fields.ends_on),
    ends_on = q.gte(sprint.fields.starts_on),
  }
  for _, other in ipairs(overlapping) do
    if other ~= sprint then
      return false, ("Overlaps %s"):format(other.title)
    end
  end
end

h.before {
  name = "One Sprint at a Time",
  on = "work_item.create",
  types = { "sprint" },
  run = apart,
},
h.before {
  name = "One Sprint at a Time",
  on = "work_item.update",
  types = { "sprint" },
  fields = { "starts_on", "ends_on" },
  run = apart,
},
```

## The Next One

`work_items.find` sorts and limits, so the next sprint is one query:

```lua
local next_sprint = work_items.find({ type = "sprint", status = "planned" }, { sort = { "starts_on" }, limit = 1 })[1]
```

The examples carry unfinished work over when a sprint ends, open the next release when one ships, and stop unshipped Shape Up bets at a cycle's end, each in an `after` hook on that work item's transition. See [examples/scrum.lua](../../examples/scrum.lua), [examples/releases.lua](../../examples/releases.lua) and [examples/shape-up.lua](../../examples/shape-up.lua). Milestones, which have a due date and no start, are in [examples/milestones.lua](../../examples/milestones.lua).
