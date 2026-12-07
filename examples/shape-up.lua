-- ════════════════════════════════════════════════════════════════════════
--  SHAPE UP · fixed six-week cycles of shaped, bet-on work
--             as in Basecamp's book "Shape Up" (Ryan Singer)
-- ════════════════════════════════════════════════════════════════════════
--
--  Work
--    pitch                one piece of work, from raw idea to shipped
--     ├─ scope            a part that can be finished on its own · on the hill
--     │   └─ task         a step inside a scope
--     └─ task             a step not yet grouped into a scope
--    chore                cool-down work: a bug, a cleanup, an experiment
--
--  Words
--    appetite         how much time a problem is worth, set before designing
--                     · small batch = 1–2 weeks · big batch = the whole cycle
--                     · fixed time, variable scope: the work bends, not the time
--    pitch            a shaped idea: problem · appetite · solution
--                     · rabbit holes · no-gos
--    betting table    meets in cool-down; picks pitches for the next cycle
--    bet              a pitch picked for one cycle, handed whole to a team
--    hill             uphill = figuring out how · downhill = known work left
--    imagined task    planned before the work · discovered: found by doing it
--                     · the team writes both; the list grows all cycle
--    ~ title          a nice-to-have: built if time allows, cut if not
--    baseline         what customers have today; ship when it beats that
--    circuit breaker  no extensions by default: unshipped work stops
--
--  Time
--    ├──── Cycle 1 ────┼ Cool-down 1 ┼──── Cycle 2 ────┼ Cool-down 2 ┼ …
--    │     6 weeks     │   2 weeks   │     6 weeks     │   2 weeks   │
--    ▲                 ▲             ▲
--    cycle starts      cycle ends    next cycle starts
--    bets → building   breaker       unbet pitches let go
--                      cool-down ends → extensions run out
--    • cycles and cool-downs are types too, each with its dates and keys:
--      CYCLE-1, COOL-1, …; they start and end on their dates by themselves
--    • created by hand, at the betting table: only one cycle ahead, so
--      nothing here creates them
--    • cool-down: no scheduled work · chores, shaping, the betting table
--
--  Flow: pitch · shaping and betting
--    ┌──────────┐     ┌─────────┐     ┌─────────┐     ┌─────┐
--    │ raw idea │ ──► │ shaping │ ──► │ pitched │ ──► │ bet │ ──► building
--    └────┬─────┘ ◄── └────┬────┘ ◄── └────┬────┘ ◄── └─────┘
--         │                │               │
--         └────────────────┼───────────────┘
--                          ▼
--                      ┌────────┐
--                      │ let go │ ──► shaping · pitched   (lobby again)
--                      └────────┘
--    • raw idea → shaping: needs an appetite
--    • shaping → pitched: needs all five parts of the pitch
--    • pitched → bet: needs the next cycle
--
--  Flow: pitch · building
--    ┌──────────┐     ┌─────────┐
--    │ building │ ──► │ shipped │ ◄─────────┐
--    └────┬─────┘     └─────────┘           │
--         ├──────────────────────┐          │
--         ▼                      ▼          │
--  ┌─────────────┐         ┌──────────┐     │
--  │ not shipped │ ◄────── │ extended │ ────┘
--  └──────┬──────┘         └──────────┘
--         ▼
--      shaping    reshape before any new bet
--    • shipped: every must-have done, better than what customers have now
--    • extended: rare; only downhill must-haves left; ends with cool-down
--    • not shipped: the circuit breaker, at the cycle's end
--
--  Flow: scope · the hill
--    ┌────────┐     ┌──────────┐     ┌──────┐
--    │ uphill │ ──► │ downhill │ ──► │ done │
--    └───┬────┘ ◄── └────┬─────┘     └──────┘
--        │               │
--        └───────┬───────┘
--                ▼
--             ┌─────┐
--             │ cut │  ~ scopes only
--             └─────┘
--    • uphill: figuring out how · downhill: only known work left
--    • back uphill when a new unknown turns up
--
--  The hill · each scope is a dot the team drags along it
--                        top · 50
--                     ╭──────●──────╮
--              ╭──────╯             ╰──────╮
--       ╭──────╯   uphill     downhill     ╰──────╮
--       0                                       100
--       figuring out how            making it happen
--    • `position` 0–100 is the dot; the status follows it
--      · drag past 50 → downhill · back under 50 → uphill
--    • move the status instead → the dot jumps to match
--    • every move is in history → the hill can be replayed over time
--
--  Flow: cycle, cool-down
--    ┌──────────┐ on starts_on ┌─────────┐ after ends_on ┌──────┐
--    │ upcoming │ ───────────► │ running │ ────────────► │ over │
--    └──────────┘              └─────────┘               └──────┘
--
--  Flow: task                         Flow: chore
--    ┌──────┐     ┌──────┐             ┌──────┐     ┌───────┐     ┌──────┐
--    │ todo │ ──► │ done │             │ todo │ ──► │ doing │ ──► │ done │
--    └──┬───┘ ◄── └──────┘             └──┬───┘ ◄── └───┬───┘     └──────┘
--       ▼                                 └──────┬──────┘
--    ┌─────┐                                     ▼
--    │ cut │  ~ tasks only                  ┌─────────┐
--    └─────┘                                │ dropped │
--                                           └─────────┘
--
--  Rules
--    • shaping starts with an appetite, before any solution
--    • a pitch reaches the table only with all five parts written
--    • bets go on the next cycle only: one cycle ahead, never further
--    • no backlog: pitches not bet on are let go when the cycle starts
--    • nothing joins a running cycle
--    • tasks are found by building: none before the bet starts
--    • only ~ items can be cut; marking ~ is the scope hammering
--    • scope done / pitch shipped → its leftover ~ items are cut
--    • circuit breaker: still building at cycle end → not shipped
--    • extension: only all-downhill must-haves, only into the cool-down
--    • chores start in cool-down, unless it's a crisis
--    • nobody assigns chores: people pick their own
--
--  Shows
--    • six types, five workflows, cut and dropped work kept apart from done
--    • time-boxes as types: dates, keys of their own, `h.timed`
--    • work item fields pointing at cycles and cool-downs; guards on their status
--    • `requires` on fields; hooks filtered by type, status and field
--    • `after` hooks that cascade cuts, and hooks on a cycle starting and ending
--    • time-based and summary computed fields
--    • a field and a status kept in step by two hooks
--    • views: the hill as a board, the betting table, ideas, cool-down
--
-- ════════════════════════════════════════════════════════════════════════

local h = require("hectic") -- project, workflows, views, hooks
local f = require("hectic.fields") -- field kinds and presets
local q = require("hectic.query") -- query operators
local work_items = require("hectic.work_items") -- data; not while the config loads

local TIMEBOXES = { "cycle", "cooldown" }

-- ── Helpers ──────────────────────────────────────────────────────────────

-- One at a time: cycles follow each other, and cool-downs too.
local function apart(box)
  local overlapping = work_items.find {
    type = box.type,
    starts_on = q.lte(box.fields.ends_on),
    ends_on = q.gte(box.fields.starts_on),
  }
  for _, other in ipairs(overlapping) do
    if other ~= box then
      return false, ("Overlaps %s"):format(other.title)
    end
  end
end

local OPEN = { "todo", "uphill", "downhill" }

-- Nice-to-have?
--  • "~ Remember last filter"      → yes
--  • any task under a "~ …" scope   → yes
--  • everything else is a must-have
local function nice_to_have(item)
  if item.title:match("^~") then
    return true
  end
  local parent = item.parent
  return parent ~= nil and parent.type == "scope" and parent.title:match("^~") ~= nil
end

-- Open must-have children of a pitch or scope.
local function open_must_haves(item)
  local found = {}
  for _, child in ipairs(item:children { status = OPEN }) do
    if not nice_to_have(child) then
      table.insert(found, child)
    end
  end
  return found
end

-- The pitch a scope or task belongs to: its parent, or its scope's parent.
local function pitch_of(item)
  local parent = item.parent
  if parent and parent.type == "scope" then
    return parent.parent
  end
  return parent
end

-- Can a pitch be bet on `cycle`? Rejection or nil.
--  • not one already running or over
--  • not one after the next: bet one cycle ahead
local function next_cycle_only(cycle)
  if cycle.status ~= "upcoming" then
    return false, ("%s has started: nothing joins a running cycle"):format(cycle.title)
  end
  if work_items.count { type = "cycle", status = "upcoming", starts_on = q.lt(cycle.fields.starts_on) } > 0 then
    return false, "Bet on the next cycle only: one cycle ahead, never further"
  end
end

-- Guard: pitched → bet.
--  • a missing cycle is left to `requires`
local function bet_on_next_cycle(pitch)
  if pitch.fields.cycle then
    return next_cycle_only(pitch.fields.cycle)
  end
end

-- Guard: scope → done, pitch → shipped.
--  • every must-have done; ~ items may stay open, they get cut after
local function must_haves_done(item)
  local open = open_must_haves(item)
  if #open > 0 then
    return false, ("%d must-haves open: finish them, or mark them ~"):format(#open)
  end
end

-- Guard: → cut. Decide it's a nice-to-have first, then cut it.
local function only_nice_to_haves(item)
  if not nice_to_have(item) then
    return false, "Only ~ items can be cut: mark it ~ first"
  end
end

-- Guard: building → extended (the book's two conditions).
--  • what's left is must-have: ~ items get cut on the way
--  • what's left is downhill: no unsolved problems, no open questions
--  • unscoped tasks have no place on the hill → scope them first
local function all_downhill(pitch)
  for _, item in ipairs(open_must_haves(pitch)) do
    if item.type ~= "scope" or item.status ~= "downhill" then
      return false, ("%s is not downhill: unsolved work goes back to shaping"):format(item.key)
    end
  end
end

-- Guard: chore todo → doing.
--  • only while the chore's cool-down is running
--  • a crisis (data lost, app down, many see the wrong thing) can't wait
local function in_cooldown(chore)
  if chore.fields.crisis then
    return
  end
  local cooldown = chore.fields.cooldown
  if not cooldown or cooldown.status ~= "running" then
    return false, "Chores wait for cool-down; fill in `crisis` if it truly can't"
  end
end

-- Before a chore is created or reassigned: people pick their own.
--  • actor nil = a job or hook → not a person assigning
local function chores_self_assigned(chore, change)
  local assignee = chore.fields.assignee
  if assignee and change.actor and assignee ~= change.actor then
    return false, "Cool-down work isn't assigned: people pick their own"
  end
end

-- After a scope closes or a pitch ships: cut its leftover ~ items.
local function cut_leftovers(item, change)
  local why = ("Nice-to-have left when %s became %s"):format(item.key, change.to)
  for _, child in ipairs(item:children { status = OPEN }) do
    if nice_to_have(child) then
      child:transition("cut", { comment = why })
    end
  end
end

return h.project {
  key = "CRM",
  name = "Sales CRM",

  -- ── Types ──────────────────────────────────────────────────────────────
  --  • one type for the whole life of a pitch: raw idea → shipped
  --    (a type is fixed at creation; the status says how far it got)
  --  • tasks sit under a pitch until the team groups them into scopes
  --  • chores are top level: they belong to no bet
  --  • cycles and cool-downs: keyed on their own (CYCLE-1, COOL-1)
  types = {
    pitch = { label = "Pitch", icon = "presentation", children = { "scope", "task" }, workflow = "pitch" },
    scope = { label = "Scope", icon = "mountain", children = { "task" }, workflow = "hill" },
    task = { label = "Task", icon = "check" },
    chore = { label = "Cool-Down Work", icon = "wrench", workflow = "chore" },
    cycle = { label = "Cycle", icon = "timer", workflow = "timebox", key = "CYCLE" },
    cooldown = { label = "Cool-Down", icon = "coffee", workflow = "timebox", key = "COOL" },
  },

  -- ── Fields ─────────────────────────────────────────────────────────────
  --    field          kind      on     asked for at
  --    appetite       select    pitch  raw idea → shaping
  --    problem        text      pitch  shaping → pitched
  --    solution       text      pitch  shaping → pitched
  --    rabbit_holes   list      pitch  shaping → pitched
  --    no_gos         list      pitch  shaping → pitched · 1 or more
  --    starts_on      date      cycle, cool-down
  --    ends_on        date      cycle, cool-down
  --    cycle          work_item pitch  the cycle it's bet on
  --    cooldown       work_item chore  the cool-down it's done in
  --    crisis         text      chore  (optional) lets it start mid-cycle
  --    assignee       preset    all    who's doing it
  --    days_left      computed  pitch  building or extended
  --    position       number    scope  0–100 on the hill · 50 = the top
  --    hill           computed  pitch  once it has scopes
  --
  --  the pitch's five parts
  --    problem        one real story of what's broken today, and for whom
  --    appetite       small = 1–2 weeks · big = the whole cycle
  --    solution       rough: places, what's on them, how they connect
  --                   (breadboards, fat-marker sketches); not a spec
  --    rabbit_holes   risky details, settled up front ("None found" counts)
  --    no_gos         what's out, so the team can say no to it · at least one
  fields = {
    appetite = f.select {
      label = "Appetite",
      types = { "pitch" },
      options = {
        { "small", label = "Small Batch" },
        { "big", label = "Big Batch" },
      },
    },
    problem = f.text { label = "Problem", multiline = true, types = { "pitch" } },
    solution = f.text { label = "Solution", multiline = true, types = { "pitch" } },
    rabbit_holes = f.list { label = "Rabbit Holes", types = { "pitch" } },
    no_gos = f.list { label = "No-Gos", min = 1, types = { "pitch" } },
    starts_on = f.date { label = "Starts", required = true, types = TIMEBOXES },
    ends_on = f.date { label = "Ends", required = true, types = TIMEBOXES },
    cycle = f.work_item { label = "Cycle", to = { "cycle" }, types = { "pitch" }, choices = { status = "upcoming" } },
    cooldown = f.work_item { label = "Cool-Down", to = { "cooldown" }, types = { "chore" }, choices = { status = { "upcoming", "running" } } },
    crisis = f.text { label = "Crisis: Why It Can't Wait", types = { "chore" } },
    assignee = f.assignee {},
    position = f.number { label = "Hill Position", min = 0, max = 100, integer = true, types = { "scope" } },

    -- days after today before the circuit breaker
    --  • building  → until the cycle's last day
    --  • extended  → until the cool-down after it ends (none yet → empty)
    --  • reads the clock → recalculated every time it's shown
    days_left = f.computed {
      label = "Days Left",
      value = function(item)
        local cycle = item.type == "pitch" and item.fields.cycle
        if not cycle then
          return nil
        end
        if item.status == "building" then
          return (cycle.fields.ends_on - q.today()):days()
        elseif item.status == "extended" then
          local after = { type = "cooldown", starts_on = q.gt(cycle.fields.ends_on) }
          local cooldown = work_items.find(after, { sort = { "starts_on" }, limit = 1 })[1]
          return cooldown and (cooldown.fields.ends_on - q.today()):days()
        end
      end,
    },

    -- the hill at a glance → "2 uphill · 3 downhill · 4 done"
    --  • progress is read from scopes on the hill, never from task counts:
    --    the task list keeps growing as work is discovered
    hill = f.computed {
      label = "Hill",
      value = function(item)
        if item.type ~= "pitch" or work_items.count { parent = item, type = "scope" } == 0 then
          return nil
        end
        local function scopes(status)
          return work_items.count { parent = item, type = "scope", status = status }
        end
        return ("%d uphill · %d downhill · %d done"):format(scopes("uphill"), scopes("downhill"), scopes("done"))
      end,
    },
  },

  -- ── Workflows ──────────────────────────────────────────────────────────
  workflows = {
    -- pitches: shaping → betting → building
    pitch = h.workflow {
      initial = "idea",
      statuses = {
        { "idea", label = "Raw Idea" },
        { "shaping", label = "Shaping" },
        { "pitched", label = "Pitched" },
        { "bet", label = "Bet" },
        { "building", label = "Building" },
        { "extended", label = "Extended" },
        { "shipped", label = "Shipped" },
        { "let_go", label = "Let Go" },
        { "not_shipped", label = "Not Shipped" },
      },
      transitions = {
        -- shaping: appetite first, then the rest of the pitch
        { from = "idea", to = "shaping", requires = { "appetite" } },
        { from = "shaping", to = "idea" },
        {
          from = "shaping",
          to = "pitched",
          requires = { "problem", "appetite", "solution", "rabbit_holes", "no_gos" },
        },
        { from = "pitched", to = "shaping" },

        -- betting: on a cycle, the next one
        { from = "pitched", to = "bet", requires = { "cycle" }, guard = bet_on_next_cycle },
        { from = "bet", to = "pitched" }, -- the table changed its mind
        { from = "bet", to = "building" }, -- normally done when the cycle starts

        -- building: ship, extend (rarely), or hit the breaker
        { from = { "building", "extended" }, to = "shipped", guard = must_haves_done },
        { from = "building", to = "extended", guard = all_downhill },
        { from = { "building", "extended" }, to = "not_shipped" },

        -- "interesting, maybe some day": no commitment, no list kept
        { from = { "idea", "shaping", "pitched" }, to = "let_go" },
        -- anyone can lobby for it again, at a later table
        { from = "let_go", to = { "shaping", "pitched" } },
        -- unshipped work was shaped wrong: reshape, never re-bet as is
        { from = "not_shipped", to = "shaping" },
      },
    },

    -- scopes: the hill
    hill = h.workflow {
      initial = "uphill",
      statuses = {
        { "uphill", label = "Uphill: Figuring It Out" },
        { "downhill", label = "Downhill: Making It Happen" },
        { "done", label = "Done" },
        { "cut", label = "Cut" },
      },
      transitions = {
        { from = "uphill", to = "downhill" },
        { from = "downhill", to = "uphill" }, -- a new unknown turned up
        { from = "downhill", to = "done", guard = must_haves_done },
        { from = { "uphill", "downhill" }, to = "cut", guard = only_nice_to_haves },
      },
    },

    -- tasks: a checklist
    default = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "done", label = "Done" },
        { "cut", label = "Cut" },
      },
      transitions = {
        { from = "todo", to = "done" },
        { from = "done", to = "todo" },
        { from = "todo", to = "cut", guard = only_nice_to_haves },
      },
    },

    -- cycles and cool-downs: they move on their dates (`h.timed` below)
    --    kind       length    names                  holds
    --    cycle      6 weeks   Cycle 1, Cycle 2, …    bets (pitches)
    --    cooldown   2 weeks   Cool-Down 1, …         chores
    --  • created by hand at the betting table, never by a hook:
    --    the table bets one cycle at a time, so it opens one at a time
    --      - 6 weeks: long enough to build something whole,
    --        short enough to feel the deadline from the start
    timebox = h.workflow {
      initial = "upcoming",
      statuses = {
        { "upcoming", label = "Upcoming" },
        { "running", label = "Running" },
        { "over", label = "Over" },
      },
      transitions = {
        { from = "upcoming", to = "running" },
        { from = "running", to = "over" },
      },
    },

    -- chores: cool-down work
    --  • "many bugs don't even need to be fixed" → dropped is fine
    --  • a bug too big for cool-down is shaped and pitched instead
    chore = h.workflow {
      initial = "todo",
      statuses = {
        { "todo", label = "To Do" },
        { "doing", label = "Doing" },
        { "done", label = "Done" },
        { "dropped", label = "Dropped" },
      },
      transitions = {
        { from = "todo", to = "doing", guard = in_cooldown },
        { from = "doing", to = { "todo", "done" } },
        { from = { "todo", "doing" }, to = "dropped" },
      },
    },
  },

  -- ── Views ──────────────────────────────────────────────────────────────
  --    view            layout   shows
  --    hill            board    scopes · a column per hill status · a lane per pitch
  --    betting_table   list     pitches ready to bet on · a section per appetite
  --    ideas           list     raw ideas, newest first
  --    cool_down       board    cool-down work · a lane per person
  --    cycles          list     cycles and cool-downs, latest first
  --
  --  • no backlog view: Shape Up keeps none (see the Rules above)
  views = {
    hill = h.view {
      label = "Hill",
      layout = "board",
      new = { "scope" },
      query = { type = "scope", status = { "uphill", "downhill", "done" } },
      columns = "status",
      swimlanes = "parent",
      show = { "position", "assignee" },
    },

    -- a section per appetite: small batches, then big ones
    betting_table = h.view {
      label = "Betting Table",
      layout = "list",
      new = { "pitch" },
      query = { type = "pitch", status = "pitched" },
      sections = "appetite",
      show = { "no_gos" },
      sort = { "created_at" },
    },

    ideas = h.view {
      label = "Ideas",
      layout = "list",
      new = { "pitch" },
      query = { type = "pitch", status = "idea" },
      sort = { "-created_at" },
    },

    cool_down = h.view {
      label = "Cool-Down",
      layout = "board",
      new = { "chore" },
      query = { type = "chore" },
      columns = "status",
      swimlanes = "assignee",
    },

    cycles = h.view {
      label = "Cycles",
      layout = "list",
      new = { "cycle", "cooldown" },
      query = { type = TIMEBOXES },
      show = { "type", "status", "starts_on", "ends_on" },
      sort = { "-starts_on" },
    },
  },
  home = "hill",

  -- ── Automations ────────────────────────────────────────────────────────
  automations = {
    -- Cycles and cool-downs run on their dates
    --  • ends before starts: a cycle is over before its cool-down runs
    h.timed {
      name = "Time-Box Dates",
      types = TIMEBOXES,
      moves = {
        { field = "ends_on", after = true, from = "running", to = "over" },
        { field = "starts_on", from = "upcoming", to = "running" },
      },
    },

    -- Naming: CYCLE-2 is "Cycle 2", COOL-2 is "Cool-Down 2", unless given a title
    h.before {
      name = "Name the Time-Box",
      on = "work_item.create",
      types = TIMEBOXES,
      run = function(box)
        if box.title == "" then
          box.title = ("%s %d"):format(if box.type == "cycle" then "Cycle" else "Cool-Down", box.number)
        end
      end,
    },

    -- One cycle and one cool-down at a time
    h.before {
      name = "One at a Time",
      on = "work_item.create",
      types = TIMEBOXES,
      run = apart,
    },
    h.before {
      name = "One at a Time",
      on = "work_item.update",
      types = TIMEBOXES,
      fields = { "starts_on", "ends_on" },
      run = apart,
    },

    -- Tasks come from building
    --  • assign projects, not tasks: the team writes its own tasks
    --  • none before the bet is building: shapers don't plan tasks
    --  • the list grows as work is discovered; that's expected, not creep
    h.before {
      name = "Tasks Come from Building",
      on = "work_item.create",
      types = { "scope", "task" },
      run = function(item)
        local pitch = pitch_of(item)
        if pitch and pitch.status ~= "building" and pitch.status ~= "extended" then
          return false, "Tasks are found by building: add them once the bet is building"
        end
      end,
    },

    -- A pitch's cycle is set only by betting
    --  • only while bet, only to the next cycle
    --  • blocks joining a running cycle and quiet carry-overs
    --  • clearing it is always allowed
    h.before {
      name = "Bet Sets the Cycle",
      on = "work_item.update",
      types = { "pitch" },
      fields = { "cycle" },
      run = function(pitch)
        local cycle = pitch.fields.cycle
        if not cycle then
          return
        end
        if pitch.status ~= "bet" then
          return false, "A pitch joins a cycle only by being bet on"
        end
        return next_cycle_only(cycle)
      end,
    },

    -- Nobody assigns cool-down work
    h.before {
      name = "Nobody Assigns Cool-Down Work",
      on = "work_item.create",
      types = { "chore" },
      run = chores_self_assigned,
    },
    h.before {
      name = "Nobody Assigns Cool-Down Work",
      on = "work_item.update",
      types = { "chore" },
      fields = { "assignee" },
      run = chores_self_assigned,
    },

    -- Back to shaping → off the cycle
    --  • bet → pitched, not shipped → shaping
    --  • the history keeps which cycle it was on
    h.after {
      name = "Off the Cycle",
      on = "work_item.transition",
      types = { "pitch" },
      to = { "pitched", "shaping" },
      run = function(pitch)
        if pitch.fields.cycle then
          pitch:update { fields = { cycle = q.none } }
        end
      end,
    },

    -- Hill: the dot moved → the status follows
    --    0 ──────── 49 │ 50 ──────── 100
    --       uphill     │    downhill
    --  • unset position counts as 0: the foot of the hill
    h.after {
      name = "Hill: Dot Moves the Status",
      on = "work_item.update",
      types = { "scope" },
      fields = { "position" },
      run = function(scope)
        local position = scope.fields.position or 0
        if position >= 50 and scope.status == "uphill" then
          scope:transition("downhill", { comment = "Over the top of the hill" })
        elseif position < 50 and scope.status == "downhill" then
          scope:transition("uphill", { comment = "Back uphill: a new unknown" })
        end
      end,
    },

    -- Hill: the status moved → the dot follows
    --  • `before`: the position is set in the same change as the status
    --  • already on the right side → left where the team put it
    h.before {
      name = "Hill: Status Moves the Dot",
      on = "work_item.transition",
      types = { "scope" },
      run = function(scope, change)
        local position = scope.fields.position or 0
        if change.to == "downhill" and position < 50 then
          scope.fields.position = 50
        elseif change.to == "uphill" and position >= 50 then
          scope.fields.position = 49
        elseif change.to == "done" then
          scope.fields.position = 100
        end
      end,
    },

    -- Scope hammering, after the fact
    --    pitch: → shipped / extended
    --     └► open ~ scopes and tasks → cut
    --         └► (scope cut) its open tasks → cut
    --    scope: → done
    --     └► open ~ tasks → cut
    h.after {
      name = "Scope Hammering",
      on = "work_item.transition",
      types = { "pitch" },
      to = { "shipped", "extended" },
      run = cut_leftovers,
    },
    h.after {
      name = "Scope Hammering",
      on = "work_item.transition",
      types = { "scope" },
      to = { "done", "cut" },
      run = cut_leftovers,
    },

    -- Cycle start: the betting table's decisions take effect
    --  • this cycle's bets → building
    --  • no backlog: pitches not bet on → let go
    --    (re-pitching is how an idea comes back; important ones do)
    h.after {
      name = "Cycle Start",
      on = "work_item.transition",
      types = { "cycle" },
      to = "running",
      run = function(cycle)
        for _, pitch in ipairs(work_items.find { type = "pitch", cycle = cycle, status = "bet" }) do
          pitch:transition("building")
        end
        for _, pitch in ipairs(work_items.find { type = "pitch", status = "pitched" }) do
          pitch:transition("let_go", {
            comment = ("Not bet on for %s. No backlog: pitch it again if it still matters"):format(cycle.title),
          })
        end
      end,
    },

    -- Cycle end: the circuit breaker
    --  • still building → not shipped; no extension by default
    --  • not finishing means the shaping missed something → reshape
    --  • extended pitches were decided before this and keep going
    h.after {
      name = "Cycle End",
      on = "work_item.transition",
      types = { "cycle" },
      to = "over",
      run = function(cycle)
        for _, pitch in ipairs(work_items.find { type = "pitch", cycle = cycle, status = "building" }) do
          pitch:transition("not_shipped", {
            comment = ("Circuit breaker: not shipped in %s. Reshape before betting again"):format(cycle.title),
          })
        end
      end,
    },

    -- Cool-down end: extensions are out of time
    --  • an extension lasts one cool-down, never into the next cycle
    h.after {
      name = "Cool-Down End",
      on = "work_item.transition",
      types = { "cooldown" },
      to = "over",
      run = function(cooldown)
        for _, pitch in ipairs(work_items.find { type = "pitch", status = "extended" }) do
          pitch:transition("not_shipped", { comment = ("Extension ran out with %s"):format(cooldown.title) })
        end
      end,
    },
  },
}
