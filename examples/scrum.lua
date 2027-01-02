-- ════════════════════════════════════════════════════════════════════════
--  SCRUM · a team working in two-week sprints
-- ════════════════════════════════════════════════════════════════════════
--
--  Work
--    story            user-facing value · estimated in points
--     └─ task         a concrete step   · not estimated
--    bug              a defect          · estimated in points
--    sprint           two weeks of work · has a goal
--
--  Time
--    ├── Sprint 1 ──┤ ├── Sprint 2 ──┤ ├── Sprint 3 ──┤ ──► …
--    Mon          Fri Mon          Fri Mon          Fri
--    • a sprint is a work item of type `sprint`, with its own workflow
--    • it starts on its start date and ends after its end date, by itself
--    • the first sprint is created by hand; each next one by a hook
--
--  Flow: stories, tasks, bugs
--    ┌──────┐     ┌───────┐     ┌────────┐     ┌──────┐
--    │ todo │ ──► │ doing │ ──► │ review │ ──► │ done │
--    └──────┘ ◄── └───────┘ ◄── └────────┘     └──────┘
--    • review ends in a button: Approve, or Send Back with a reason
--
--  Flow: sprints
--    ┌─────────┐ [Start Sprint] ┌────────┐ [End Sprint] ┌──────┐
--    │ planned │ ─────────────► │ active │ ───────────► │ done │
--    └─────────┘  asks the goal └────────┘              └──────┘
--    • on its dates, by itself; or early, by the buttons
--    • a sprint without a goal doesn't start: it waits for one
--
--  Rules
--    • one sprint at a time: sprints never overlap
--    • planning: a story or bug needs points before it joins a sprint;
--      nothing joins a sprint that has ended
--    • sprint end: the next sprint opens; unfinished work moves into it
--
--  Shows
--    • a time-box as a work item type: fields, a workflow, `h.timed`
--    • a field pointing at sprints, and queries through it
--    • its `inverse`: a sprint lists the work planned into it
--    • a type with keys of its own, and naming from them in a hook
--    • a guard keeping sprints apart
--    • a `work_item.transition` hook changing many work items at once
--    • a sprint board, and a backlog split into a section per sprint
--
-- ════════════════════════════════════════════════════════════════════════

local h = require("hectic") -- project, workflows, views, hooks
local f = require("hectic.fields") -- field kinds
local q = require("hectic.query") -- query operators
local time = require("hectic.time")
local work_items = require("hectic.work_items") -- data; not while the config loads

local WORK = { "story", "bug", "task" }
local OPEN = { "todo", "doing", "review" }

-- One at a time: a sprint's dates may not overlap another's.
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

return h.project {
  key = "MOBILE",
  name = "Mobile App",

  -- ── Types ──────────────────────────────────────────────────────────────
  --  `children` = types allowed directly underneath
  --  `workflow` = sprints use `sprint`; the rest use `default`
  --  `key`      = sprints numbered on their own: SPRINT-4, not MOBILE-31
  types = {
    story = { label = "Story", icon = "book", children = { "task" } },
    bug = { label = "Bug", icon = "bug" },
    task = { label = "Task", icon = "check" },
    sprint = { label = "Sprint", icon = "timer", workflow = "sprint", key = "SPRINT" }, -- SPRINT-1, SPRINT-2, …
  },

  -- ── Fields ─────────────────────────────────────────────────────────────
  --    field       kind      on            notes
  --    points      number    story, bug    the estimate
  --    sprint      work_item work          the sprint it's planned into · ⇄ work
  --    work        work_item sprint        what's planned into it · ⇄ sprint
  --    starts_on   date      sprint        required
  --    ends_on     date      sprint        required
  --    goal        text      sprint        why it matters · asked on start
  fields = {
    points = f.number { label = "Points", min = 0, types = { "story", "bug" } },
    sprint = f.work_item {
      label = "Sprint",
      to = { "sprint" },
      types = WORK,
      choices = { status = { "planned", "active" } },
      inverse = "work",
    },
    work = f.work_item { label = "Work", multiple = true },
    starts_on = f.date { label = "Starts", types = { "sprint" }, required = true },
    ends_on = f.date { label = "Ends", types = { "sprint" }, required = true },
    goal = f.text { label = "Goal", multiline = true, types = { "sprint" } },
  },

  -- ── Workflows ──────────────────────────────────────────────────────────
  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "doing", label = "Doing" },
        { "review", label = "Review" },
        { "done", label = "Done" },
      },
      transitions = {
        { from = "todo", to = "doing" },
        { from = "doing", to = "todo" },
        { "submit", label = "Submit for Review", from = "doing", to = "review" },
        { "approve", label = "Approve", from = "review", to = "done" },
        { "send_back", label = "Send Back", from = "review", to = "doing", ask = { "comment" }, requires = { "comment" } },
      },
    },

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

  -- ── Views ──────────────────────────────────────────────────────────────
  --    view      layout    shows
  --    board     board     stories and bugs in the active sprint
  --    backlog   backlog   open work · a section per sprint, then the unplanned
  --    sprints   list      every sprint, by start date
  --
  --  • board: `{ status = "active" }` asks about the sprint, not the story
  --    → moves on by itself when the next sprint starts
  --  • backlog: a section per sprint not done, then "No Sprint"
  --      - drag a story between sections → plans it, through the hooks below
  --      - each heading shows the sprint's `show`: status, dates, goal
  views = {
    board = h.view {
      label = "Board",
      layout = "board",
      new = { "story", "bug" },
      query = { type = { "story", "bug" }, sprint = { status = "active" } },
      columns = "status",
      show = { "points", "tags" },
    },

    backlog = h.view {
      label = "Backlog",
      layout = "backlog",
      new = { "story", "bug", "sprint" },
      query = { type = { "story", "bug" }, status = OPEN },
      sections = { by = "sprint", show = { "status", "ends_on" } },
      show = { "status", "points", "tags" },
    },

    sprints = h.view {
      label = "Sprints",
      layout = "list",
      new = { "sprint" },
      query = { type = "sprint" },
      show = { "status", "ends_on" },
      sort = { "-starts_on" },
    },
  },
  home = "board",

  -- ── Automations ────────────────────────────────────────────────────────
  automations = {
    -- Sprints run on their dates
    --  • ends before starts: the old sprint closes before the next opens
    --  • a move a guard or `requires` refuses waits for tomorrow's pass
    h.timed {
      name = "Sprint Dates",
      types = { "sprint" },
      moves = {
        { field = "ends_on", after = true, from = "active", to = "done" },
        { field = "starts_on", from = "planned", to = "active" },
      },
    },

    -- Naming: SPRINT-4 is "Sprint 4", unless given a title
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

    -- One sprint at a time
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

    -- Planning: an estimate first, and never into a sprint that's over
    --  • actor nil → carried over by the sprint-end hook: always allowed
    h.before {
      name = "Planning Rules",
      on = "work_item.update",
      fields = { "sprint" },
      run = function(item, change)
        local sprint = item.fields.sprint
        if not sprint or not change.actor then
          return
        end
        if sprint.status == "done" then
          return false, ("%s has ended"):format(sprint.title)
        end
        if item.type ~= "task" and not item.fields.points then
          return false, "Estimate before planning into a sprint"
        end
      end,
    },

    -- Sprint end: open the next sprint, carry unfinished work into it
    --
    --      Mon ············ Fri   Sat Sun   Mon ············ Fri
    --      ├──── Sprint 4 ────┤             ├──── Sprint 5 ────┤
    --                        ends_on        ends_on + 3        ends_on + 14
    --
    --  • the next sprint: the earliest planned one, or a new one
    --  • each moved work item's history: "Carried over from Sprint 4"
    h.after {
      name = "Carry Over Unfinished Work",
      on = "work_item.transition",
      types = { "sprint" },
      to = "done",
      run = function(sprint)
        local ends_on = sprint.fields.ends_on
        local next_sprint = work_items.find({ type = "sprint", status = "planned" }, { sort = { "starts_on" }, limit = 1 })[1]
          or work_items.create {
            type = "sprint",
            fields = { starts_on = ends_on + time.days(3), ends_on = ends_on + time.days(14) },
          }

        for _, item in ipairs(work_items.find { sprint = sprint, status = OPEN }) do
          item:update({ fields = { sprint = next_sprint } }, { comment = ("Carried over from %s"):format(sprint.title) })
        end
      end,
    },
  },
}
