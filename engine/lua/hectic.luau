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
h.cycle_kind = declaration("cycle_kind")
h.view = declaration("view")
h.command = declaration("command")

local function hook(phase)
  local name = "h." .. phase
  return function(event, filter, fn)
    kernel.load_only(name)
    if fn == nil and type(filter) == "function" then
      filter, fn = nil, filter
    end
    if type(event) ~= "string" then
      error(("%s takes an event name first: %s(\"task.create\", function(task, change) ... end)"):format(name, name), 2)
    end
    if filter ~= nil and type(filter) ~= "table" then
      error(name .. " takes a filter table or nothing before the function", 2)
    end
    if type(fn) ~= "function" then
      error(name .. " takes a function last", 2)
    end
    return kernel.declare("hook", { phase = phase, event = event, filter = filter, fn = fn })
  end
end

h.before = hook("before")
h.after = hook("after")

function h.schedule(when, fn)
  kernel.load_only("h.schedule")
  if type(when) ~= "string" then
    error('h.schedule takes when it runs first: h.schedule("daily 03:00", function() ... end)', 2)
  end
  if type(fn) ~= "function" then
    error("h.schedule takes a function last", 2)
  end
  return kernel.declare("job", { when = when, fn = fn })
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
  local cycles = rawget(project, "cycles")
  if type(cycles) == "table" then
    for _, kind in sorted_keys(cycles) do
      local decl = cycles[kind]
      if type(decl) == "table" then
        field_automations(rawget(decl, "fields"), "cycles." .. kind .. ".fields", extra)
      end
    end
  end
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
