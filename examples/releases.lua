-- ════════════════════════════════════════════════════════════════════════
--  RELEASE TRAIN · a library shipping a version every four weeks
-- ════════════════════════════════════════════════════════════════════════
--
--  Work
--    feature          something new for users
--    bug              a defect
--    chore            upkeep: dependencies, CI, docs
--    release          a version: four weeks of work, keyed REL-1, REL-2, …
--
--  Time
--    ├──── 2.1 ────┤├──── 2.2 ────┤├──── 2.3 ────┤ ──► …
--    │   4 weeks   ││             ││             │
--                 ▲ ships: the train leaves on its date, full or not
--    • the last week of a release is the code freeze
--    • each release opens the one after it when it ships
--
--  Flow: work
--    ┌──────┐     ┌───────┐     ┌────────┐ ──[ Merge ]──► ┌────────┐
--    │ todo │ ──► │ doing │ ──► │ review │                │ merged │
--    └──┬───┘ ◄── └───┬───┘ ◄── └───┬────┘                └────────┘
--       └─────────────┴─────┬───────┘
--                           ▼
--                     ┌─────────┐
--                     │ dropped │  asks why
--                     └─────────┘
--
--  Flow: release · on its dates, by itself
--    ┌─────────┐ starts_on ┌──────┐ freezes_on ┌────────┐ after ships_on ┌─────────┐
--    │ planned │ ────────► │ open │ ─────────► │ frozen │ ─────────────► │ shipped │
--    └─────────┘           └──────┘            └────────┘                └─────────┘
--
--  Rules
--    • code freeze: once a release is frozen, only critical work joins it
--    • a release that has shipped takes no more work
--    • release day: the next release opens; unmerged work rides it
--    • "Bump to Next Release" moves a work item onto the next train by hand
--
--  Shows
--    • a release as a type: keys of its own, named "2.n" by a hook
--    • a field pointing at releases, and its `inverse`: a release lists its work
--    • a workflow moved by dates: `h.timed` with three moves
--    • a date set from another in a hook (the freeze)
--    • a backlog split into a section per release, to plan by dragging
--    • a changelog: merged work in a list, a section per release
--    • a command finding the next release with a sorted query
--
-- ════════════════════════════════════════════════════════════════════════

local h = require("hectic") -- project, workflows, views, hooks
local f = require("hectic.fields") -- field kinds and presets
local q = require("hectic.query") -- query operators and the clock
local time = require("hectic.time")
local work_items = require("hectic.work_items") -- data; not while the config loads

local WORK = { "feature", "bug", "chore" }
local OPEN = { "todo", "doing", "review" }
local FREEZE = time.days(7)

-- The release after this one, opening one if nobody has yet.
local function next_release(release)
  local after = { type = "release", starts_on = q.gt(release.fields.starts_on) }
  return work_items.find(after, { sort = { "starts_on" }, limit = 1 })[1]
    or work_items.create {
      type = "release",
      fields = {
        starts_on = release.fields.ships_on + time.days(1),
        ships_on = release.fields.ships_on + time.weeks(4),
      },
    }
end

-- One at a time: a release's weeks may not overlap another's.
local function apart(release)
  local overlapping = work_items.find {
    type = "release",
    starts_on = q.lte(release.fields.ships_on),
    ships_on = q.gte(release.fields.starts_on),
  }
  for _, other in ipairs(overlapping) do
    if other ~= release then
      return false, ("Overlaps %s"):format(other.title)
    end
  end
end

return h.project {
  key = "LIB",
  name = "Client Library",

  types = {
    feature = { label = "Feature", icon = "sparkles" },
    bug = { label = "Bug", icon = "bug" },
    chore = { label = "Chore", icon = "wrench" },
    release = { label = "Release", icon = "tag", workflow = "release", key = "REL" },
  },

  fields = {
    assignee = f.assignee { types = WORK },

    -- work ⇄ its release · change either one and both change
    release = f.work_item {
      label = "Release",
      to = { "release" },
      types = WORK,
      choices = { status = { "planned", "open", "frozen" } },
      inverse = "work",
    },
    work = f.work_item { label = "Work", multiple = true },

    priority = f.select {
      label = "Priority",
      types = WORK,
      options = {
        { "low", label = "Low" },
        { "normal", label = "Normal" },
        { "critical", label = "Critical" },
      },
    },
    reason = f.text { label = "Why Dropped", statuses = { "dropped" } },

    -- a release's dates · freezes_on is set from ships_on by a hook below
    starts_on = f.date { label = "Starts", required = true, types = { "release" } },
    freezes_on = f.date { label = "Freezes", types = { "release" } },
    ships_on = f.date { label = "Ships", required = true, types = { "release" } },
    theme = f.text { label = "Theme", types = { "release" } },
  },

  workflows = {
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "doing", label = "Doing" },
        { "review", label = "Review" },
        { "merged", label = "Merged" },
        { "dropped", label = "Dropped" },
      },
      transitions = {
        { from = "todo", to = "doing" },
        { from = "doing", to = "todo" },
        { from = "doing", to = "review" },
        { from = "review", to = "doing" },
        { "merge", label = "Merge", from = "review", to = "merged" },
        { from = OPEN, to = "dropped", ask = { "reason" }, requires = { "reason" } },
      },
    },

    release = h.workflow {
      initial = "planned",
      statuses = {
        { "planned", label = "Planned" },
        { "open", label = "Open" },
        { "frozen", label = "Frozen" },
        { "shipped", label = "Shipped" },
      },
      transitions = {
        { from = "planned", to = "open" },
        { "freeze", label = "Freeze", from = "open", to = "frozen" },
        { "ship", label = "Ship", from = "frozen", to = "shipped" },
      },
    },
  },

  -- ── Views ──────────────────────────────────────────────────────────────
  --    view        layout    shows
  --    board       board     the open or frozen release's work by status
  --    plan        backlog   open work · a section per release, then unplanned
  --    changelog   list      merged work · a section per release
  --    releases    list      every release, latest first
  --    schedule    calendar  each release from start to ship · drag one to move both dates
  views = {
    board = h.view {
      label = "Board",
      layout = "board",
      new = { "feature", "bug" },
      query = { type = WORK, release = { status = { "open", "frozen" } } },
      columns = "status",
      swimlanes = "assignee",
      show = { "priority", "assignee" },
    },

    plan = h.view {
      label = "Plan",
      layout = "backlog",
      new = { "feature", "bug", "release" },
      query = { type = WORK, status = OPEN },
      sections = { by = "release", show = { "status", "ships_on" } },
      show = { "type", "priority", "assignee" },
    },

    changelog = h.view {
      label = "Changelog",
      layout = "list",
      query = { type = WORK, status = "merged" },
      sections = { by = "release", show = { "ships_on" }, work_items = { type = "release", status = "shipped" } },
      show = { "type" },
      sort = { "key" },
    },

    releases = h.view {
      label = "Releases",
      layout = "list",
      new = { "release" },
      query = { type = "release" },
      show = { "status", "starts_on", "ships_on", "theme" },
      filters = {}, -- releases have no assignee or priority
      sort = { "-starts_on" },
    },

    schedule = h.view {
      label = "Schedule",
      layout = "calendar",
      new = { "release" },
      query = { type = "release" },
      starts = "starts_on",
      ends = "ships_on",
      show = { "status" },
      filters = {},
    },
  },
  filters = {
    mine = h.filter { label = "Mine", where = { assignee = q.me() } },
    critical = h.filter { label = "Critical", where = { priority = "critical" } },
  },
  home = "plan",

  automations = {
    -- Releases move on their dates: ship, freeze, then open the next
    h.timed {
      name = "Release Dates",
      types = { "release" },
      moves = {
        { field = "ships_on", after = true, from = "frozen", to = "shipped" },
        { field = "freezes_on", from = "open", to = "frozen" },
        { field = "starts_on", from = "planned", to = "open" },
      },
    },

    -- REL-3 is "2.3", unless given a title; the freeze is its last week
    h.before {
      name = "Name the Release",
      on = "work_item.create",
      types = { "release" },
      run = function(release)
        if release.title == "" then
          release.title = ("2.%d"):format(release.number)
        end
        release.fields.freezes_on = release.fields.ships_on - FREEZE
      end,
    },
    h.before {
      name = "Move the Freeze",
      on = "work_item.update",
      types = { "release" },
      fields = { "ships_on" },
      run = function(release)
        release.fields.freezes_on = release.fields.ships_on - FREEZE
      end,
    },

    -- One release at a time
    h.before {
      name = "One Release at a Time",
      on = "work_item.create",
      types = { "release" },
      run = apart,
    },
    h.before {
      name = "One Release at a Time",
      on = "work_item.update",
      types = { "release" },
      fields = { "starts_on", "ships_on" },
      run = apart,
    },

    -- Code freeze and shipped releases
    --  • actor nil → carried over by the release-day hook: always allowed
    h.before {
      name = "Code Freeze",
      on = "work_item.update",
      fields = { "release" },
      run = function(item, change)
        local release = item.fields.release
        if not release or not change.actor then
          return
        end
        if release.status == "shipped" then
          return false, ("%s has shipped"):format(release.title)
        end
        if release.status == "frozen" and item.fields.priority ~= "critical" then
          return false, ("%s is in code freeze: only critical work joins it"):format(release.title)
        end
      end,
    },

    -- Release day: the train leaves
    --  • open work rides the next release, with a note in its history
    h.after {
      name = "Release Day",
      on = "work_item.transition",
      types = { "release" },
      to = "shipped",
      run = function(release)
        local following = next_release(release)
        for _, item in ipairs(work_items.find { release = release, status = OPEN }) do
          item:update({ fields = { release = following } }, { comment = ("Missed %s"):format(release.title) })
        end
      end,
    },

    h.command {
      name = "Bump to Next Release",
      types = WORK,
      run = function(item)
        local release = item.fields.release
        if not release then
          error("Plan it into a release first")
        end
        item:update({ fields = { release = next_release(release) } })
      end,
    },
  },
}
