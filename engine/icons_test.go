package engine_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"app/engine"
)

// iconned has an icon everywhere a config can name one.
var iconned = configWith(`icon = "house", types = { task = { label = "Task", icon = "check" } },`, `workflows = {
    default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do", icon = "circle" }, { "done", label = "Done" } },
      transitions = { { "finish", label = "Finish", icon = "flag", from = "todo", to = "done" } } },
  },`, `  fields = {
    points = f.estimate { icon = "gauge" },
    area = f.select { label = "Area", icon = "layers", options = { { "api", label = "API", icon = "server" }, { "web", label = "Web" } } },
    age = f.computed { label = "Age", icon = "clock", value = function() return 1 end },
  },
  filters = { open = h.filter { label = "Open", icon = "funnel", where = { status = "todo" } } },
  automations = { h.command { name = "Split", icon = "split", run = function() end } },
  views = { board = h.view { label = "Board", icon = "square-kanban", layout = "board",
    columns = { { label = "Now", icon = "play", where = { status = "todo" } } } } },`)

func TestIconsDecode(t *testing.T) {
	p := load(t, iconned).Project
	area := p.Field("area")
	got := []string{
		p.Type("task").Icon, p.Workflow("default").Statuses[0].Icon, p.Field("points").Icon,
		area.Icon, area.Options[0].Icon, area.Options[1].Icon, p.Field("age").Icon, p.View("board").Icon,
		p.Icon, p.Workflow("default").Transition("finish").Icon, p.Filter("open").Icon, p.Commands[0].Icon,
		p.View("board").Columns.Columns[0].Icon,
	}
	if want := []string{"check", "circle", "gauge", "layers", "server", "", "clock", "square-kanban", "house", "flag", "funnel", "split", "play"}; !slices.Equal(got, want) {
		t.Fatalf("icons %q, want %q", got, want)
	}
	if got := slices.Sorted(slices.Values(p.Icons)); fmt.Sprint(got) != "[check circle clock flag funnel gauge house layers play server split square-kanban]" {
		t.Fatalf("the project uses %v", got)
	}
}

func TestIconShapes(t *testing.T) {
	if got := string(engine.IconShapes("check")); got != `[["path",{"d":"M20 6 9 17l-5-5"}]]` {
		t.Fatalf("check %s", got)
	}
	if old, now := engine.IconShapes("edit"), engine.IconShapes("square-pen"); old == nil || string(old) != string(now) {
		t.Fatalf("an old name draws the icon it became: %s, %s", old, now)
	}
	if engine.IconShapes("guage") != nil {
		t.Fatal("no icon by the name")
	}
}

func TestAStoredConfigLoadsWithoutTheIconsLucideLacks(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 1})
	defer e.Close()
	src := strings.Replace(iconned, `"check"`, `"no-such-icon"`, 1)
	if _, err := e.Load(context.Background(), src, clock()); err == nil {
		t.Fatal("a config to save must name icons that exist")
	}

	cfg, err := e.Config(context.Background(), "APP", 1, func(context.Context) (string, error) { return src, nil })
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Project
	if p.Type("task").Icon != "" || slices.Contains(p.Icons, "no-such-icon") || p.View("board").Icon != "square-kanban" {
		t.Fatalf("type icon %q, icons %v", p.Type("task").Icon, p.Icons)
	}
}
