-- require("hectic.users"): looking up people, and the user values fields and
-- functions hold. Only inside hooks, guards, computed fields, commands and
-- scheduled jobs.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local User = { __metatable = "user" }
local data = setmetatable({}, { __mode = "k" })

local function newUser(attrs)
  local u = setmetatable({}, User)
  data[u] = { id = attrs.id, handle = attrs.handle, name = attrs.name }
  return u
end

User.__index = function(u, k)
  return data[u][k]
end

User.__newindex = function()
  error("users can't be changed", 2)
end

User.__eq = function(a, b)
  return data[a].id == data[b].id
end

User.__tostring = function(u)
  return tostring(data[u].handle)
end

kernel.value_type(User, "$user", function(u)
  local d = data[u]
  return { id = d.id, handle = d.handle }
end, newUser)

local users = {}

function users.get(handle)
  kernel.runtime_only("users.get")
  if type(handle) ~= "string" then
    error("users.get takes a handle: users.get(\"dvjn\")", 2)
  end
  return kernel.decode(kernel.host("users.get", handle))
end

return users
