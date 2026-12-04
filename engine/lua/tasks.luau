-- require("hectic.tasks"): finding, counting and creating tasks. Only inside
-- hooks, guards, computed fields, commands and scheduled jobs.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local tasks = {}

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
