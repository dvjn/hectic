# Project

## `h.project{...}`

The value a configuration returns.

| Key | Type | Required | Meaning |
| --- | --- | --- | --- |
| `key` | string | yes | Uppercase letters, 2–10 long. Prefixes work item keys: `APP-12`, unless a type has a key of its own. |
| `name` | string | yes | Display name. |
| `types` | table | yes | Work types, by name. See below. |
| `fields` | table | no | Custom fields, by name. See [Fields](fields.md). |
| `workflows` | table | yes | Workflows, by name. Must include `default`. See [Workflows](workflows.md). |
| `automations` | list | no | Hooks, jobs and commands. See [Automations](automations.md). |
| `views` | table | no | Lists, boards and backlogs, by name. See [Views](views.md). |
| `filters` | table | no | Quick filters every view offers, by name. See [Quick Filters](views.md#quick-filters). |
| `home` | view name | no | The view the project opens on. |

Names (of types, fields, workflows, statuses and select options) are lowercase `snake_case`.

## Types

Every work item has exactly one type, fixed at creation.

```lua
types = {
  epic = { label = "Epic", icon = "mountain", children = { "story", "bug" } },
  story = { label = "Story", icon = "book", children = { "task" } },
  bug = { label = "Bug", icon = "bug", children = { "task" }, workflow = "triage" },
  task = { label = "Task", icon = "check" },
},
```

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `icon` | string | `"circle"` | Icon name from the UI's icon set. |
| `label` | string | required | Display name. |
| `children` | list of type names | `{}` | Types allowed as direct children. |
| `workflow` | workflow name | `"default"` | The workflow work items of this type follow. |
| `key` | string | the project's | Uppercase letters, 2–10 long. Work items of this type are keyed and numbered on their own: `SPRINT-1`, `SPRINT-2`. Types with the same key share its numbers; the project's key numbers them with the project. |

A work item's number is given when it's created, before its `before` hooks run, so a hook can name it from `item.number`. A work item keeps the key it was given, even if its type's `key` changes later.

### Hierarchy

- A work item's parent must be of a type that lists the work item's type in `children`.
- A type that no type lists in `children` is top level: its work items have no parent.
- A type may be listed by several parents, as `item` is under `story` and `bug` above.
- Cycles in the hierarchy are an error: a type cannot be its own ancestor.
