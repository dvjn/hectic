-- require("hectic.query"): values for queries beyond plain equality.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

kernel.require("time")

local q = {}

-- The moment and the day a query or function runs. Inside a running
-- function these are the actual time and date; while the config loads they
-- stand for whenever the query runs, and can be shifted with durations:
-- q.now() - time.days(14).
function q.now()
  return kernel.now()
end

function q.today()
  return kernel.today()
end

q.none = table.freeze(kernel.mark("none", {}))

local ME = table.freeze(kernel.mark("me", {}))

-- The person looking at a view. Only view queries accept it.
function q.me()
  return ME
end

local function operator(op)
  return function(v)
    if v == nil then
      error(("q.%s takes a value to compare with"):format(op), 2)
    end
    return table.freeze(kernel.mark("op", { op = op, value = v }))
  end
end

q.ne = operator("ne")
q.lt = operator("lt")
q.lte = operator("lte")
q.gt = operator("gt")
q.gte = operator("gte")

return q
