-- require("hectic.tasks"): finding, counting and creating tasks, and the task
-- values functions receive. Only inside hooks, guards, computed fields,
-- commands and scheduled jobs.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local tasks = {}

-- A task is an empty table; its attributes live here, out of reach of config
-- code. A task Go sent only as a reference ({ id, key }) loads the rest the
-- first time an attribute is read.
local Task = { __metatable = "task" }
local data = setmetatable({}, { __mode = "k" })

local methods = {}

-- A proposed task is the one a before hook gets: its writable attributes can
-- be assigned, and Go reads them back once the hook returns.
local WRITABLE = { title = true, description = true, tags = true, parent = true, fields = true }

local function newTask(attrs)
  local t = setmetatable({}, Task)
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
    local loaded = kernel.decode(kernel.host("tasks.get", d.id))
    if loaded == nil then
      error(("task %s no longer exists"):format(tostring(d.key or d.id)), 3)
    end
    for k, v in data[loaded] do
      d[k] = v
    end
  end
  return d
end

Task.__index = function(t, k)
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

Task.__newindex = function(t, k, v)
  local d = data[t]
  if not d.proposed then
    error("tasks can only be assigned to in a before hook; use task:update", 2)
  end
  if not WRITABLE[k] then
    error(("%s can't be assigned: the writable attributes are title, description, tags, parent and fields"):format(tostring(k)), 2)
  end
  if (k == "fields" or k == "tags") and type(v) ~= "table" then
    error(("%s must be a table"):format(k), 2)
  end
  d[k] = v
end

Task.__eq = function(a, b)
  return data[a].id == data[b].id
end

Task.__tostring = function(t)
  return tostring(data[t].key)
end

kernel.value_type(Task, "$task", function(t)
  local d = data[t]
  if not d.proposed then
    return { id = d.id, key = d.key }
  end
  local out = { proposed = true, id = d.id, key = d.key }
  for k in WRITABLE do
    out[k] = kernel.encode(d[k])
  end
  return out
end, newTask)

-- The proposed task a call was given, to send back once it returns.
function kernel.proposed(v)
  return getmetatable(v) == "task" and data[v].proposed == true
end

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
  if getmetatable(self) ~= "task" then
    error(("call %s with a colon: task:%s(...)"):format(name, name), 3)
  end
  kernel.runtime_only("task:" .. name)
end

function methods.transition(self, status, opts)
  writes(self, "transition")
  if type(status) ~= "string" then
    error("task:transition takes a status name", 2)
  end
  return kernel.decode(kernel.host("task.transition", data[self].id, status, kernel.encode(opts or {})))
end

function methods.update(self, attrs, opts)
  writes(self, "update")
  if type(attrs) ~= "table" then
    error("task:update takes a table: task:update { ... }", 2)
  end
  return kernel.decode(kernel.host("task.update", data[self].id, kernel.encode(attrs), kernel.encode(opts or {})))
end

function methods.children(self, query)
  if getmetatable(self) ~= "task" then
    error("call children with a colon: task:children { ... }", 2)
  end
  local q = {}
  for k, v in query or {} do
    q[k] = v
  end
  q.parent = self
  return tasks.find(q)
end

function tasks.find(query)
  kernel.runtime_only("tasks.find")
  return kernel.decode(kernel.host("tasks.find", kernel.encode(query or {})))
end

function tasks.count(query)
  kernel.runtime_only("tasks.count")
  return kernel.host("tasks.count", kernel.encode(query or {}))
end

function tasks.create(attrs)
  kernel.runtime_only("tasks.create")
  if type(attrs) ~= "table" then
    error("tasks.create takes a table: tasks.create { ... }", 2)
  end
  return kernel.decode(kernel.host("tasks.create", kernel.encode(attrs)))
end

return tasks
