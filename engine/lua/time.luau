-- require("hectic.time"): durations, and the time, date and duration values
-- they do arithmetic with. The clock itself is q.now() and q.today().
--
-- A time is seconds since the Unix epoch, a date is days since it, and a
-- duration is seconds. All three are immutable values with arithmetic and
-- comparison. A relative value is q.now() or q.today() made while the config
-- loads: "when the query runs", shifted by durations.

-- The kernel from prelude.luau: helpers shared by modules, hidden from config code.
local kernel = ...

local DAY = 86400

local Time = { __metatable = "time" }
local Date = { __metatable = "date" }
local Duration = { __metatable = "duration" }
local Relative = { __metatable = "relative" }

local timeMethods, dateMethods, durationMethods = {}, {}, {}

local function readonly()
  error("times, dates and durations cannot be changed", 2)
end

-- Values are empty tables; their numbers live here, out of reach of
-- config code, so a value can't be changed after it is made.
local store = setmetatable({}, { __mode = "k" })

local function new(mt, n)
  local v = setmetatable({}, mt)
  store[v] = n
  return v
end

local function newTime(s)
  return new(Time, s)
end

local function newDate(d)
  return new(Date, d)
end

local function newDuration(s)
  return new(Duration, s)
end

local function newRelative(base, offset)
  return new(Relative, { base = base, offset = offset })
end

local function kindOf(v)
  local mt = type(v) == "table" and getmetatable(v)
  if mt == "time" or mt == "date" or mt == "duration" or mt == "relative" then
    return mt
  end
  return type(v)
end

-- Howard Hinnant's days_from_civil and civil_from_days.
local function daysFromCivil(y, m, d)
  y = if m <= 2 then y - 1 else y
  local era = (if y >= 0 then y else y - 399) // 400
  local yoe = y - era * 400
  local doy = (153 * (if m > 2 then m - 3 else m + 9) + 2) // 5 + d - 1
  local doe = yoe * 365 + yoe // 4 - yoe // 100 + doy
  return era * 146097 + doe - 719468
end

local function civilFromDays(z)
  z += 719468
  local era = (if z >= 0 then z else z - 146096) // 146097
  local doe = z - era * 146097
  local yoe = (doe - doe // 1460 + doe // 36524 - doe // 146096) // 365
  local y = yoe + era * 400
  local doy = doe - (365 * yoe + yoe // 4 - yoe // 100)
  local mp = (5 * doy + 2) // 153
  local d = doy - (153 * mp + 2) // 5 + 1
  local m = if mp < 10 then mp + 3 else mp - 9
  return (if m <= 2 then y + 1 else y), m, d
end

local function parseDate(s)
  local y, m, d = string.match(s, "^(%d%d%d%d)%-(%d%d)%-(%d%d)$")
  if not y then
    return nil
  end
  y, m, d = tonumber(y), tonumber(m), tonumber(d)
  local days = daysFromCivil(y, m, d)
  local y2, m2, d2 = civilFromDays(days)
  if y2 ~= y or m2 ~= m or d2 ~= d then
    return nil
  end
  return days
end

local function dateString(days)
  local y, m, d = civilFromDays(days)
  return ("%04d-%02d-%02d"):format(y, m, d)
end

local function timeString(s)
  local days = s // DAY
  local rest = s - days * DAY
  local hh = rest // 3600
  local mm = (rest % 3600) // 60
  local ss = rest % 60
  local whole = math.floor(ss)
  local frac = ss - whole
  local base = ("%sT%02d:%02d:%02d"):format(dateString(days), hh, mm, whole)
  if frac > 0 then
    base ..= (("%.3f"):format(frac)):sub(2)
  end
  return base .. "Z"
end

local function truncate(x)
  return if x < 0 then math.ceil(x) else math.floor(x)
end

local function durationString(s)
  if s == 0 then
    return "0s"
  end
  local sign = if s < 0 then "-" else ""
  s = math.abs(s)
  local parts = {}
  for _, unit in { { "d", DAY }, { "h", 3600 }, { "m", 60 } } do
    local n = s // unit[2]
    if n > 0 then
      table.insert(parts, ("%d%s"):format(n, unit[1]))
      s -= n * unit[2]
    end
  end
  if s > 0 then
    table.insert(parts, (if s == math.floor(s) then ("%ds") else ("%gs")):format(s))
  end
  return sign .. table.concat(parts, " ")
end

local function mismatch(op, a, b)
  error(("cannot %s a %s and a %s"):format(op, kindOf(a), kindOf(b)), 3)
end

Time.__index = timeMethods
Time.__newindex = readonly
Time.__tostring = function(t)
  return timeString(store[t])
end
Time.__add = function(a, b)
  if kindOf(a) == "duration" then
    a, b = b, a
  end
  if kindOf(a) == "time" and kindOf(b) == "duration" then
    return newTime(store[a] + store[b])
  end
  mismatch("add", a, b)
end
Time.__sub = function(a, b)
  if kindOf(a) == "time" and kindOf(b) == "duration" then
    return newTime(store[a] - store[b])
  elseif kindOf(a) == "time" and kindOf(b) == "time" then
    return newDuration(store[a] - store[b])
  end
  mismatch("subtract", a, b)
end
Time.__eq = function(a, b)
  return store[a] == store[b]
end
Time.__lt = function(a, b)
  return store[a] < store[b]
end
Time.__le = function(a, b)
  return store[a] <= store[b]
end

-- The date this time falls on, in UTC.
function timeMethods:date()
  return newDate(store[self] // DAY)
end

Date.__index = function(d, key)
  if key == "year" or key == "month" or key == "day" then
    local y, m, day = civilFromDays(store[d])
    return if key == "year" then y elseif key == "month" then m else day
  end
  return dateMethods[key]
end
Date.__newindex = readonly
Date.__tostring = function(d)
  return dateString(store[d])
end
Date.__add = function(a, b)
  if kindOf(a) == "duration" then
    a, b = b, a
  end
  if kindOf(a) == "date" and kindOf(b) == "duration" then
    return newDate(store[a] + truncate(store[b] / DAY))
  end
  mismatch("add", a, b)
end
Date.__sub = function(a, b)
  if kindOf(a) == "date" and kindOf(b) == "duration" then
    return newDate(store[a] - truncate(store[b] / DAY))
  elseif kindOf(a) == "date" and kindOf(b) == "date" then
    return newDuration((store[a] - store[b]) * DAY)
  end
  mismatch("subtract", a, b)
end
Date.__eq = function(a, b)
  return store[a] == store[b]
end
Date.__lt = function(a, b)
  return store[a] < store[b]
end
Date.__le = function(a, b)
  return store[a] <= store[b]
end

local WEEKDAYS = { "thursday", "friday", "saturday", "sunday", "monday", "tuesday", "wednesday" }

function dateMethods:weekday()
  return WEEKDAYS[store[self] % 7 + 1]
end

Duration.__index = durationMethods
Duration.__newindex = readonly
Duration.__tostring = function(d)
  return durationString(store[d])
end
Duration.__add = function(a, b)
  if kindOf(a) == "duration" and kindOf(b) == "duration" then
    return newDuration(store[a] + store[b])
  end
  if kindOf(b) == "relative" then
    return Relative.__add(b, a)
  end
  -- date + duration and time + duration land here when the duration is on the left.
  if kindOf(b) == "date" then
    return Date.__add(b, a)
  elseif kindOf(b) == "time" then
    return Time.__add(b, a)
  end
  mismatch("add", a, b)
end
Duration.__sub = function(a, b)
  if kindOf(a) == "duration" and kindOf(b) == "duration" then
    return newDuration(store[a] - store[b])
  end
  mismatch("subtract", a, b)
end
Duration.__mul = function(a, b)
  if kindOf(a) == "number" then
    a, b = b, a
  end
  if kindOf(a) == "duration" and kindOf(b) == "number" then
    return newDuration(store[a] * b)
  end
  mismatch("multiply", a, b)
end
Duration.__div = function(a, b)
  if kindOf(a) == "duration" and kindOf(b) == "number" then
    return newDuration(store[a] / b)
  elseif kindOf(a) == "duration" and kindOf(b) == "duration" then
    return store[a] / store[b]
  end
  mismatch("divide", a, b)
end
Duration.__unm = function(a)
  return newDuration(-store[a])
end
Duration.__eq = function(a, b)
  return store[a] == store[b]
end
Duration.__lt = function(a, b)
  return store[a] < store[b]
end
Duration.__le = function(a, b)
  return store[a] <= store[b]
end

function durationMethods:hours()
  return truncate(store[self] / 3600)
end

function durationMethods:days()
  return truncate(store[self] / DAY)
end

function durationMethods:weeks()
  return truncate(store[self] / (7 * DAY))
end

local function relativeName(r)
  local v = store[r]
  local name = "q." .. v.base .. "()"
  if v.offset > 0 then
    return name .. " + " .. durationString(v.offset)
  elseif v.offset < 0 then
    return name .. " - " .. durationString(-v.offset)
  end
  return name
end

local function onlyShifted(r)
  error(("%s made while the config loads stands for when a query runs: it can only be shifted with durations and used in queries"):format(relativeName(r)), 3)
end

Relative.__index = function(r)
  onlyShifted(r)
end
Relative.__newindex = readonly
Relative.__tostring = relativeName
Relative.__add = function(a, b)
  if kindOf(a) == "duration" then
    a, b = b, a
  end
  if kindOf(b) ~= "duration" then
    onlyShifted(a)
  end
  local v = store[a]
  return newRelative(v.base, v.offset + store[b])
end
Relative.__sub = function(a, b)
  if kindOf(a) ~= "relative" or kindOf(b) ~= "duration" then
    onlyShifted(if kindOf(a) == "relative" then a else b)
  end
  local v = store[a]
  return newRelative(v.base, v.offset - store[b])
end
for _, op in { "__mul", "__div", "__unm", "__lt", "__le", "__concat", "__len", "__call" } do
  Relative[op] = function(a, b)
    onlyShifted(if kindOf(a) == "relative" then a else b)
  end
end

kernel.value_type(Time, "$time", function(t)
  return store[t]
end, newTime)
kernel.value_type(Date, "$date", function(d)
  return dateString(store[d])
end, function(s)
  local days = parseDate(s)
  if not days then
    error("invalid date " .. tostring(s), 0)
  end
  return newDate(days)
end)
kernel.value_type(Duration, "$duration", function(d)
  return store[d]
end, newDuration)
kernel.value_type(Relative, "$relative", function(r)
  local v = store[r]
  return { base = v.base, offset = v.offset }
end, function(v)
  return newRelative(v.base, v.offset)
end)

-- The clock, for q.now() and q.today(): the actual moment while a function
-- runs, and a relative value while the config loads.
function kernel.now()
  if kernel.running() then
    return newTime(kernel.host("now"))
  end
  return newRelative("now", 0)
end

function kernel.today()
  if kernel.running() then
    return newDate(assert(parseDate(kernel.host("today")), "host gave an invalid date"))
  end
  return newRelative("today", 0)
end

local time = {}

local function amount(name, n)
  if type(n) ~= "number" or n ~= n or n == math.huge or n == -math.huge then
    error(("time.%s takes a number, got %s"):format(name, kindOf(n)), 3)
  end
  return n
end

function time.hours(n)
  return newDuration(amount("hours", n) * 3600)
end

function time.days(n)
  return newDuration(amount("days", n) * DAY)
end

function time.weeks(n)
  return newDuration(amount("weeks", n) * 7 * DAY)
end

return time
