-- Sets up every run: the sandboxed environment config.lua runs in, the
-- modules it can require, and the entry points Go calls.
--
-- Called as prelude(natives, chunks) by package luau. natives.call reaches
-- Go; natives.script_line gives the config.lua line that led to the current
-- call. chunks holds the other modules, compiled and not yet run.

local natives, chunks = ...

-- Shared by the modules; never visible to config code.
local kernel = {}

local phase = "load"
local kinds = setmetatable({}, { __mode = "k" })
local lines = setmetatable({}, { __mode = "k" })
local encoders = {}
local decoders = {}

local RUNTIME_ONLY = "is only available inside hooks, guards, computed fields, commands and scheduled jobs"

-- Marks t as a declaration of the given kind, made at the config line that
-- led here.
function kernel.declare(kind, t)
  kinds[t] = kind
  lines[t] = natives.script_line()
  return t
end

function kernel.mark(kind, t)
  kinds[t] = kind
  return t
end

-- Gives a declaration made outside config code, such as a hook a preset adds,
-- the line of the declaration it came from.
function kernel.inherit_line(v, from)
  if type(v) == "table" and lines[v] == nil then
    lines[v] = lines[from]
  end
end

function kernel.running()
  return phase == "run"
end

-- Errors at the caller of the caller: the config line that used `name`.
function kernel.load_only(name)
  if phase ~= "load" then
    error(name .. " is only available while the config loads", 3)
  end
end

function kernel.runtime_only(name)
  if phase ~= "run" then
    error(name .. " " .. RUNTIME_ONLY, 3)
  end
end

function kernel.host(name, ...)
  local ok, v = natives.call(name, ...)
  if not ok then
    error(v, 3)
  end
  return v
end

-- Proposed values are the work item a before hook edits; each module
-- that has them says how to tell.
local proposers = {}

function kernel.add_proposed(is)
  table.insert(proposers, is)
end

function kernel.proposed(v)
  for _, is in proposers do
    if is(v) then
      return true
    end
  end
  return false
end

-- A metatable whose values cross to Go as { [tag] = encode(value) } and come
-- back through decode. The metatable must be locked with a __metatable name,
-- which is what getmetatable reports for its values.
function kernel.value_type(mt, tag, encode, decode)
  encoders[mt.__metatable] = function(v)
    return { [tag] = encode(v) }
  end
  decoders[tag] = decode
end

-- Paths are built only when an error needs one: each step is a node
-- pointing at the one above.
local function render(path)
  local keys = {}
  while path do
    table.insert(keys, 1, path.key)
    path = path.up
  end
  local parts = {}
  for i, k in keys do
    if type(k) == "number" then
      parts[i] = ("[%d]"):format(k)
    else
      parts[i] = if i > 1 then "." .. k else k
    end
  end
  return table.concat(parts)
end

local function fail(path, line, message)
  error({ path = path, line = line, message = message })
end

local function before(a, b)
  if type(a) == type(b) then
    return a < b
  end
  return type(a) == "number"
end

-- Plain data for Go. Functions become { ["$fn"] = path } when fns is given,
-- and are an error otherwise; fns maps each path to its function. With emit
-- false, only fills fns and builds nothing.
local function encode(v, path, line, fns, seen, emit)
  local t = type(v)
  if t == "nil" or t == "boolean" or t == "string" then
    return v
  elseif t == "number" then
    if v ~= v or v == math.huge or v == -math.huge then
      fail(path, line, "is not a finite number")
    end
    return v
  elseif t == "function" then
    if not fns then
      fail(path, line, "cannot hold a function here")
    end
    local p = render(path)
    fns[p] = v
    return if emit then { ["$fn"] = p } else nil
  elseif t ~= "table" then
    fail(path, line, "cannot hold a " .. t)
  end

  local enc = encoders[getmetatable(v)]
  if enc then
    return if emit then enc(v) else nil
  end
  if seen[v] then
    fail(path, line, "contains itself")
  end
  seen[v] = true

  local kind = kinds[v]
  line = lines[v] or line
  local n = #v
  local keys = {}
  local count = 0
  local sequence = kind == nil
  for k in pairs(v) do
    count += 1
    local kt = type(k)
    if kt == "number" then
      if k ~= math.floor(k) then
        fail(path, line, "has a non-integer key " .. tostring(k))
      end
    elseif kt == "string" then
      if string.sub(k, 1, 1) == "$" then
        fail(path, line, "has a reserved key " .. k)
      end
      sequence = false
    else
      fail(path, line, "has a " .. kt .. " key")
    end
    table.insert(keys, k)
  end
  if count ~= n then
    sequence = false
  end
  if count > n then
    table.sort(keys, before)
  else
    -- Only 1..n: already in order once sorted numerically.
    table.sort(keys)
  end

  local out = if emit then {} else nil
  for _, k in keys do
    local x = encode(v[k], { up = path, key = k }, line, fns, seen, emit)
    if emit then
      out[if sequence or type(k) ~= "number" then k else tostring(k)] = x
    end
  end
  if emit and kind then
    out["$kind"] = kind
    out["$line"] = lines[v]
  end
  seen[v] = nil
  return out
end

local function encode_value(v, fns, emit)
  local ok, res = pcall(encode, v, nil, nil, fns, {}, emit ~= false)
  if ok then
    return res
  end
  if type(res) == "table" then
    local where = if res.line then ("config.lua:%d: "):format(res.line) else "config.lua: "
    local rendered = render(res.path)
    local path = if rendered ~= "" then rendered .. ": " else ""
    error(where .. path .. res.message, 0)
  end
  error(res, 0)
end

local function decode(v)
  if type(v) ~= "table" then
    return v
  end
  for tag, dec in pairs(decoders) do
    local inner = v[tag]
    if inner ~= nil then
      return dec(inner)
    end
  end
  local out = {}
  for k, x in pairs(v) do
    out[k] = decode(x)
  end
  return out
end

-- A nil argument crosses as { ["$nil"] = true }, so later arguments survive.
decoders["$nil"] = function()
  return nil
end

kernel.encode = function(v)
  return encode_value(v, nil)
end
kernel.decode = decode

local public = {
  ["hectic"] = "hectic",
  ["hectic.fields"] = "fields",
  ["hectic.query"] = "query",
  ["hectic.time"] = "time",
  ["hectic.work_items"] = "work_items",
  ["hectic.users"] = "users",
}

local loaded = {}

local function load(chunk)
  local m = loaded[chunk]
  if m == nil then
    m = chunks[chunk](kernel)
    table.freeze(m)
    loaded[chunk] = m
  end
  return m
end

kernel.require = load

-- Loaded up front, so a VM booted ahead of need has them ready.
for _, chunk in public do
  load(chunk)
end

local function require(name)
  local chunk = public[name]
  if type(name) ~= "string" or chunk == nil then
    error(("module %s not found: the available modules are hectic, hectic.fields, hectic.query, hectic.time, hectic.work_items and hectic.users"):format(tostring(name)), 2)
  end
  return load(chunk)
end

-- Without random, a config builds the same project on every VM, so
-- functions are numbered the same everywhere.
local config_math = table.clone(math)
config_math.random = nil
config_math.randomseed = nil

for _, lib in { string, table, math, config_math, utf8 } do
  table.freeze(lib)
end

-- Config code sees `env`: an empty table that reads through to `globals`.
-- What the config sets while loading becomes part of globals; what a
-- function sets lands in env and is cleared before the next call, so
-- globals never carry state from one call to another.
local globals = {
  assert = assert,
  error = error,
  getmetatable = getmetatable,
  ipairs = ipairs,
  next = next,
  pairs = pairs,
  pcall = pcall,
  rawequal = rawequal,
  rawget = rawget,
  rawlen = rawlen,
  rawset = rawset,
  select = select,
  setmetatable = setmetatable,
  tonumber = tonumber,
  tostring = tostring,
  type = type,
  unpack = unpack,
  xpcall = xpcall,
  math = config_math,
  string = string,
  table = table,
  utf8 = utf8,
  require = require,
}

local env = setmetatable({}, { __index = globals })

-- Runs the config, adds the automations fields bring with them, and returns
-- the project and the functions in it by their path in the project, which
-- every VM booting the same config finds the same.
local function boot(config, emit)
  phase = "load"
  local project = config()
  if kinds[project] ~= "project" then
    error("config.lua: the config must return h.project{...}, got " .. (kinds[project] or type(project)), 0)
  end
  load("hectic")
  kernel.expand(project)
  -- Globals the config set while loading are part of what every call sees.
  for k, v in pairs(env) do
    globals[k] = v
  end
  table.clear(env)
  table.freeze(globals)
  local fns = {}
  local wire = encode_value(project, fns, emit)
  return wire, fns
end

local NIL = table.freeze({ ["$nil"] = true })

local entries = {}

function entries.load(config)
  return (boot(config, true))
end

-- Calls the function at `path` with the given arguments. Returns every result, with
-- nil as { ["$nil"] = true }.
local function invoke(fns, path, ...)
  local fn = fns[path]
  if fn == nil then
    error(("no function at %s in the config"):format(tostring(path)), 0)
  end
  phase = "run"
  table.clear(env)
  local args = table.pack(...)
  for i = 1, args.n do
    args[i] = decode(args[i])
  end
  local res = table.pack(fn(table.unpack(args, 1, args.n)))
  local out = {}
  for i = 1, res.n do
    local v = res[i]
    out[i] = if v == nil then NIL else encode_value(v, nil)
  end
  -- A before hook's edits go back after its results.
  if args.n > 0 and kernel.proposed(args[1]) then
    table.insert(out, encode_value(args[1], nil))
  end
  return out
end

function entries.call(config, path, ...)
  local _, fns = boot(config, false)
  return invoke(fns, path, ...)
end

-- Boots the config once and returns a function that calls its functions by
-- path, for a VM that is kept between calls.
function entries.serve(config)
  local _, fns = boot(config, false)
  return function(path, ...)
    return invoke(fns, path, ...)
  end
end

return {
  env = env,
  main = function(config, entry, ...)
    local fn = entries[entry]
    if fn == nil then
      error("unknown entry " .. tostring(entry), 0)
    end
    return fn(config, ...)
  end,
}
