-- require("hectic.cycles"): finding, counting and creating cycles. Only inside
-- hooks, guards, computed fields, commands and scheduled jobs.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local cycles = {}

function cycles.find(query)
  kernel.runtime_only("cycles.find")
  return kernel.decode(kernel.host("cycles.find", kernel.encode(query or {})))
end

function cycles.count(query)
  kernel.runtime_only("cycles.count")
  return kernel.host("cycles.count", kernel.encode(query or {}))
end

function cycles.create(attrs)
  kernel.runtime_only("cycles.create")
  if type(attrs) ~= "table" then
    error("cycles.create takes a table: cycles.create { ... }", 2)
  end
  return kernel.decode(kernel.host("cycles.create", kernel.encode(attrs)))
end

return cycles
