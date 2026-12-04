//! Runs Luau in a fresh, limited VM per request, behind a small C ABI.
//!
//! A run loads a prelude, which builds the environment a script runs in, and
//! then calls the prelude's `main` with the script and the arguments. Plain
//! data crosses as MessagePack; Lua reaches the host through one native,
//! `call`, which the host dispatches by name.
//!
//! A VM can also be kept: lr_open boots it like lr_run, but main must return
//! a function, which each lr_call then calls with new arguments, a new host
//! and a new time limit. lr_boot stops before the script, leaving a blank VM
//! that lr_start later gives its script.

use mlua::chunk::{ChunkMode, Compiler};
use mlua::serde::SerializeOptions;
use mlua::{Function, Lua, LuaOptions, LuaSerdeExt, StdLib, Table, Value, Variadic, VmState};
use serde_transcode::Transcoder;
use std::os::raw::{c_int, c_void};
use std::sync::{Arc, Mutex};
use std::sync::atomic::{AtomicBool, AtomicU64, AtomicUsize, Ordering};
use std::time::{Duration, Instant};

#[repr(C)]
pub struct Bytes {
    ptr: *const u8,
    len: usize,
}

#[repr(C)]
pub struct Buf {
    ptr: *mut u8,
    len: usize,
}

#[repr(C)]
pub struct RunRequest {
    prelude_name: Bytes,
    prelude: Bytes,
    names: *const Bytes,
    code: *const Bytes,
    modules: usize,
    script_name: Bytes,
    script: Bytes,
    args: Bytes,
    libs: u32,
    handle: usize,
    memory: usize,
    millis: u64,
}

// Standard libraries a run may load, as the host names them. The base library
// is always loaded; io, os and debug are never available.
const LIB_TABLE: u32 = 1 << 0;
const LIB_STRING: u32 = 1 << 1;
const LIB_MATH: u32 = 1 << 2;
const LIB_UTF8: u32 = 1 << 3;
const LIB_BIT32: u32 = 1 << 4;
const LIB_COROUTINE: u32 = 1 << 5;
const LIB_BUFFER: u32 = 1 << 6;
const LIB_VECTOR: u32 = 1 << 7;

fn std_libs(bits: u32) -> StdLib {
    let mut libs = StdLib::NONE;
    for (bit, lib) in [
        (LIB_TABLE, StdLib::TABLE),
        (LIB_STRING, StdLib::STRING),
        (LIB_MATH, StdLib::MATH),
        (LIB_UTF8, StdLib::UTF8),
        (LIB_BIT32, StdLib::BIT),
        (LIB_COROUTINE, StdLib::COROUTINE),
        (LIB_BUFFER, StdLib::BUFFER),
        (LIB_VECTOR, StdLib::VECTOR),
    ] {
        if bits & bit != 0 {
            libs |= lib;
        }
    }
    libs
}

const OK: c_int = 0;
const ERR_RUNTIME: c_int = 1;
const ERR_TIME: c_int = 2;
const ERR_MEMORY: c_int = 3;
const ERR_SYNTAX: c_int = 4;

unsafe extern "C" {
    fn lrHostCall(handle: usize, req: *const u8, len: usize, out: *mut Buf) -> c_int;
    fn malloc(n: usize) -> *mut c_void;
    fn free(p: *mut c_void);
}

impl Bytes {
    fn slice(&self) -> &[u8] {
        if self.len == 0 || self.ptr.is_null() {
            &[]
        } else {
            unsafe { std::slice::from_raw_parts(self.ptr, self.len) }
        }
    }

    fn str(&self) -> &str {
        std::str::from_utf8(self.slice()).unwrap_or("")
    }
}

fn put(out: *mut Buf, b: &[u8]) {
    unsafe {
        let p = malloc(b.len().max(1)) as *mut u8;
        std::ptr::copy_nonoverlapping(b.as_ptr(), p, b.len());
        (*out).ptr = p;
        (*out).len = b.len();
    }
}

fn wire() -> SerializeOptions {
    SerializeOptions::new()
        .serialize_none_to_null(false)
        .serialize_unit_to_null(false)
}

fn decode(lua: &Lua, b: &[u8]) -> mlua::Result<Value> {
    if b.is_empty() {
        return Ok(Value::Nil);
    }
    let mut d = rmp_serde::Deserializer::from_read_ref(b);
    lua.to_value_with(&Transcoder::new(&mut d), wire())
}

fn encode(v: &Value) -> mlua::Result<Vec<u8>> {
    // Mixed tables such as { "todo", label = "To Do" } keep every key, and
    // functions or userdata are an error rather than silently dropped.
    let v = v
        .to_serializable()
        .detect_mixed_tables(true)
        .deny_unsupported_types(true)
        .deny_recursive_tables(true);
    rmp_serde::to_vec_named(&v).map_err(mlua::Error::external)
}

#[unsafe(no_mangle)]
pub extern "C" fn lr_compile(src: Bytes, out: *mut Buf) -> c_int {
    let compiler = Compiler::new().set_optimization_level(1).set_debug_level(1);
    match compiler.compile(src.slice()) {
        Ok(bc) => {
            put(out, &bc);
            OK
        }
        Err(e) => {
            put(out, message(&e).as_bytes());
            ERR_SYNTAX
        }
    }
}

#[unsafe(no_mangle)]
pub extern "C" fn lr_free(p: *mut u8) {
    unsafe { free(p as *mut c_void) }
}

/// What a VM's natives and interrupt read, changed between calls.
struct Shared {
    start: Instant,
    deadline_ns: AtomicU64,
    timed_out: AtomicBool,
    handle: AtomicUsize,
    script_name: Mutex<String>,
}

impl Shared {
    fn arm(&self, handle: usize, millis: u64) {
        let deadline = self.start.elapsed() + Duration::from_millis(millis);
        self.deadline_ns.store(deadline.as_nanos() as u64, Ordering::Relaxed);
        self.timed_out.store(false, Ordering::Relaxed);
        self.handle.store(handle, Ordering::Relaxed);
    }
}

fn outcome(result: std::thread::Result<mlua::Result<Vec<u8>>>, shared: &Shared, out: *mut Buf) -> c_int {
    let (rc, body) = match result {
        Ok(Ok(b)) => (OK, b),
        Ok(Err(_)) if shared.timed_out.load(Ordering::Relaxed) => (ERR_TIME, b"time limit exceeded".to_vec()),
        Ok(Err(e)) if is_memory(&e) => (ERR_MEMORY, b"memory limit exceeded".to_vec()),
        Ok(Err(e)) => (ERR_RUNTIME, message(&e).into_bytes()),
        Err(_) => (ERR_RUNTIME, b"internal error: runtime panicked".to_vec()),
    };
    put(out, &body);
    rc
}

fn new_shared() -> Arc<Shared> {
    Arc::new(Shared {
        start: Instant::now(),
        deadline_ns: AtomicU64::new(0),
        timed_out: AtomicBool::new(false),
        handle: AtomicUsize::new(0),
        script_name: Mutex::new(String::new()),
    })
}

/// Runs one request in a fresh VM. On failure `out` holds the message and
/// the return code says what kind of failure it was.
#[unsafe(no_mangle)]
pub extern "C" fn lr_run(req: *const RunRequest, out: *mut Buf) -> c_int {
    let req = unsafe { &*req };
    let shared = new_shared();
    shared.arm(req.handle, req.millis);
    let result = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        let (lua, setup) = prepare(req, shared.clone())?;
        let v = start(&lua, &setup, &shared, req.script_name.str(), req.script.slice(), req.args.slice())?;
        encode(&v)
    }));
    outcome(result, &shared, out)
}

pub struct Instance {
    lua: Lua,
    setup: Table,
    handler: Option<Function>,
    shared: Arc<Shared>,
}

fn keep(handler: Value) -> mlua::Result<Function> {
    match handler {
        Value::Function(f) => Ok(f),
        _ => Err(mlua::Error::runtime("main must return a function to keep the VM")),
    }
}

/// Boots a VM like lr_run and keeps it. main must return a function. On
/// success `inst` holds the instance; on failure `out` holds the message.
#[unsafe(no_mangle)]
pub extern "C" fn lr_open(req: *const RunRequest, inst: *mut *mut Instance, out: *mut Buf) -> c_int {
    let req = unsafe { &*req };
    let shared = new_shared();
    shared.arm(req.handle, req.millis);
    let mut kept = None;
    let result = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        let (lua, setup) = prepare(req, shared.clone())?;
        let v = start(&lua, &setup, &shared, req.script_name.str(), req.script.slice(), req.args.slice())?;
        let handler = keep(v)?;
        kept = Some(Instance { lua, setup, handler: Some(handler), shared: shared.clone() });
        Ok(Vec::new())
    }));
    let rc = outcome(result, &shared, out);
    if let Some(i) = kept {
        unsafe { *inst = Box::into_raw(Box::new(i)) };
    }
    rc
}

/// Boots a VM up to the script and keeps it blank, for lr_start.
#[unsafe(no_mangle)]
pub extern "C" fn lr_boot(req: *const RunRequest, inst: *mut *mut Instance, out: *mut Buf) -> c_int {
    let req = unsafe { &*req };
    let shared = new_shared();
    shared.arm(req.handle, req.millis);
    let mut kept = None;
    let result = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        let (lua, setup) = prepare(req, shared.clone())?;
        kept = Some(Instance { lua, setup, handler: None, shared: shared.clone() });
        Ok(Vec::new())
    }));
    let rc = outcome(result, &shared, out);
    if let Some(i) = kept {
        unsafe { *inst = Box::into_raw(Box::new(i)) };
    }
    rc
}

/// Gives a blank VM its script: loads it and keeps the function main returns.
#[unsafe(no_mangle)]
pub extern "C" fn lr_start(
    inst: *mut Instance, script_name: Bytes, script: Bytes, args: Bytes,
    handle: usize, millis: u64, out: *mut Buf,
) -> c_int {
    let inst = unsafe { &mut *inst };
    inst.shared.arm(handle, millis);
    let result = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        if inst.handler.is_some() {
            return Err(mlua::Error::runtime("the VM already has a script"));
        }
        let v = start(&inst.lua, &inst.setup, &inst.shared, script_name.str(), script.slice(), args.slice())?;
        inst.handler = Some(keep(v)?);
        Ok(Vec::new())
    }));
    outcome(result, &inst.shared, out)
}

/// Calls a kept VM's function with MessagePack-encoded arguments (a list).
/// After a time or memory limit the VM must be closed.
#[unsafe(no_mangle)]
pub extern "C" fn lr_call(inst: *mut Instance, args: Bytes, handle: usize, millis: u64, out: *mut Buf) -> c_int {
    let inst = unsafe { &*inst };
    inst.shared.arm(handle, millis);
    let result = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        let Some(handler) = &inst.handler else {
            return Err(mlua::Error::runtime("the VM has no script yet"));
        };
        let args = sequence(&inst.lua, args.slice())?;
        let v: Value = handler.call(Variadic::from_iter(args))?;
        encode(&v)
    }));
    outcome(result, &inst.shared, out)
}

#[unsafe(no_mangle)]
pub extern "C" fn lr_close(inst: *mut Instance) {
    if !inst.is_null() {
        drop(unsafe { Box::from_raw(inst) });
    }
}

#[unsafe(no_mangle)]
pub extern "C" fn lr_memory(inst: *mut Instance) -> usize {
    unsafe { &*inst }.lua.used_memory()
}

fn sequence(lua: &Lua, b: &[u8]) -> mlua::Result<Vec<Value>> {
    let mut out = Vec::new();
    if let Value::Table(t) = decode(lua, b)? {
        for v in t.sequence_values::<Value>() {
            out.push(v?);
        }
    }
    Ok(out)
}

/// A VM with the prelude run and the modules loaded: everything but the script.
fn prepare(req: &RunRequest, shared: Arc<Shared>) -> mlua::Result<(Lua, Table)> {
    let lua = Lua::new_with(std_libs(req.libs), LuaOptions::new())?;
    lua.set_memory_limit(req.memory)?;

    let clock = shared.clone();
    lua.set_interrupt(move |_| {
        if clock.start.elapsed().as_nanos() as u64 > clock.deadline_ns.load(Ordering::Relaxed) {
            clock.timed_out.store(true, Ordering::Relaxed);
            return Err(mlua::Error::runtime("time limit exceeded"));
        }
        Ok(VmState::Continue)
    });

    let natives = lua.create_table()?;
    let host = shared.clone();
    natives.set(
        "call",
        lua.create_function(move |lua, args: Variadic<Value>| {
            let body = encode(&Value::Table(lua.create_sequence_from(args)?))?;
            let mut out = Buf { ptr: std::ptr::null_mut(), len: 0 };
            let handle = host.handle.load(Ordering::Relaxed);
            let rc = unsafe { lrHostCall(handle, body.as_ptr(), body.len(), &mut out) };
            let resp = if out.ptr.is_null() {
                &[][..]
            } else {
                unsafe { std::slice::from_raw_parts(out.ptr, out.len) }
            };
            let result = if rc == OK {
                decode(lua, resp).map(|v| (true, v))
            } else {
                Ok((false, Value::String(lua.create_string(resp)?)))
            };
            unsafe { free(out.ptr as *mut c_void) };
            result
        })?,
    )?;
    // The line of the innermost frame running script code: where the script
    // was when it called into the prelude's code.
    let names = shared.clone();
    natives.set(
        "script_line",
        lua.create_function(move |lua, ()| {
            let script_name = names.script_name.lock().unwrap().clone();
            let mut level = 1;
            loop {
                let found = lua.inspect_stack(level, |d| {
                    (d.source().short_src.as_deref() == Some(script_name.as_str()), d.current_line())
                });
                match found {
                    None => return Ok(None),
                    Some((true, line)) => return Ok(line),
                    Some(_) => level += 1,
                }
            }
        })?,
    )?;

    let modules = lua.create_table()?;
    for i in 0..req.modules {
        let (name, code) = unsafe { (&*req.names.add(i), &*req.code.add(i)) };
        let f = lua
            .load(code.slice())
            .set_name(format!("={}", name.str()))
            .set_mode(ChunkMode::Binary)
            .into_function()?;
        modules.set(name.str(), f)?;
    }

    let prelude: Function = lua
        .load(req.prelude.slice())
        .set_name(format!("={}", req.prelude_name.str()))
        .set_mode(ChunkMode::Binary)
        .into_function()?;
    let setup: Table = prelude.call((natives, modules))?;
    Ok((lua, setup))
}

/// Loads the script in the prelude's environment and returns main(script, args...).
fn start(lua: &Lua, setup: &Table, shared: &Shared, name: &str, script: &[u8], args: &[u8]) -> mlua::Result<Value> {
    *shared.script_name.lock().unwrap() = name.to_owned();
    let env: Table = setup.get("env")?;
    let script = lua
        .load(script)
        .set_name(format!("={name}"))
        .set_mode(ChunkMode::Binary)
        .set_environment(env)
        .into_function()?;
    let mut all = vec![Value::Function(script)];
    all.extend(sequence(lua, args)?);
    let main: Function = setup.get("main")?;
    main.call(Variadic::from_iter(all))
}

fn is_memory(e: &mlua::Error) -> bool {
    match e {
        mlua::Error::MemoryError(_) => true,
        mlua::Error::CallbackError { cause, .. } => is_memory(cause),
        mlua::Error::WithContext { cause, .. } => is_memory(cause),
        _ => false,
    }
}

fn message(e: &mlua::Error) -> String {
    match e {
        mlua::Error::RuntimeError(m) => match m.find("\nstack traceback:") {
            Some(i) => m[..i].to_owned(),
            None => m.clone(),
        },
        mlua::Error::SyntaxError { message, .. } => message.clone(),
        mlua::Error::CallbackError { cause, .. } => message(cause),
        mlua::Error::WithContext { cause, .. } => message(cause),
        e => e.to_string(),
    }
}
