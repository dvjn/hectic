# Project

## `h.project{...}`

The value a configuration returns.

| Key | Type | Required | Meaning |
| --- | --- | --- | --- |
| `key` | string | yes | Uppercase letters, 2–10 long. Prefixes work item keys: `APP-12`, unless a type has a key of its own. |
| `name` | string | yes | Display name. |
| `icon` | string | no | See [Icons and Colors](#icons-and-colors). |
| `color` | string | no | See [Icons and Colors](#icons-and-colors). |
| `types` | table | yes | Work types, by name. See below. |
| `fields` | table | no | Custom fields, by name. See [Fields](fields.md). |
| `workflows` | table | yes | Workflows, by name. Must include `default`. See [Workflows](workflows.md). |
| `automations` | list | no | Hooks, jobs and commands. See [Automations](automations.md). |
| `views` | table | no | Lists, boards and backlogs, by name. See [Views](views.md). |
| `card` | `h.card{...}` | no | What the cards of its boards and previews show. See [Cards](views.md#cards). |
| `filters` | table | no | Quick filters the views offer, by name. See [Quick Filters](views.md#quick-filters). |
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
| `label` | string | required | Display name. |
| `icon` | string | none | See [Icons and Colors](#icons-and-colors). |
| `color` | string | none | See [Icons and Colors](#icons-and-colors). |
| `children` | list of type names | `{}` | Types allowed as direct children. |
| `workflow` | workflow name | `"default"` | The workflow work items of this type follow. |
| `key` | string | the project's | Uppercase letters, 2–10 long. Work items of this type are keyed and numbered on their own: `SPRINT-1`, `SPRINT-2`. Types with the same key share its numbers; the project's key numbers them with the project. |

A work item's number is given when it's created, before its `before` hooks run, so a hook can name it from `item.number`.

### Icons and Colors

These take an `icon` and a `color`, shown beside the label or name:

- the project, and its types
- [fields](fields.md), and a select's options
- [statuses](workflows.md#statuses), and [named transitions](workflows.md#named-transitions)
- [commands](automations.md#commands)
- [views](views.md), [columns, swimlanes and sections](views.md#columns) declared one by one, and [quick filters](views.md#quick-filters)
- a [card's chips](views.md#cards)

```lua
{ "doing", label = "Doing", icon = "circle-dot", color = "blue" },
```

- `icon` is a name from [lucide.dev/icons](https://lucide.dev/icons).
- `color` is `"gray"`, `"red"`, `"orange"`, `"green"`, `"teal"`, `"blue"`, `"purple"` or `"pink"`. It colors the icon, never the text, and an icon without one is gray. A `color` without an `icon` is a dot.

Saving a config with any other name is an error.

Colors show on pages, in menus and in the command palette. In the sidebar and the header every icon is gray, and amber for what's open.

Color what should stand out, such as bugs, the highest priority and work in progress, and leave the rest gray: the types and statuses most work items have, and finished work. When everything has a color, nothing stands out.

Without either, the label stands alone, or keeps the app's own icon where it has one, as a command's button does. Status, type, tags, parent and the timestamps get icons from the app, in a project where at least one field has one.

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
