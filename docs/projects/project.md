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
| `filters` | table | no | Quick filters the views offer, by name. See [Quick Filters](views.md#quick-filters). |
| `links` | table | no | Ways work items link to one another, by name. See [Links](#links). |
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

A work item's number is given when it's created, before its `before` hooks run, so a hook can name it from `item.number`.

### Changing Keys

When a saved config changes the project's `key` or a type's, the work items under the old key move to the new one in the same save:

- **Renamed** to a key the project has never used: they keep their numbers, `SPRINT-4` becomes `SP-4`, and new ones carry on from the old key's count.
- **Split off**, a type given a key of its own that's never been used: its work items keep their numbers under it, gaps and all.
- **Merged** into a key already in use, or from several keys into one: they take the next numbers of that key, in the order they were created.
- **Changed back** to a key they had before: each gets its own number back, `SP-4` becomes `SPRINT-4` again. The others take the next numbers.

A key's count never starts over, so a key used before, even one renamed away from, carries on from its last number and never gives one work item's number to another. Each move is in the work item's history ("changed key from SPRINT-4 to SP-4"). An old key's address opens the work item at its key now. A config is never refused over keys.

### Hierarchy

- A work item's parent must be of a type that lists the work item's type in `children`.
- A type that no type lists in `children` is top level: its work items have no parent.
- A type may be listed by several parents, as `item` is under `story` and `bug` above.
- The page of a work item whose type can have children lists them, with a button to create one.
- Cycles in the hierarchy are an error: a type cannot be its own ancestor.

## Links

```lua
links = {
  blocks = { label = "Blocks", inverse = "Blocked By" },
  related = { label = "Related" },
},
```

A link joins any two of the project's work items, whatever their types. People add and remove links on a work item's page, and it shows on both.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `label` | string | required | How the link reads on the work item it's from. |
| `inverse` | string | none | How it reads on the work item it's to. Left out, the link reads the same from both. |

- A project that leaves `links` out has `related`, as above. `links = {}` turns links off.
- Both work items' histories note a link added or removed. Hooks don't run for it.
- A work item can have up to 100 links.
- Links of a kind the config no longer declares are hidden, and show again if it comes back. Renaming a kind does the same: its links stay under the old name.
- Deleting a work item removes its links.

Hooks, guards and other functions read links with [`item:links`](work-items.md#itemlinksname-opts). For a pointer queries and views can use, such as the sprint a story is in, use an `f.work_item` [field](fields.md) instead.
