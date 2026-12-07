-- require("hectic.fields"): field kinds and presets.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local h = kernel.require("hectic")
local q = kernel.require("query")
local work_items = kernel.require("work_items")

local f = {}

local KINDS = { "text", "number", "select", "date", "list", "user", "work_item", "computed" }

for _, kind in KINDS do
  local name = "f." .. kind
  f[kind] = function(t)
    kernel.load_only(name)
    if type(t) ~= "table" then
      error(("%s takes a table: %s{ ... }"):format(name, name), 2)
    end
    return kernel.declare("field." .. kind, t)
  end
end

local function field_options(name, opts, own, label)
  if opts == nil then
    opts = {}
  end
  if type(opts) ~= "table" then
    error(("f.%s takes a table: f.%s { ... }"):format(name, name), 3)
  end
  local out = {}
  for k, v in pairs(opts) do
    if not own[k] then
      out[k] = v
    end
  end
  if out.label == nil then
    out.label = label
  end
  return out
end

-- Runs the preset's automations after any the caller passed in.
local function with_automations(field, make)
  local theirs = field.automations
  field.automations = function(name)
    local list = {}
    if type(theirs) == "function" then
      for _, a in ipairs(theirs(name) or {}) do
        table.insert(list, a)
      end
    end
    for _, a in ipairs(make(name)) do
      table.insert(list, a)
    end
    return list
  end
end

local function contains(list, v)
  for _, x in ipairs(list) do
    if x == v then
      return true
    end
  end
  return false
end

function f.assignee(opts)
  kernel.load_only("f.assignee")
  local field = field_options("assignee", opts, { assign_on = true }, "Assignee")
  local assign_on = opts and opts.assign_on
  if assign_on ~= nil then
    with_automations(field, function(name)
      return {
        h.before {
          name = ("Fill %s"):format(field.label),
          on = "work_item.transition",
          to = assign_on,
          run = function(item, change)
            if item.fields[name] == nil and change.actor ~= nil then
              item.fields[name] = if field.multiple then { change.actor } else change.actor
            end
          end,
        },
      }
    end)
  end
  return kernel.declare("field.user", field)
end

function f.due(opts)
  kernel.load_only("f.due")
  local field = field_options("due", opts, { overdue_tag = true, done = true }, "Due")
  local tag = opts and opts.overdue_tag
  local done = (opts and opts.done) or {}
  if tag ~= nil then
    with_automations(field, function(name)
      return {
        h.schedule {
          name = ("Tag Past %s"):format(field.label),
          when = "daily 00:00",
          run = function()
            local today = q.today()
            for _, item in ipairs(work_items.find({ [name] = q.lt(today) })) do
              if not contains(done, item.status) and not contains(item.tags, tag) then
                local tags = table.clone(item.tags)
                table.insert(tags, tag)
                item:update({ tags = tags })
              end
            end
            for _, item in ipairs(work_items.find({ tags = tag })) do
              local due = item.fields[name]
              if contains(done, item.status) or due == nil or due >= today then
                local tags = {}
                for _, t in ipairs(item.tags) do
                  if t ~= tag then
                    table.insert(tags, t)
                  end
                end
                item:update({ tags = tags })
              end
            end
          end,
        },
      }
    end)
  end
  return kernel.declare("field.date", field)
end

function f.estimate(opts)
  kernel.load_only("f.estimate")
  local field = field_options("estimate", opts, { scale = true }, "Estimate")
  local scale = opts and opts.scale
  if field.min == nil then
    field.min = 0
  end
  if scale ~= nil then
    local shown = {}
    for _, n in ipairs(scale) do
      table.insert(shown, tostring(n))
    end
    local message = "Estimate must be one of " .. table.concat(shown, ", ")
    with_automations(field, function(name)
      local function check(item)
        local v = item.fields[name]
        if v ~= nil and not contains(scale, v) then
          return false, message
        end
      end
      return {
        h.before { name = ("Check %s"):format(field.label), on = "work_item.create", run = check },
        h.before { name = ("Check %s"):format(field.label), on = "work_item.update", fields = { name }, run = check },
      }
    end)
  end
  return kernel.declare("field.number", field)
end

return f
