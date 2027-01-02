-- ════════════════════════════════════════════════════════════════════════
--  MILESTONES · a website relaunch planned against dated goals
-- ════════════════════════════════════════════════════════════════════════
--
--  Work
--    milestone        a dated goal: "Beta for partners", "Launch"
--    page             a page of the new site
--    task             any other piece of work
--
--  Time
--    milestones are work items with a due date, keyed MS-1, MS-2, …, and may overlap
--    ──●── Content freeze ──────●── Beta ─────────●── Launch ──►
--         due 12 Dec                due 9 Jan          due 30 Jan
--
--  Flow: pages, tasks           Flow: milestones
--    ┌──────┐   ┌───────┐         ┌──────┐ ──[ Reached ]──► ┌─────────┐
--    │ todo │ ⇄ │ doing │         │ open │                  │ reached │
--    └──────┘   └───┬───┘         └──┬───┘ ──[ Drop ]─────► ┌─────────┐
--                   ▼                │                      │ dropped │
--               ┌──────┐             │                      └─────────┘
--               │ done │
--               └──────┘
--
--  Rules
--    • a milestone is reached only when all its work is done
--
--  Shows
--    • a work item field pointing at another type: work → its milestone
--    • its `inverse`: a milestone lists its work
--    • a backlog split into a section per open milestone
--    • a board with a lane per milestone
--    • a computed field counting other work items
--
-- ════════════════════════════════════════════════════════════════════════

local h = require("hectic") -- project, workflows, views, hooks
local f = require("hectic.fields") -- field kinds and presets
local work_items = require("hectic.work_items") -- data; not while the config loads

local WORK = { "page", "task" }
local UNFINISHED = { "todo", "doing" }

return h.project {
  key = "WEB",
  name = "Website Relaunch",

  types = {
    milestone = { label = "Milestone", icon = "flag", workflow = "milestone", key = "MS" },
    page = { label = "Page", icon = "file" },
    task = { label = "Task", icon = "check" },
  },

  fields = {
    assignee = f.assignee { types = WORK },
    due = f.date { label = "Due", types = { "milestone" } },

    -- work ⇄ its milestone · change either one and both change
    milestone = f.work_item {
      label = "Milestone",
      to = { "milestone" },
      types = WORK,
      choices = { status = "open" },
      inverse = "work",
    },
    work = f.work_item { label = "Work", multiple = true },

    -- how much of a milestone's work is done, 0–1
    progress = f.computed {
      label = "Progress",
      value = function(milestone)
        if milestone.type ~= "milestone" then
          return nil
        end
        local total = work_items.count { milestone = milestone }
        if total == 0 then
          return nil
        end
        return work_items.count { milestone = milestone, status = "done" } / total
      end,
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
      transitions = {
        { from = "todo", to = "doing" },
        { from = "doing", to = "todo" },
        { from = "doing", to = "done" },
        { from = "done", to = "doing" },
      },
    },

    -- reached and dropped have no way out: the milestone is closed, and
    -- the roadmap stops offering it
    milestone = h.workflow {
      initial = "open",
      statuses = {
        { "open", label = "Open" },
        { "reached", label = "Reached" },
        { "dropped", label = "Dropped" },
      },
      transitions = {
        {
          "reach",
          label = "Reached",
          from = "open",
          to = "reached",
          guard = function(milestone)
            local left = work_items.count { milestone = milestone, status = UNFINISHED }
            if left > 0 then
              return false, ("%d work items still to do"):format(left)
            end
          end,
        },
        { "drop", label = "Drop", from = "open", to = "dropped", ask = { "comment" }, requires = { "comment" } },
      },
    },
  },

  -- ── Views ──────────────────────────────────────────────────────────────
  --    view         layout    shows
  --    roadmap      backlog   unfinished work · a section per open milestone
  --    board        board     work by status · a lane per milestone
  --    milestones   list      milestones, soonest due first
  views = {
    roadmap = h.view {
      label = "Roadmap",
      layout = "backlog",
      new = { "page", "milestone" },
      query = { type = WORK, status = UNFINISHED },
      sections = { by = "milestone", show = { "due" } },
      show = { "type", "status", "assignee" },
    },

    board = h.view {
      label = "Board",
      layout = "board",
      new = { "page", "task" },
      query = { type = WORK },
      columns = "status",
      swimlanes = "milestone",
      show = { "assignee" },
    },

    milestones = h.view {
      label = "Milestones",
      layout = "list",
      new = { "milestone" },
      query = { type = "milestone" },
      show = { "due", "status", "progress" },
      sort = { "due" },
    },
  },
  home = "roadmap",
}
