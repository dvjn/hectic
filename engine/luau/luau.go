// Package luau runs Luau scripts in a fresh, limited VM per run.
//
// A run is set up by a prelude: a chunk the caller provides, called as
// prelude(natives, modules), which returns a table with `env`, the
// environment the script runs in, and `main`. The run's result is
// main(script, args...). Natives are:
//
//   - call(name, ...): calls the run's HostFunc; returns true and the result,
//     or false and the error message.
//   - script_line(): the line the script was at when it called into the
//     prelude's code, or nil.
//
// Modules are compiled chunks handed to the prelude as functions, unrun, by
// name; the prelude decides how scripts reach them.
//
// The VM lives in a Rust static library built on mlua (see crate/), linked
// through cgo, from lib/<goos>_<goarch>/ (`mise run build:luau`). Link
// with CC="zig cc" so Go and the library share zig's libc++. Values cross
// the boundary as MessagePack.
//
// Open keeps the VM instead: main must return a function, and each
// VM.Call calls it with new arguments, host and time limit. Boot keeps
// a VM before its script, with the prelude run and modules loaded, and
// VM.Load gives it one later, for VMs readied ahead of need. State the
// script keeps between calls (in upvalues, say) survives in a kept VM, so a
// prelude that wants calls isolated must arrange it.
//
// This package must not import anything from the application around it.
package luau

/*
#cgo linux,amd64 LDFLAGS: -L${SRCDIR}/lib/linux_amd64
#cgo linux,arm64 LDFLAGS: -L${SRCDIR}/lib/linux_arm64
#cgo LDFLAGS: -lluau_runtime -lstdc++ -lm -ldl -lpthread
#include <stdint.h>
#include <stdlib.h>

typedef struct { const uint8_t *ptr; size_t len; } Bytes;
typedef struct { uint8_t *ptr; size_t len; } Buf;
typedef struct {
	Bytes prelude_name;
	Bytes prelude;
	const Bytes *names;
	const Bytes *code;
	size_t modules;
	Bytes script_name;
	Bytes script;
	Bytes args;
	uint32_t libs;
	uintptr_t handle;
	size_t memory;
	uint64_t millis;
} RunRequest;

typedef struct VM VM;

int lr_compile(Bytes src, Buf *out);
int lr_run(const RunRequest *req, Buf *out);
int lr_open(const RunRequest *req, VM **inst, Buf *out);
int lr_boot(const RunRequest *req, VM **inst, Buf *out);
int lr_start(VM *inst, Bytes script_name, Bytes script, Bytes args, uintptr_t handle, uint64_t millis, Buf *out);
int lr_call(VM *inst, Bytes args, uintptr_t handle, uint64_t millis, Buf *out);
void lr_close(VM *inst);
size_t lr_memory(VM *inst);
void lr_free(uint8_t *p);
*/
import "C"

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/cgo"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/vmihailenco/msgpack/v5"
)

// Chunk is compiled Luau bytecode and the name errors refer to it by.
type Chunk struct {
	Name string
	Code []byte
}

type Limits struct {
	Time   time.Duration
	Memory int
}

var DefaultLimits = Limits{Time: 250 * time.Millisecond, Memory: 64 << 20}

// HostFunc answers Lua's calls into Go. name is the first argument Lua passed
// to the native `call`; args are the rest, as plain data.
type HostFunc func(name string, args []any) (any, error)

// Libs are the standard libraries a run loads. The base library always is;
// io, os and debug never are.
type Libs uint32

const (
	LibTable Libs = 1 << iota
	LibString
	LibMath
	LibUTF8
	LibBit32
	LibCoroutine
	LibBuffer
	LibVector
)

const DefaultLibs = LibTable | LibString | LibMath | LibUTF8

// Request describes one run. See the package documentation for how the
// prelude, modules and script fit together.
type Request struct {
	Prelude Chunk
	Modules []Chunk
	Script  Chunk
	Args    []any
	Libs    Libs
	Limits  Limits
	Host    HostFunc
}

type Kind int

const (
	Runtime Kind = iota + 1
	TimeLimit
	MemoryLimit
	Syntax
)

func (k Kind) String() string {
	switch k {
	case Runtime:
		return "runtime error"
	case TimeLimit:
		return "time limit exceeded"
	case MemoryLimit:
		return "memory limit exceeded"
	case Syntax:
		return "syntax error"
	}
	return "unknown error"
}

type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

// Position splits "chunk:line: message" into its parts. ok is false when the
// message carries no position.
func (e *Error) Position() (chunk string, line int, message string, ok bool) {
	return SplitPosition(e.Message)
}

func SplitPosition(s string) (chunk string, line int, message string, ok bool) {
	chunk, rest, found := strings.Cut(s, ":")
	if !found {
		return "", 0, s, false
	}
	num, msg, found := strings.Cut(rest, ": ")
	if !found {
		return "", 0, s, false
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return "", 0, s, false
	}
	return chunk, n, msg, true
}

func bytesOf(b []byte, pin *runtime.Pinner) C.Bytes {
	if len(b) == 0 {
		return C.Bytes{}
	}
	pin.Pin(&b[0])
	return C.Bytes{ptr: (*C.uint8_t)(unsafe.Pointer(&b[0])), len: C.size_t(len(b))}
}

func take(out C.Buf) []byte {
	if out.ptr == nil {
		return nil
	}
	b := C.GoBytes(unsafe.Pointer(out.ptr), C.int(out.len))
	C.lr_free(out.ptr)
	return b
}

// Compile compiles source into bytecode. Syntax errors are *Error with Kind
// Syntax and a message of the form "name:line: message".
func Compile(name, src string) (Chunk, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	var out C.Buf
	rc := C.lr_compile(bytesOf([]byte(src), &pin), &out)
	res := take(out)
	if rc != 0 {
		return Chunk{}, &Error{Kind: Syntax, Message: name + ":" + string(res)}
	}
	return Chunk{Name: name, Code: res}, nil
}

// Run starts a fresh VM, runs the request in it and returns main's result as
// plain data: nil, bool, float64, string, []any or map[string]any.
func Run(ctx context.Context, req Request) (any, error) {
	var res any
	err := withRequest(ctx, req, func(creq *C.RunRequest) error {
		var out C.Buf
		rc := C.lr_run(creq, &out)
		body := take(out)
		if rc != 0 {
			return &Error{Kind: Kind(rc), Message: string(body)}
		}
		var err error
		res, err = Unmarshal(body)
		return err
	})
	return res, err
}

// VM is a kept VM. It is not safe for concurrent use: call it from
// one goroutine at a time, and Close it when done.
type VM struct {
	vm     *vm
	limits Limits
	broken bool
	blank  bool
}

// vm owns the Rust instance; Close and the garbage collector's cleanup both
// go through it, so it is freed once.
type vm struct{ ptr *C.VM }

func (v *vm) close() {
	if v.ptr != nil {
		C.lr_close(v.ptr)
		v.ptr = nil
	}
}

// Open boots a VM like Run and keeps it. main must return a function, which
// Call then calls. Limits.Memory bounds the VM for its whole life;
// Limits.Time bounds the boot and, unless Call is given a shorter context
// deadline, each call.
func Open(ctx context.Context, req Request) (*VM, error) {
	v := &vm{}
	err := withRequest(ctx, req, func(creq *C.RunRequest) error {
		var out C.Buf
		rc := C.lr_open(creq, &v.ptr, &out)
		body := take(out)
		if rc != 0 {
			v.close()
			return &Error{Kind: Kind(rc), Message: string(body)}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	inst := &VM{vm: v, limits: withDefaults(req.Limits)}
	runtime.AddCleanup(inst, (*vm).close, v)
	return inst, nil
}

// Boot readies a VM up to its script: the prelude runs and the modules load,
// and Request.Script and Request.Args are ignored. Load gives it a script.
func Boot(ctx context.Context, req Request) (*VM, error) {
	v := &vm{}
	err := withRequest(ctx, req, func(creq *C.RunRequest) error {
		var out C.Buf
		rc := C.lr_boot(creq, &v.ptr, &out)
		body := take(out)
		if rc != 0 {
			v.close()
			return &Error{Kind: Kind(rc), Message: string(body)}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	inst := &VM{vm: v, limits: withDefaults(req.Limits), blank: true}
	runtime.AddCleanup(inst, (*vm).close, v)
	return inst, nil
}

// Load gives a booted VM its script, as Open would: main(script, args...)
// must return the function Call calls. A VM takes one script, once.
func (i *VM) Load(ctx context.Context, script Chunk, host HostFunc, args ...any) error {
	if i.broken || i.vm.ptr == nil {
		return ErrBroken
	}
	if !i.blank {
		return errors.New("luau: instance already has a script")
	}
	limit, err := timeLimit(ctx, i.limits.Time)
	if err != nil {
		return err
	}
	enc, err := Marshal(args)
	if err != nil {
		return fmt.Errorf("luau: encoding args: %w", err)
	}
	h := cgo.NewHandle(orNoHost(host))
	defer h.Delete()
	var pin runtime.Pinner
	defer pin.Unpin()
	var out C.Buf
	rc := C.lr_start(i.vm.ptr, bytesOf([]byte(script.Name), &pin), bytesOf(script.Code, &pin), bytesOf(enc, &pin), C.uintptr_t(h), C.uint64_t(limit), &out)
	body := take(out)
	if rc != 0 {
		i.broken = true
		return &Error{Kind: Kind(rc), Message: string(body)}
	}
	i.blank = false
	return nil
}

// ErrBroken is returned by Call on an instance that hit a limit: a VM
// stopped mid-run may be in any state, so it can't be called again.
var ErrBroken = errors.New("luau: instance hit a limit and can't be reused")

func (i *VM) Call(ctx context.Context, host HostFunc, args ...any) (any, error) {
	if i.broken || i.vm.ptr == nil {
		return nil, ErrBroken
	}
	if i.blank {
		return nil, errors.New("luau: instance has no script yet")
	}
	limit, err := timeLimit(ctx, i.limits.Time)
	if err != nil {
		return nil, err
	}
	enc, err := Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("luau: encoding args: %w", err)
	}
	h := cgo.NewHandle(orNoHost(host))
	defer h.Delete()
	var pin runtime.Pinner
	defer pin.Unpin()
	var out C.Buf
	rc := C.lr_call(i.vm.ptr, bytesOf(enc, &pin), C.uintptr_t(h), C.uint64_t(limit), &out)
	body := take(out)
	if rc != 0 {
		kind := Kind(rc)
		if kind == TimeLimit || kind == MemoryLimit {
			i.broken = true
		}
		return nil, &Error{Kind: kind, Message: string(body)}
	}
	return Unmarshal(body)
}

func (i *VM) Memory() int {
	if i.vm.ptr == nil {
		return 0
	}
	return int(C.lr_memory(i.vm.ptr))
}

func (i *VM) Broken() bool { return i.broken }

// Close frees the VM. Calling it again does nothing.
func (i *VM) Close() { i.vm.close() }

func withDefaults(l Limits) Limits {
	if l.Time == 0 {
		l.Time = DefaultLimits.Time
	}
	if l.Memory == 0 {
		l.Memory = DefaultLimits.Memory
	}
	return l
}

// timeLimit is the run's time limit in milliseconds: the given limit, or
// less when the context's deadline comes sooner.
func timeLimit(ctx context.Context, limit time.Duration) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if d, ok := ctx.Deadline(); ok && time.Until(d) < limit {
		limit = time.Until(d)
	}
	if limit <= 0 {
		return 0, &Error{Kind: TimeLimit, Message: TimeLimit.String()}
	}
	return max(limit.Milliseconds(), 1), nil
}

func orNoHost(host HostFunc) HostFunc {
	if host != nil {
		return host
	}
	return func(name string, _ []any) (any, error) { return nil, fmt.Errorf("no host function %q", name) }
}

func withRequest(ctx context.Context, req Request, fn func(*C.RunRequest) error) error {
	limits := withDefaults(req.Limits)
	millis, err := timeLimit(ctx, limits.Time)
	if err != nil {
		return err
	}
	args, err := Marshal(req.Args)
	if err != nil {
		return fmt.Errorf("luau: encoding args: %w", err)
	}
	h := cgo.NewHandle(orNoHost(req.Host))
	defer h.Delete()

	var pin runtime.Pinner
	defer pin.Unpin()
	names := make([]C.Bytes, len(req.Modules))
	code := make([]C.Bytes, len(req.Modules))
	for i, m := range req.Modules {
		names[i] = bytesOf([]byte(m.Name), &pin)
		code[i] = bytesOf(m.Code, &pin)
	}
	libs := req.Libs
	if libs == 0 {
		libs = DefaultLibs
	}
	creq := &C.RunRequest{
		prelude_name: bytesOf([]byte(req.Prelude.Name), &pin),
		prelude:      bytesOf(req.Prelude.Code, &pin),
		modules:      C.size_t(len(req.Modules)),
		script_name:  bytesOf([]byte(req.Script.Name), &pin),
		script:       bytesOf(req.Script.Code, &pin),
		args:         bytesOf(args, &pin),
		libs:         C.uint32_t(libs),
		handle:       C.uintptr_t(h),
		memory:       C.size_t(limits.Memory),
		millis:       C.uint64_t(millis),
	}
	if len(req.Modules) > 0 {
		pin.Pin(&names[0])
		pin.Pin(&code[0])
		creq.names = &names[0]
		creq.code = &code[0]
	}
	pin.Pin(creq)
	return fn(creq)
}

//export lrHostCall
func lrHostCall(handle C.uintptr_t, req *C.uint8_t, n C.size_t, out *C.Buf) C.int {
	host := cgo.Handle(handle).Value().(HostFunc)
	resp, err := hostCall(host, C.GoBytes(unsafe.Pointer(req), C.int(n)))
	rc := C.int(0)
	if err != nil {
		rc, resp = 1, []byte(err.Error())
	}
	p := C.malloc(C.size_t(len(resp) + 1))
	copy(unsafe.Slice((*byte)(p), len(resp)), resp)
	out.ptr, out.len = (*C.uint8_t)(p), C.size_t(len(resp))
	return rc
}

func hostCall(host HostFunc, req []byte) (resp []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("host panic: %v", r)
		}
	}()
	v, err := Unmarshal(req)
	if err != nil {
		return nil, err
	}
	args, _ := v.([]any)
	if len(args) == 0 {
		return nil, errors.New("host call without a name")
	}
	name, ok := args[0].(string)
	if !ok {
		return nil, errors.New("host call name is not a string")
	}
	res, err := host(name, args[1:])
	if err != nil {
		return nil, err
	}
	return Marshal(res)
}

// Marshal encodes a value the way the runtime sends it to Lua.
func Marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.SetCustomStructTag("json")
	enc.SetOmitEmpty(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Unmarshal decodes a value Lua sent, normalising every number to float64:
// Luau has one number type, and plain data should not depend on how it was
// encoded.
func Unmarshal(b []byte) (any, error) {
	if len(b) == 0 {
		return nil, nil
	}
	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseLooseInterfaceDecoding(true)
	dec.SetMapDecoder(func(d *msgpack.Decoder) (any, error) { return d.DecodeUntypedMap() })
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return normalize(v)
}

func normalize(v any) (any, error) {
	switch x := v.(type) {
	case int64:
		return float64(x), nil
	case uint64:
		return float64(x), nil
	case float32:
		return float64(x), nil
	case []byte:
		return string(x), nil
	case []any:
		for i := range x {
			n, err := normalize(x[i])
			if err != nil {
				return nil, err
			}
			x[i] = n
		}
		return x, nil
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			var key string
			switch k := k.(type) {
			case string:
				key = k
			case int64, uint64, float64:
				key = fmt.Sprint(k)
			default:
				return nil, fmt.Errorf("map key of type %T", k)
			}
			n, err := normalize(val)
			if err != nil {
				return nil, err
			}
			m[key] = n
		}
		return m, nil
	case map[string]any:
		for k := range x {
			n, err := normalize(x[k])
			if err != nil {
				return nil, err
			}
			x[k] = n
		}
		return x, nil
	}
	return v, nil
}
