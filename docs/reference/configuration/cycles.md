# Cycles

Cycles are periods of time with a start and an end: sprints, Shape Up's six-week cycles and their cool-downs. Each cycle is created on its own, with its own dates, in the UI, through the API, or from Lua. Cycles are not tasks: they have no key and never show up in task lists.

## Kinds of Cycle

A project declares the kinds of cycle it uses under `cycles`, by name:

```lua
cycles = {
  sprint = h.cycle_kind {
    label = "Sprint",
    name = function(n)
      return ("Sprint %d"):format(n)
    end,
    fields = {
      goal = f.text { label = "Goal", multiline = true },
    },
  },
},
```

### `h.cycle_kind{...}`

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `label` | string | required | Display name of the kind. |
| `name` | function | the label and the number: `"Sprint 3"` | Given the cycle's number, returns its name. |
| `fields` | table | none | Fields each cycle of this kind has, by name. Any stored field kind; see [Fields](fields.md). |

A project without `cycles` has none.

### Several Kinds

```lua
cycles = {
  cycle = h.cycle_kind { label = "Cycle" },
  cooldown = h.cycle_kind { label = "Cool-Down" },
},
```

- Cycles of one kind cannot overlap.
- Cycles of different kinds can: a release train can run across several sprints.
- Each kind is numbered on its own, by start date, from 1.

## Linking Tasks to Cycles

Tasks point to cycles through `f.cycle{...}` fields:

```lua
fields = {
  sprint = f.cycle { label = "Sprint", kind = "sprint", types = { "story", "bug" } },
},
```

| Key | Type | Meaning |
| --- | --- | --- |
| `kind` | kind name | Required. The kind of cycle the field holds. |

It also takes the [options every stored field takes](fields.md#options-every-stored-field-takes). A project can declare several, one for each way a task relates to a cycle:

```lua
fields = {
  cycle = f.cycle { label = "Cycle", kind = "cycle", types = { "pitch" } },
  cooldown = f.cycle { label = "Cool-Down", kind = "cooldown", types = { "chore" } },
},
```

Set and clear them like any field: `task:update { fields = { sprint = next_sprint } }`, `task:update { fields = { sprint = q.none } }`.

## Creating Cycles

```lua
cycles.create { kind = "sprint", starts_on = "2027-01-04", ends_on = "2027-01-15" }
```

`cycles.create{...}` creates a cycle and returns it.

| Key | Type | Meaning |
| --- | --- | --- |
| `kind` | kind name | The kind. May be left out when the project declares only one. |
| `starts_on` | date or `"YYYY-MM-DD"` | First day of the cycle. |
| `ends_on` | date or `"YYYY-MM-DD"` | Last day of the cycle, included. |
| `fields` | table | Values for the kind's fields. |

Each cycle can have its own length. A gap between two cycles of a kind is simply time outside any of them.

### Repeating Cycles

A regular cadence is an automation. This one opens the next two-week sprint whenever one ends: it ends on a Friday, so the next starts the following Monday.

```lua
h.after("cycle.end", { kind = "sprint" }, function(cycle)
  cycles.create { kind = "sprint", starts_on = cycle.ends_on + time.days(3), ends_on = cycle.ends_on + time.days(14) }
end),
```

## Finding Cycles

`cycles.find(query)` returns the project's cycles matching a query, ordered by start date:

```lua
local running = cycles.find { kind = "sprint", state = "running" }[1]
```

`cycles.count(query)` returns only the number of matching cycles.

The query takes `kind`, `number`, `name`, `starts_on`, `ends_on`, `state`, and the kind's fields, with the same values as task queries. See [Queries](queries.md).

### State

Every cycle has a `state`, worked out from its dates and today's date:

```
            starts_on                 ends_on
  upcoming ─────┼──────── running ───────┼───── past
```

- `upcoming`: `starts_on` is after today.
- `running`: today is between `starts_on` and `ends_on`, both included.
- `past`: `ends_on` is before today.

## Querying Tasks by Cycle

An `f.cycle` field takes a cycle, `q.none`, or a query on the cycle:

```lua
tasks.find { sprint = cycle }                     -- in this sprint
tasks.find { sprint = q.none }                    -- in no sprint
tasks.find { sprint = { state = "running" } }     -- in the running sprint
tasks.find { sprint = { state = { "running", "upcoming" } } }
```

A view on the current sprint uses the `running` form, so it moves on by itself when the next sprint starts.

## Events

| Event | When | `before` |
| --- | --- | --- |
| `cycle.create` | A cycle is created. | yes |
| `cycle.update` | Its dates or fields change. | yes |
| `cycle.delete` | It is deleted. Tasks linked to it lose the link. | yes |
| `cycle.start` | At the start of its `starts_on` day. | no |
| `cycle.end` | At the end of its `ends_on` day. | no |

All have `after` hooks. `cycle.start` and `cycle.end` have no `before` hooks: time passing cannot be rejected.

The events fire for cycles of every kind; the `kind` filter picks one:

```lua
h.before("cycle.create", { kind = "sprint" }, function(sprint)
  if sprint.starts_on:weekday() ~= "monday" then
    return false, "Sprints start on a Monday"
  end
end),

h.after("cycle.end", { kind = "sprint" }, function(sprint)
  for _, task in ipairs(sprint:tasks { status = { "todo", "doing", "review" } }) do
    task:update({ fields = { sprint = sprint.next } }, { comment = ("Carried over from %s"):format(sprint.name) })
  end
end),
```

See [Automations](automations.md#hooks) for filters and the change object.

## The Cycle Object

| Attribute | Type | Writable | Meaning |
| --- | --- | --- | --- |
| `kind` | kind name | no | |
| `number` | number | no | Position among cycles of its kind, by start date, from 1. |
| `name` | string | no | From the kind's `name` option. |
| `starts_on` | date | yes | First day. |
| `ends_on` | date | yes | Last day, included. |
| `state` | `"upcoming"`, `"running"` or `"past"` | no | See [State](#state). |
| `fields` | table | per field | The kind's fields, by name. |
| `next` | cycle or `nil` | no | The following cycle of the same kind, if it has been created. |
| `previous` | cycle or `nil` | no | The preceding cycle of the same kind. |

Two cycle values are `==` when they are the same cycle.

### `cycle:tasks(query)`

The tasks linked to the cycle through any `f.cycle` field, matching an optional query.

### `cycle:update(attrs)`

Sets dates and fields: `cycle:update { fields = { goal = "Checkout works on mobile" } }`. `q.none` clears a field. Changing dates renumbers cycles and is refused if it makes two cycles of a kind overlap.

## Goals

Hectic has no built-in goals. Two common shapes, both in configuration:

- A goal for one cycle, such as a sprint goal: a field on the cycle kind, as `goal` above.
- Goals that span cycles, such as quarterly objectives: a work type, with its own workflow and fields. Tasks point to them with a [`f.task`](fields.md#ftask) field, and a computed field rolls up their progress.
