-- ════════════════════════════════════════════════════════════════════════
--  SCRUM · a team working in two-week sprints
-- ════════════════════════════════════════════════════════════════════════
--
--  Work
--    story            user-facing value · estimated in points
--     └─ task         a concrete step   · not estimated
--    bug              a defect          · estimated in points
--
--  Time
--    ├── Sprint 1 ──┤ ├── Sprint 2 ──┤ ├── Sprint 3 ──┤ ──► …
--    Mon          Fri Mon          Fri Mon          Fri
--    • 2 weeks each, Monday to Friday
--    • the first sprint is created by hand; each next one by a hook
--    • each sprint has a goal: one sentence on why it matters
--
--  Flow
--    ┌──────┐     ┌───────┐     ┌────────┐     ┌──────┐
--    │ todo │ ──► │ doing │ ──► │ review │ ──► │ done │
--    └──────┘ ◄── └───────┘ ◄── └────────┘     └──────┘
--    ◄── sends work back a step
--    • review ends in a button: Approve, or Send Back with a reason
--
--  Rules
--    • planning: the sprint needs a goal, and a story or bug needs points,
--      before it joins the sprint
--    • sprint end: the next sprint opens; unfinished work moves into it
--
--  Shows
--    • a kind of cycle with a field of its own: the sprint goal
--    • a field linking tasks to a sprint
--    • a repeating cadence built from a hook and `cycles.create`
--    • a `task.update` hook filtered to one field
--    • a `cycle.end` hook changing many tasks at once
--    • named transitions: buttons, with a form that asks for a comment
--    • a list of statuses to find unfinished work
--    • a sprint board and a hand-ordered backlog
--
-- ════════════════════════════════════════════════════════════════════════

local h = require("hectic") -- project, workflows, views, hooks
local f = require("hectic.fields") -- field kinds
local q = require("hectic.query") -- query operators
local time = require("hectic.time")
local cycles = require("hectic.cycles") -- data; not while the config loads

return h.project {
  key = "MOBILE",
  name = "Mobile App",

  -- ── Types ──────────────────────────────────────────────────────────────
  --  `children` = types allowed directly underneath
  types = {
    story = { label = "Story", icon = "book", children = { "task" } },
    bug = { label = "Bug", icon = "bug" },
    task = { label = "Task", icon = "check" },
  },

  -- ── Sprints ────────────────────────────────────────────────────────────
  --  • one kind of cycle: `sprint`
  --  • a sprint is not a task: its own dates, its own fields, no key
  --      - the first one is created by hand, in the UI
  --      - every next one is created by the hook at the bottom
  --
  --    ┌─ Sprint 4 ───────────────────────────────┐
  --    │ Mon 1 Mar → Fri 12 Mar   · running       │
  --    │ goal  Checkout works on mobile           │
  --    └──────────────────────────────────────────┘
  --  • `name`   turns a sprint's number into "Sprint 1", …
  --  • `fields` the sprint's own fields → goal
  --  • state    upcoming · running · past, from the dates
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

  -- ── Fields ─────────────────────────────────────────────────────────────
  --    field    kind     on            notes
  --    points   number   story, bug    the estimate
  --    sprint   cycle    all           the sprint it's planned into
  fields = {
    points = f.number { label = "Points", min = 0, types = { "story", "bug" } },
    sprint = f.cycle { label = "Sprint", kind = "sprint" },
  },

  -- ── Workflow ───────────────────────────────────────────────────────────
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "doing", label = "Doing" },
        { "review", label = "Review" },
        { "done", label = "Done" },
      },
      -- transitions
      --  • unnamed → a plain move: drag the card, or pick the status
      --  • named   → also a button on the task: { "name", label = … }
      --  • ask     → a form shown on the move · requires → must be filled
      --
      --    review ──[ Approve ]──────────────────────────► done
      --       └────[ Send Back ]─ form: comment (required) ─► doing
      transitions = {
        { from = "todo", to = "doing" },
        { from = "doing", to = "todo" },
        { "submit", label = "Submit for Review", from = "doing", to = "review" },
        { "approve", label = "Approve", from = "review", to = "done" }, -- done only via review
        {
          "send_back",
          label = "Send Back",
          from = "review",
          to = "doing",
          ask = { "comment" },
          requires = { "comment" },
        },
      },
    },
  },

  -- ── Views ──────────────────────────────────────────────────────────────
  --    view      layout    shows
  --    board     board     stories and bugs in the running sprint
  --    planning  board     open work · a column per sprint not yet past
  --    backlog   backlog   unplanned work, ordered by hand
  --
  --  • board: `{ state = "running" }` asks about the sprint, not the task
  --    → moves on by itself when the next sprint starts
  --  • backlog: new work joins at the bottom; planning it into a sprint
  --    takes it out (it no longer matches the query)
  views = {
    board = h.view {
      label = "Board",
      layout = "board",
      query = { type = { "story", "bug" }, sprint = { state = "running" } },
      columns = "status",
      show = { "points", "tags" },
    },

    -- a column per sprint not yet past · drag a card in → plans it
    --    ┌──────────┐   ┌──────────┐
    --    │ Sprint 4 │   │ Sprint 5 │
    --    └──────────┘   └──────────┘
    planning = h.view {
      label = "Planning",
      layout = "board",
      query = { type = { "story", "bug" }, status = "todo" },
      columns = "sprint",
      show = { "points" },
    },

    backlog = h.view {
      label = "Backlog",
      layout = "backlog",
      query = { type = { "story", "bug" }, sprint = q.none, status = "todo" },
      show = { "points", "tags" },
    },
  },
  home = "board",

  -- ── Automations ────────────────────────────────────────────────────────
  automations = {
    -- Goal and estimate before planning
    --  • { fields = { "sprint" } } → only when the sprint changes
    --  • task        the task as it would be after the change
    --  • sprint.fields.goal → the sprint's own field
    --  • tasks are exempt from points: their story carries the estimate
    --  • actor nil → carried over by the sprint-end hook, not planned:
    --    the next sprint may not have its goal yet
    h.before("task.update", { fields = { "sprint" } }, function(task, change)
      local sprint = task.fields.sprint
      if not sprint then
        return -- taken out of a sprint
      end
      if change.actor and not sprint.fields.goal then
        return false, ("Set a goal for %s before planning into it"):format(sprint.name)
      end
      if task.type ~= "task" and not task.fields.points then
        return false, "Estimate before planning into a sprint"
      end
    end),

    -- Sprint end: open the next sprint, carry unfinished work into it
    --  • fires when the sprint's last day is over
    --
    --      Mon ············ Fri   Sat Sun   Mon ············ Fri
    --      ├──── Sprint 4 ────┤             ├──── Sprint 5 ────┤
    --                        ends_on        ends_on + 3        ends_on + 14
    --
    --  • todo + active work → the new sprint
    --  • comment in each task's history: "Carried over from Sprint 4"
    --  • the new sprint starts without a goal → planning waits for one
    h.after("cycle.end", { kind = "sprint" }, function(sprint)
      local next_sprint = sprint.next
        or cycles.create {
          kind = "sprint",
          starts_on = sprint.ends_on + time.days(3),
          ends_on = sprint.ends_on + time.days(14),
        }

      for _, task in ipairs(sprint:tasks { status = { "todo", "doing", "review" } }) do
        task:update({ fields = { sprint = next_sprint } }, { comment = ("Carried over from %s"):format(sprint.name) })
      end
    end),
  },
}
