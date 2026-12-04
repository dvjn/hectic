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

local function newTask(attrs)
  local t = setmetatable({}, Task)
  local d = {}
  for k, v in attrs do
    d[k] = kernel.decode(v)
  end
  if type(d.fields) == "table" then
    table.freeze(d.fields)
  end
  if type(d.tags) == "table" then
    table.freeze(d.tags)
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

Task.__newindex = function()
  error("tasks can't be changed here", 2)
end

Task.__eq = function(a, b)
  return data[a].id == data[b].id
end

Task.__tostring = function(t)
  return tostring(data[t].key)
end

kernel.value_type(Task, "$task", function(t)
  local d = data[t]
  return { id = d.id, key = d.key }
end, newTask)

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
