-- require("hectic.work_items"): finding, counting and creating work items, and the work item
-- values functions receive. Only inside hooks, guards, computed fields,
-- commands and scheduled jobs.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local work_items = {}

-- A work item is an empty table; its attributes live here, out of reach of config
-- code. A work item Go sent only as a reference ({ id, key }) loads the rest the
-- first time an attribute is read.
local WorkItem = { __metatable = "work_item" }
local data = setmetatable({}, { __mode = "k" })

local methods = {}

-- A proposed work item is the one a before hook gets: its writable attributes can
-- be assigned, and Go reads them back once the hook returns.
local WRITABLE = { title = true, description = true, tags = true, parent = true, fields = true }

local function newWorkItem(attrs)
  local t = setmetatable({}, WorkItem)
  local d = {}
  for k, v in attrs do
    d[k] = kernel.decode(v)
  end
  if not d.proposed then
    if type(d.fields) == "table" then
      table.freeze(d.fields)
    end
    if type(d.tags) == "table" then
      table.freeze(d.tags)
    end
  end
  data[t] = d
  return t
end

local function full(t)
  local d = data[t]
  if not d.full then
    local loaded = kernel.decode(kernel.host("work_items.get", d.id))
    if loaded == nil then
      error(("work item %s no longer exists"):format(tostring(d.key or d.id)), 3)
    end
    for k, v in data[loaded] do
      d[k] = v
    end
  end
  return d
end

WorkItem.__index = function(t, k)
  local m = methods[k]
  if m then
    return m
  end
  local d = data[t]
  if k == "id" or k == "key" or d[k] ~= nil then
    return d[k]
  end
  return full(t)[k]
end

WorkItem.__newindex = function(t, k, v)
  local d = data[t]
  if not d.proposed then
    error("work items can only be assigned to in a before hook; use item:update", 2)
  end
  if not WRITABLE[k] then
    error(("%s can't be assigned: the writable attributes are title, description, tags, parent and fields"):format(tostring(k)), 2)
  end
  if (k == "fields" or k == "tags") and type(v) ~= "table" then
    error(("%s must be a table"):format(k), 2)
  end
  d[k] = v
end

WorkItem.__eq = function(a, b)
  return data[a].id == data[b].id
end

WorkItem.__tostring = function(t)
  return tostring(data[t].key)
end

kernel.value_type(WorkItem, "$work_item", function(t)
  local d = data[t]
  if not d.proposed then
    return { id = d.id, key = d.key }
  end
  local out = { proposed = true, id = d.id, key = d.key }
  for k in WRITABLE do
    out[k] = kernel.encode(d[k])
  end
  return out
end, newWorkItem)

kernel.add_proposed(function(v)
  return getmetatable(v) == "work_item" and data[v].proposed == true
end)

-- The change hooks and guards receive: plain data, read-only.
local function freeze(v)
  if type(v) == "table" and getmetatable(v) == nil and not table.isfrozen(v) then
    for _, x in v do
      freeze(x)
    end
    table.freeze(v)
  end
  return v
end

kernel.value_type({ __metatable = "change" }, "$change", function()
  error("a change can't be passed back", 2)
end, function(inner)
  return freeze(kernel.decode(inner))
end)

local function writes(self, name)
  if getmetatable(self) ~= "work_item" then
    error(("call %s with a colon: work item:%s(...)"):format(name, name), 3)
  end
  kernel.runtime_only("item:" .. name)
end

function methods.transition(self, status, opts)
  writes(self, "transition")
  if type(status) ~= "string" then
    error("item:transition takes a status name", 2)
  end
  return kernel.decode(kernel.host("work_item.transition", data[self].id, status, kernel.encode(opts or {})))
end

function methods.update(self, attrs, opts)
  writes(self, "update")
  if type(attrs) ~= "table" then
    error("item:update takes a table: item:update { ... }", 2)
  end
  return kernel.decode(kernel.host("work_item.update", data[self].id, kernel.encode(attrs), kernel.encode(opts or {})))
end

function methods.children(self, query)
  if getmetatable(self) ~= "work_item" then
    error("call children with a colon: item:children { ... }", 2)
  end
  local q = {}
  for k, v in query or {} do
    q[k] = v
  end
  q.parent = self
  return work_items.find(q)
end

-- The work items this one is linked to by a link of the config's: the ones it
-- blocks, or with { inverse = true } the ones that block it.
function methods.links(self, name, opts)
  if getmetatable(self) ~= "work_item" then
    error('call links with a colon: item:links("related")', 2)
  end
  kernel.runtime_only("item:links")
  if type(name) ~= "string" then
    error('item:links takes the name of a link: item:links("related")', 2)
  end
  if opts ~= nil and type(opts) ~= "table" then
    error("item:links takes its options as a table: { inverse = true }", 2)
  end
  for k in opts or {} do
    if k ~= "inverse" then
      error(("item:links has no option %q: it takes inverse"):format(tostring(k)), 2)
    end
  end
  return kernel.decode(kernel.host("work_item.links", data[self].id, name, opts ~= nil and opts.inverse == true))
end

function work_items.find(query, opts)
  kernel.runtime_only("work_items.find")
  return kernel.decode(kernel.host("work_items.find", kernel.encode(query or {}), kernel.encode(opts)))
end

function work_items.count(query)
  kernel.runtime_only("work_items.count")
  return kernel.host("work_items.count", kernel.encode(query or {}))
end

function work_items.create(attrs)
  kernel.runtime_only("work_items.create")
  if type(attrs) ~= "table" then
    error("work_items.create takes a table: work_items.create { ... }", 2)
  end
  return kernel.decode(kernel.host("work_items.create", kernel.encode(attrs)))
end

return work_items
