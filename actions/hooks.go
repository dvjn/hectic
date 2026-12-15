package actions

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/engine"
	"app/models"
)

// MaxChain is how many changes deep a chain may go: a change, the changes
// its after hooks make, theirs, and so on.
const MaxChain = 5

// chain is the run of changes one change started through after hooks.
type chain struct {
	id     uuid.UUID
	depth  int // of the change being made; the first is 1
	actor  *models.User
	source models.ChangeSource
	trail  []string
	// nested is set inside a host call: the calling VM is busy, so functions
	// run in a fresh one rather than wait for a worker.
	nested bool
}

type chainKey struct{}

// FromView marks the changes made with ctx as made from a view, so hooks
// can tell with change.source.view.
func FromView(ctx context.Context, view string) context.Context {
	return context.WithValue(ctx, chainKey{}, &chain{source: models.ChangeSource{Kind: "user", View: view}})
}

// FromApp marks the changes a person makes through a connected app, such as
// an agent over MCP, with the app's name.
func FromApp(ctx context.Context, app string) context.Context {
	return context.WithValue(ctx, chainKey{}, &chain{source: models.ChangeSource{Kind: "user", App: app}})
}

// link is the chain a new change joins: the one its caller runs in, or a
// new one it starts. step names the change for the chain's trail.
func link(ctx context.Context, actor *models.User, step string) (*chain, error) {
	c := &chain{id: uuid.NewV7(), depth: 1, actor: actor, source: models.ChangeSource{Kind: "user"}}
	if up, ok := ctx.Value(chainKey{}).(*chain); ok {
		if up.id == uuid.Nil() {
			c.source, c.nested = up.source, up.nested
		} else {
			c = &chain{id: up.id, depth: up.depth + 1, actor: up.actor, source: up.source, trail: up.trail, nested: up.nested}
		}
	}
	c.trail = append(slices.Clip(c.trail), step)
	if c.depth > MaxChain {
		return nil, invalid("change", fmt.Sprintf("a chain may be at most %d changes deep: %s", MaxChain, strings.Join(c.trail, ", ")))
	}
	return c, nil
}

// event is what a hook's filter is matched against.
type event struct {
	name                 string
	typ                  string
	from, to, transition string
	changed              []string // attributes and field names
}

func (e event) matches(h *engine.Hook) bool {
	f := h.Filter
	in := func(list []string, v string) bool { return list == nil || slices.Contains(list, v) }
	if h.Event != e.name || !in(f.Types, e.typ) || !in(f.From, e.from) || !in(f.To, e.to) || !in(f.Transitions, e.transition) {
		return false
	}
	return f.Fields == nil || slices.ContainsFunc(f.Fields, func(n string) bool { return slices.Contains(e.changed, n) })
}

// changedNames turns a history diff's keys into the names a fields filter uses.
func changedNames(d map[string]models.Diff) []string {
	var out []string
	for k := range d {
		out = append(out, strings.TrimPrefix(k, "fields."))
	}
	return out
}

// hooks runs a project's functions for one change.
type hooks struct {
	project *models.Project
	cfg     *engine.ProjectConfig
	chain   *chain
}

func (r *hooks) call(ctx context.Context, fn engine.Handler, writes bool, args ...any) ([]any, error) {
	host := Backend(ctx, r.project, r.chain.actor)
	if writes {
		host = r.writer(ctx, host)
	}
	if r.chain.nested {
		return r.cfg.Call(ctx, host, fn, args...)
	}
	workers, err := Workers(ctx, r.project)
	if err != nil {
		return nil, err
	}
	return workers.Call(ctx, host, fn, args...)
}

func (r *hooks) value(ctx context.Context, item *models.WorkItem) (engine.WorkItem, error) {
	values, err := workItemValues(ctx, r.project, r.cfg, []models.WorkItem{*item})
	if err != nil {
		return engine.WorkItem{}, err
	}
	return values[0], nil
}

func (r *hooks) change(c engine.Change) engine.Change {
	if r.chain.actor != nil {
		c.Actor = &engine.User{ID: r.chain.actor.ID, Handle: r.chain.actor.Handle, Name: r.chain.actor.Name}
	}
	src := map[string]any{"kind": r.chain.source.Kind}
	if r.chain.source.View != "" {
		src["view"] = r.chain.source.View
	}
	if r.chain.source.Name != "" {
		src["name"] = r.chain.source.Name
	}
	if r.chain.source.App != "" {
		src["app"] = r.chain.source.App
	}
	c.Source = src
	return c
}

// before runs the before hooks for e on the proposed work item. With edits, each
// hook may change it, and the result is checked against the project's rules
// before the next hook sees it.
func (r *hooks) before(ctx context.Context, e event, item *models.WorkItem, c engine.Change, edits bool) error {
	c = r.change(c)
	for _, h := range r.cfg.Project.Hooks {
		if h.Phase != "before" || !e.matches(h) {
			continue
		}
		sent, err := r.value(ctx, item)
		if err != nil {
			return err
		}
		sent.Proposed = edits
		res, err := r.call(ctx, h.Fn, false, sent, c)
		if err != nil {
			return invalid("change", err.Error())
		}
		if edits {
			var got engine.Edits
			if res, got, err = engine.SplitEdits(res); err != nil {
				return err
			}
			if err := apply(ctx, r.project, r.cfg.Project, item, editFrom(sent, got), item.ID == 0); err != nil {
				return err
			}
		}
		if msg, ok := refused(res); ok {
			if msg == "" {
				msg = fmt.Sprintf("refused by %s", h.Name)
			}
			return invalid("change", msg)
		}
	}
	return nil
}

// guard runs a transition's guard on the work item as it would be saved.
func (r *hooks) guard(ctx context.Context, t *engine.Transition, item *models.WorkItem, c engine.Change) error {
	if t.Guard == "" {
		return nil
	}
	v, err := r.value(ctx, item)
	if err != nil {
		return err
	}
	res, err := r.call(ctx, t.Guard, false, v, r.change(c))
	if err != nil {
		return invalid("change", err.Error())
	}
	if msg, ok := refused(res); ok {
		if msg == "" {
			msg = fmt.Sprintf("refused by the %s transition's guard", cmp.Or(t.Name, "move's"))
		}
		return invalid("change", msg)
	}
	return nil
}

// has reports whether any hook runs in phase for e.
func (r *hooks) has(phase string, e event) bool {
	return slices.ContainsFunc(r.cfg.Project.Hooks, func(h *engine.Hook) bool { return h.Phase == phase && e.matches(h) })
}

// changeFor fills in the change's old work item, when a hook or the guard will
// see it.
func (r *hooks) changeFor(ctx context.Context, e event, t *engine.Transition, old *models.WorkItem, c engine.Change) (engine.Change, error) {
	if !r.has("before", e) && !r.has("after", e) && (t == nil || t.Guard == "") {
		return c, nil
	}
	v, err := r.value(ctx, old)
	if err != nil {
		return c, err
	}
	c.Old = &v
	return c, nil
}

// after runs the after hooks for e once the change is saved. The changes
// they make join the chain. An error stops only its own hook, and is kept
// on the change's history row.
func (r *hooks) after(ctx context.Context, e event, saved *models.WorkItem, c engine.Change, row *models.WorkItemChange) {
	if !r.has("after", e) {
		return
	}
	item, err := r.value(ctx, saved)
	if err != nil {
		return
	}
	var failures []any
	for _, f := range r.runAfter(ctx, e, item, c) {
		failures = append(failures, map[string]any{"line": f.line, "message": f.message})
	}
	if len(failures) > 0 && row != nil {
		row.Error = &db.JSON[map[string]any]{V: map[string]any{"after": failures}}
		_ = model.Save(ctx, row)
	}
}

type failure struct {
	line    int
	message string
}

// runAfter calls each after hook for e with the saved object, each in the
// chain one level down, and returns the ones that failed.
func (r *hooks) runAfter(ctx context.Context, e event, object any, c engine.Change) []failure {
	c = r.change(c)
	var failures []failure
	for _, h := range r.cfg.Project.Hooks {
		if h.Phase != "after" || !e.matches(h) {
			continue
		}
		hctx := r.next(ctx, models.ChangeSource{Kind: "hook", Name: h.Name, Event: h.Event})
		if _, err := r.call(hctx, h.Fn, true, object, c); err != nil {
			failures = append(failures, failure{line: h.Line, message: err.Error()})
		}
	}
	return failures
}

// next is ctx for the changes this one leads to: the same chain, one level
// down, made by source.
func (r *hooks) next(ctx context.Context, source models.ChangeSource) context.Context {
	return context.WithValue(ctx, chainKey{}, &chain{
		id: r.chain.id, depth: r.chain.depth, actor: r.chain.actor, trail: r.chain.trail, source: source,
	})
}

// refused reads a hook or guard's results: false, with an optional message,
// refuses the change.
func refused(res []any) (string, bool) {
	if len(res) == 0 || res[0] != false {
		return "", false
	}
	if len(res) > 1 {
		if s, ok := res[1].(string); ok {
			return s, true
		}
	}
	return "", true
}

// editFrom is the edit that turns the work item a hook was sent into the one it
// left.
func editFrom(sent engine.WorkItem, got engine.Edits) WorkItemEdit {
	var edit WorkItemEdit
	if got.Title != sent.Title {
		edit.Title = &got.Title
	}
	if got.Description != sent.Description {
		edit.Description = &got.Description
	}
	if !slices.Equal(got.Tags, sent.Tags) && (len(got.Tags) > 0 || len(sent.Tags) > 0) {
		edit.Tags = &got.Tags
	}
	switch {
	case got.Parent == nil && sent.Parent != nil:
		edit.RemoveParent = true
	case got.Parent != nil && (sent.Parent == nil || sent.Parent.ID != got.Parent.ID):
		edit.ParentID = &got.Parent.ID
	}
	edit.Fields = changedFields(sent.Fields, got.Fields)
	return edit
}

// changedFields is the field values that differ between what a hook was
// sent and what it left, in input form; a removed field is nil.
func changedFields(sent, got map[string]any) map[string]any {
	var out map[string]any
	for name := range maps.Keys(sent) {
		if _, ok := got[name]; !ok {
			got[name] = nil
		}
	}
	for name, v := range got {
		before, after := inputValue(sent[name]), inputValue(v)
		if !reflect.DeepEqual(before, after) {
			if out == nil {
				out = map[string]any{}
			}
			out[name] = after
		}
	}
	return out
}

// inputValue turns a value from Lua into the form storeField reads: users
// and work items by id, q.none as no value.
func inputValue(v any) any {
	switch x := v.(type) {
	case engine.User:
		return x.ID
	case engine.WorkItemRef:
		return x.ID
	case engine.None:
		return nil
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = inputValue(el)
		}
		return out
	case map[string]any:
		if len(x) == 0 {
			return []any{}
		}
	}
	return v
}
