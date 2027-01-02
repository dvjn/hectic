-- ════════════════════════════════════════════════════════════════════════
--  KANBAN · a software team in continuous flow: no sprints, a WIP limit
-- ════════════════════════════════════════════════════════════════════════
--
--  Work
--    story                a feature
--     └─ task             a concrete step
--    bug                  a defect · has a severity
--     └─ task
--
--  Flow of work
--    ┌─────────────────┐    ┌─────────────────────┐    ┌───────────────┐
--    │ To Do           │ ─► │ In Progress   max 3 │ ─► │ Done          │
--    │ todo            │    │ doing · review      │    │ done · wontdo │
--    └─────────────────┘    └─────────────────────┘    └───────────────┘
--    • the backlog view orders To Do by hand: the top is pulled next
--    • pull, don't push: a card starts only when In Progress has room
--
--  Flow: stories, tasks
--    ┌──────┐     ┌───────┐     ┌────────┐ ──[ Approve ]──► ┌──────┐
--    │ todo │ ──► │ doing │ ──► │ review │                  │ done │
--    └──┬───┘ ◄── └───┬───┘ ◄── └───┬────┘                  └──────┘
--       │             │   [ Send Back ]  needs a comment
--       └─────────────┴──────┬──────┘
--                            ▼
--                      ┌──────────┐
--                      │ won't do │  asks for a reason
--                      └──────────┘
--
--  Flow: bugs
--    ┌─────┐ [Confirm] ┌───────────┐ [Start Fix] ┌────────┐ [Resolve] ┌───────┐
--    │ new │ ────────► │ confirmed │ ──────────► │ fixing │ ────────► │ fixed │
--    └──┬──┘           └───────────┘             └────────┘           └───────┘
--       │ [Reject]  needs a comment
--       ▼
--    ┌─────────┐
--    │ invalid │
--    └─────────┘
--
--  Rules
--    • at most 3 stories and tasks in progress: finish before starting
--    • nothing finishes while it has unfinished children
--    • critical bugs need an assignee before fixing starts
--    • starting a task starts its story or bug
--    • 14 days untouched in review → sent back to doing
--    • "[web] Fix login" → area = web, when area is left empty
--
--  Shows
--    • two workflows, named transitions as buttons, forms on moves
--    • field presets, select options, computed fields
--    • guards and `requires`
--    • hooks: fill in, reject, cascade · a scheduled job · a command
--    • views: a backlog feeding a WIP-limited board, a bug backlog,
--      and "my work" for whoever is looking
--    • a card: what the board and the hover previews show
--
-- ════════════════════════════════════════════════════════════════════════

local h = require("hectic") -- project, workflows, views, hooks
local f = require("hectic.fields") -- field kinds and presets
local q = require("hectic.query") -- query operators
local time = require("hectic.time")
local work_items = require("hectic.work_items") -- data; not while the config loads

-- Max cards in progress per person.
local WIP_LIMIT = 3
local IN_PROGRESS = { "doing", "review" }

-- Statuses by meaning, across both workflows. Hectic gives statuses none.
--              stories, tasks           bugs
--    open      todo · doing · review    new · confirmed · fixing
--    finished  done · wontdo            fixed · invalid
local OPEN = { "todo", "doing", "review", "new", "confirmed", "fixing" }
local FINISHED = { "done", "wontdo", "fixed", "invalid" }

-- ── Helpers ──────────────────────────────────────────────────────────────

-- Guard: block finishing while children are unfinished.
--  • used by both workflows
--  • return false, msg → blocked · return nothing → allowed
local function no_open_children(item)
  local open = work_items.count { parent = item, status = OPEN }
  if open > 0 then
    return false, ("%d open child work items"):format(open)
  end
end

-- Guard: keep work from starting while something that blocks it is unfinished.
local function not_blocked(item)
  for _, blocker in item.fields.blocked_by or {} do
    if table.find(OPEN, blocker.status) then
      return false, ("Blocked by %s"):format(blocker.key)
    end
  end
end

-- "[Web] Fix login" → "web" · "Fix login" → nil
local function area_from_title(item)
  local prefix = item.title:match("^%[(%w+)%]")
  if prefix then
    return prefix:lower()
  end
end

return h.project {
  key = "SHOP", -- work item keys: SHOP-1, SHOP-2, …
  name = "Online Shop",
  icon = "shopping-cart", -- a name from lucide.dev/icons, as every icon below

  --  • `color` beside an icon: for what should stand out · gray without one
  --      red bugs, critical · orange high · blue in progress · purple in review

  -- ── Types ──────────────────────────────────────────────────────────────
  --  • `children`  types allowed directly underneath
  --  • `workflow`  bugs use `triage`; the rest use `default`
  types = {
    story = { label = "Story", icon = "book", children = { "task" } },
    bug = { label = "Bug", icon = "bug", color = "red", children = { "task" }, workflow = "triage" },
    task = { label = "Task", icon = "check" },
  },

  -- ── Fields ─────────────────────────────────────────────────────────────
  --  built in on every work item: title · description · tags
  --
  --    field            kind      on            notes
  --    assignee         preset    all           who's doing it
  --    estimate         preset    story, task   1 · 2 · 3 · 5 · 8
  --    due              preset    all           "overdue" tag once passed
  --    area             select    all           filled from title if empty
  --    severity         select    bug           required from creation
  --    reason           text      all           only in won't do, asked on the way in
  --    blocks           items     all           ⇄ blocked_by
  --    duplicates       item      bug           ⇄ duplicated_by
  --    related          items     all           ⇄ itself
  --    days_in_status   computed  all
  --    progress         computed  all           0–1, empty without children
  --
  --  • every field needs a `label`: what the UI shows
  --  • presets (f.*): ready-made fields with their own label and hooks
  --  • select options: { key, label } · key for code, label for people,
  --    list order = sort order
  --  • inverse: the field that shows the same thing from the other work item;
  --    change either one and both change
  --  • computed: recalculated whenever read, never stored, not queryable
  --  • icon: shown beside the label; Status, Tags and the rest of what every
  --    work item has get one from the app once a field has one
  fields = {
    assignee = f.assignee { icon = "user" },
    estimate = f.estimate { icon = "gauge", scale = { 1, 2, 3, 5, 8 }, types = { "story", "task" } },
    due = f.due { icon = "calendar", overdue_tag = "overdue", done = { "done", "wontdo", "fixed", "invalid" } },
    area = f.select {
      label = "Area",
      icon = "layers",
      options = {
        { "api", label = "API" },
        { "web", label = "Web" },
        { "infra", label = "Infrastructure" },
      },
    },
    severity = f.select {
      label = "Severity",
      icon = "flame",
      types = { "bug" },
      required = true,
      options = {
        { "low", label = "Low", icon = "arrow-down" },
        { "high", label = "High", icon = "arrow-up", color = "orange" },
        { "critical", label = "Critical", icon = "triangle-exclamation-point", color = "red" },
      },
    },
    reason = f.text { label = "Close Reason", statuses = { "wontdo" } },

    blocks = f.work_item { label = "Blocks", multiple = true, inverse = "blocked_by" },
    blocked_by = f.work_item { label = "Blocked By", multiple = true },
    duplicates = f.work_item { label = "Duplicates", types = { "bug" }, to = { "bug" }, inverse = "duplicated_by" },
    duplicated_by = f.work_item { label = "Duplicated By", multiple = true },
    related = f.work_item { label = "Related", multiple = true, inverse = "related" },

    days_in_status = f.computed {
      label = "Days in Status",
      value = function(item)
        return (q.now() - item.status_changed_at):days()
      end,
    },

    progress = f.computed {
      label = "Progress",
      value = function(item)
        local total = work_items.count { parent = item }
        if total == 0 then
          return nil
        end
        return work_items.count { parent = item, status = FINISHED } / total
      end,
    },
  },

  -- ── Workflows ──────────────────────────────────────────────────────────
  --  statuses     { name, label } · list order = column order
  --  transitions  unnamed → a plain move: drag the card, or pick the status
  --               named   → also a button: { "name", label = … }
  --               ask     → a form on the move · requires → must be filled
  workflows = {
    -- stories and tasks
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do", icon = "circle" },
        { "doing", label = "Doing", icon = "circle-dot", color = "blue" },
        { "review", label = "Review", icon = "eye", color = "purple" },
        { "done", label = "Done", icon = "circle-check" },
        { "wontdo", label = "Won't Do", icon = "circle-slash" },
      },
      transitions = {
        { from = "todo", to = "doing", guard = not_blocked },
        { from = "doing", to = "todo" },
        { "block", label = "Block", from = "doing", to = "todo", ask = { "comment" }, requires = { "comment" } },
        { "submit", label = "Submit for Review", from = "doing", to = "review" },
        { "approve", label = "Approve", icon = "check", from = "review", to = "done", guard = no_open_children },
        {
          "send_back",
          label = "Send Back",
          icon = "undo-2",
          from = "review",
          to = "doing",
          ask = { "comment" },
          requires = { "comment" },
        },
        { from = "*", to = "wontdo", ask = { "reason", "comment" }, requires = { "reason" } },
      },
    },

    -- bugs: every move is a button
    triage = h.workflow {
      initial = "new",
      statuses = {
        { "new", label = "New", icon = "circle-dashed" },
        { "confirmed", label = "Confirmed", icon = "circle" },
        { "fixing", label = "Fixing", icon = "circle-dot", color = "blue" },
        { "fixed", label = "Fixed", icon = "circle-check" },
        { "invalid", label = "Invalid", icon = "circle-slash" },
      },
      transitions = {
        { "confirm", label = "Confirm", from = "new", to = "confirmed", ask = { "severity" } },
        { "reject", label = "Reject", from = "new", to = "invalid", ask = { "comment" }, requires = { "comment" } },
        { "start_fix", label = "Start Fix", from = "confirmed", to = "fixing", ask = { "assignee" }, guard = not_blocked },
        { "resolve", label = "Resolve", from = "fixing", to = "fixed", guard = no_open_children },
      },
    },
  },

  -- ── Card ───────────────────────────────────────────────────────────────
  --  what the board shows of a work item, and hovering a link to one
  --
  --    ┌──────────────────────────────────┐
  --    │ SHOP-12  Story  Doing            │  a row: side by side
  --    │ Save the cart between visits     │
  --    │ Keep what's in it for 30 days,   │  at most 2 lines
  --    │ signed in or not …               │
  --    │ Ana  Web  [5]       [Due Dec 10] │  chips: what to notice
  --    │ #cart                            │
  --    └──────────────────────────────────┘
  --  • shown in this order; an empty value takes no space
  --  • the board leaves out what a column or lane says: the assignee, and
  --    the status under To Do
  card = h.card {
    h.row { "key", "type", "status" },
    "title",
    h.text { "description", lines = 2 },
    h.row {
      "assignee",
      "area",
      h.chip { "severity" },
      h.chip { "estimate" },
      h.chip { "due", label = true, align = "right" },
    },
    "tags",
  },

  -- ── Views ──────────────────────────────────────────────────────────────
  --    view      layout    shows
  --    backlog   backlog   stories not started, ordered by hand
  --    board     board     stories and tasks · a lane per assignee
  --    bugs      backlog   bugs waiting for triage or a fix
  --    mine      list      the viewer's unfinished work, soonest due first
  --
  --  board columns
  --    ┌────────┐   ┌─────────────────┐   ┌──────────────┐
  --    │ To Do  │   │ In Progress     │   │ Done         │
  --    │ todo   │   │ doing · review  │   │ done · wontdo│
  --    └────────┘   └─────────────────┘   └──────────────┘
  --  • a column can hold several statuses; a card dropped on it can move
  --    into any of them, even from within: Doing → Review in In Progress
  views = {
    backlog = h.view {
      label = "Backlog",
      icon = "list-ordered",
      layout = "backlog",
      new = { "story", "bug" },
      query = { type = "story", status = "todo" },
      show = { "estimate", "area", "tags" },
    },

    board = h.view {
      label = "Board",
      icon = "square-kanban",
      layout = "board",
      new = { "story", "bug" },
      query = { type = { "story", "task" } },
      columns = {
        { label = "To Do", icon = "circle", where = { status = "todo" } },
        { label = "In Progress", icon = "circle-dot", color = "blue", where = { status = IN_PROGRESS } },
        { label = "Done", icon = "circle-check", where = { status = FINISHED } },
      },
      swimlanes = "assignee",
    },

    bugs = h.view {
      label = "Bugs",
      icon = "bug",
      layout = "backlog",
      new = { "bug" },
      query = { type = "bug", status = { "new", "confirmed" } },
      show = { "severity", "area", "tags" },
    },

    -- q.me() = whoever is looking → one view, everyone's own work
    mine = h.view {
      label = "My Work",
      icon = "user",
      layout = "list",
      query = { assignee = q.me(), status = OPEN },
      show = { "status", "due", "progress" },
      sort = { "due", "-updated_at" },
    },
  },
  home = "board",

  -- ── Automations ────────────────────────────────────────────────────────
  --  before   runs on the proposed change, before saving
  --           • edit the work item, or return false, msg to cancel
  --  after    runs once the change is saved
  --           • can't undo it; changes other work items instead
  --           • those changes run hooks too → cascades work
  --  events   object.action: work_item.create · work_item.transition · …
  --  filter   { types = …, to = … } → the hook runs only for those
  automations = {
    -- WIP limit: pull, don't push
    --  • per person: the cards assigned to whoever will do it
    --  • starting an unassigned card makes it yours
    --  • only starting new work is blocked: cards already in progress always move on
    --  • a card sent back from review never hits the limit
    --  • starting a task starts its story without counting twice
    h.before {
      name = "WIP Limit",
      on = "work_item.transition",
      types = { "story", "task" },
      from = "todo",
      to = "doing",
      run = function(item, change)
        if change.source.kind == "hook" then
          return
        end
        if item.fields.assignee == nil then
          item.fields.assignee = change.actor
        end
        local who = item.fields.assignee
        if who == nil then
          return
        end
        local open = work_items.count { type = { "story", "task" }, status = IN_PROGRESS, assignee = who }
        if open >= WIP_LIMIT then
          local whose = if who == change.actor then "You have" else who.name .. " has"
          return false, ("%s %d cards in progress. Finish one first."):format(whose, open)
        end
      end,
    },

    -- area from title, when left empty
    h.before {
      name = "Area from Title",
      on = "work_item.create",
      run = function(item)
        item.fields.area = item.fields.area or area_from_title(item)
      end,
    },

    -- critical bugs need an owner before fixing starts
    h.before {
      name = "Owner for Critical Bugs",
      on = "work_item.transition",
      types = { "bug" },
      to = "fixing",
      run = function(bug)
        if bug.fields.severity == "critical" and not bug.fields.assignee then
          return false, "Critical bugs need an assignee before work starts"
        end
      end,
    },

    -- starting a task starts its story or bug
    --    task   SHOP-12  todo ─► doing        ◄ you move it
    --    story  SHOP-7   todo ─► doing        ◄ hook: "Started via SHOP-12"
    --    bug    SHOP-9   confirmed ─► fixing  ◄ hook, the same way
    --  • a bug still `new` isn't confirmed yet → left alone
    h.after {
      name = "Start the Parent",
      on = "work_item.transition",
      types = { "task" },
      to = IN_PROGRESS,
      run = function(task)
        local parent = task.parent
        local next_status = parent and ({ todo = "doing", confirmed = "fixing" })[parent.status]
        if next_status then
          parent:transition(next_status, { comment = ("Started via %s"):format(task.key) })
        end
      end,
    },

    -- nightly 03:00: stale reviews → sent back
    --  • stale = in review, untouched for 14 days
    --  • `via` picks the named transition; its comment is required
    h.schedule {
      name = "Send Back Stale Reviews",
      when = "daily 03:00",
      run = function()
        for _, item in ipairs(work_items.find { status = "review", updated_at = q.lt(q.now() - time.days(14)) }) do
          item:transition("doing", { via = "send_back", comment = "Stale in review for 14 days" })
        end
      end,
    },

    -- palette command on stories
    --    input:  a list, one item per subtask
    --    result: one task per item, under the story
    h.command {
      name = "Split into Subtasks",
      icon = "list-tree",
      types = { "story" },
      input = f.list { label = "Subtasks", min = 1 },
      run = function(story, subtasks)
        for _, title in ipairs(subtasks) do
          work_items.create { type = "task", parent = story, title = title }
        end
      end,
    },
  },
}
