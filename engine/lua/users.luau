-- require("hectic.users"): looking up people. Only inside hooks, guards,
-- computed fields, commands and scheduled jobs.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local users = {}

function users.get(handle)
  kernel.runtime_only("users.get")
  if type(handle) ~= "string" then
    error("users.get takes a handle: users.get(\"dvjn\")", 2)
  end
  return kernel.decode(kernel.host("users.get", handle))
end

return users
