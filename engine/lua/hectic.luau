-- require("hectic"): the declarations a config is made of. Each returns its
-- table marked with its kind and line; Go checks the contents.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local h = {}

local function declaration(kind)
  local name = "h." .. kind
  return function(t)
    kernel.load_only(name)
    if type(t) ~= "table" then
      error(("%s takes a table: %s{ ... }"):format(name, name), 2)
    end
    return kernel.declare(kind, t)
  end
end

h.project = declaration("project")
h.workflow = declaration("workflow")
h.view = declaration("view")
h.filter = declaration("filter")
h.command = declaration("command")

-- A card's lines: an entry is a name, h.text or h.chip, and a row holds several.
h.card = declaration("card")
h.row = declaration("row")
h.text = declaration("text")
h.chip = declaration("chip")
h.divider = kernel.mark("divider", table.freeze({}))

-- h.before { name = ..., on = "work_item.update", types = ..., run = fn }: the
-- keys besides name, on and run filter which changes the hook sees.
local function hook(phase)
  local name = "h." .. phase
  return function(t)
    kernel.load_only(name)
    if type(t) ~= "table" then
      error(('%s takes a table: %s { name = "...", on = "work_item.create", run = function(work item, change) ... end }'):format(name, name), 2)
    end
    local decl = table.clone(t)
    decl.phase = phase
    return kernel.declare("hook", decl)
  end
end

h.before = hook("before")
h.after = hook("after")

function h.schedule(t)
  kernel.load_only("h.schedule")
  if type(t) ~= "table" then
    error('h.schedule takes a table: h.schedule { name = "...", when = "daily 03:00", run = function() ... end }', 2)
  end
  return kernel.declare("job", table.clone(t))
end

-- h.timed: work items move through their workflow when a date of theirs comes.
-- A preset built from h.schedule, work_items.find and item:transition, so a
-- config could write the same job by hand.
--   h.timed { name = "Sprint Dates", types = { "sprint" }, moves = {
--     { field = "ends_on", after = true, from = "active", to = "done" },
--     { field = "starts_on", from = "planned", to = "active" },
--   } }
--  • a move runs on the field's day, or the day after it with `after`
--  • moves run in the order listed, every minute, and again while any
--    work item moved, so a missed day catches up
--  • a move a guard, `requires` or hook refuses is tried again next time
function h.timed(opts)
  kernel.load_only("h.timed")
  if type(opts) ~= "table" or type(opts.moves) ~= "table" or #opts.moves == 0 then
    error('h.timed takes a table with moves: h.timed { name = "...", types = { ... }, moves = { { field = ..., from = ..., to = ... } } }', 2)
  end
  for i, m in ipairs(opts.moves) do
    if type(m) ~= "table" or type(m.field) ~= "string" or m.from == nil or type(m.to) ~= "string" then
      error(("h.timed: moves[%d] needs field, from and to: { field = \"starts_on\", from = \"planned\", to = \"active\" }"):format(i), 2)
    end
  end
  local types, moves = opts.types, opts.moves
  return h.schedule { name = opts.name, description = opts.description, when = "* * * * *", run = function()
    local q = kernel.require("query")
    local work_items = kernel.require("work_items")
    local today = q.today()
    -- Rounds until nothing moves: a work item whose dates all passed while the
    -- app was down goes through every move in one run.
    for _ = 1, 10 do
      local moved = false
      for _, m in ipairs(moves) do
        local query = { status = m.from, [m.field] = if m.after then q.lt(today) else q.lte(today) }
        if types ~= nil then
          query.type = types
        end
        for _, item in ipairs(work_items.find(query)) do
          if pcall(item.transition, item, m.to) then
            moved = true
          end
        end
      end
      if not moved then
        break
      end
    end
  end }
end

local function sorted_keys(t)
  local keys = {}
  for k in pairs(t) do
    if type(k) == "string" then
      table.insert(keys, k)
    end
  end
  table.sort(keys)
  return keys
end

-- Fields bring automations with them: each field's `automations` function is
-- called with the field's name, and what it returns runs before the
-- project's own automations.
local function field_automations(fields, path, out)
  if type(fields) ~= "table" then
    return
  end
  for _, name in sorted_keys(fields) do
    local field = fields[name]
    local make = type(field) == "table" and rawget(field, "automations")
    if type(make) == "function" then
      local list = make(name)
      if type(list) ~= "table" then
        error(("config.lua: %s.%s: automations must return a list of hooks, jobs and commands"):format(path, name), 0)
      end
      for _, a in ipairs(list) do
        kernel.inherit_line(a, field)
        table.insert(out, a)
      end
    end
  end
end

function kernel.expand(project)
  local extra = {}
  field_automations(rawget(project, "fields"), "fields", extra)
  if #extra == 0 then
    return
  end
  local own = rawget(project, "automations")
  if own ~= nil and type(own) ~= "table" then
    return -- Go reports the wrong type.
  end
  for _, a in ipairs(own or {}) do
    table.insert(extra, a)
  end
  rawset(project, "automations", extra)
end

return h
