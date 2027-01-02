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
var iconned = configWith(`icon = "house", color = "teal", types = { task = { label = "Task", icon = "check", color = "red" } },`, `workflows = {
    default = h.workflow { initial = "todo", statuses = { { "todo", label = "To Do", icon = "circle", color = "orange" }, { "done", label = "Done", color = "gray" } },
      transitions = { { "finish", label = "Finish", icon = "flag", color = "green", from = "todo", to = "done" } } },
  },`, `  fields = {
    points = f.estimate { icon = "gauge", color = "blue" },
    area = f.select { label = "Area", icon = "layers", options = { { "api", label = "API", icon = "server", color = "purple" }, { "web", label = "Web" } } },
    age = f.computed { label = "Age", icon = "clock", value = function() return 1 end },
  },
  filters = { open = h.filter { label = "Open", icon = "funnel", color = "pink", where = { status = "todo" } } },
  automations = { h.command { name = "Split", icon = "split", color = "red", run = function() end } },
  views = { board = h.view { label = "Board", icon = "square-kanban", color = "blue", layout = "board",
    columns = { { label = "Now", icon = "play", color = "teal", where = { status = "todo" } } } } },`)

func TestIconsDecode(t *testing.T) {
	p := load(t, iconned).Project
	area := p.Field("area")
	got := []engine.Icon{
		p.Type("task").Icon, p.Workflow("default").Statuses[0].Icon, p.Workflow("default").Statuses[1].Icon, p.Field("points").Icon,
		area.Icon, area.Options[0].Icon, area.Options[1].Icon, p.Field("age").Icon, p.View("board").Icon,
		p.Icon, p.Workflow("default").Transition("finish").Icon, p.Filter("open").Icon, p.Commands[0].Icon,
		p.View("board").Columns.Columns[0].Icon,
	}
	if want := []engine.Icon{
		{"check", "red"}, {"circle", "orange"}, {"", "gray"}, {"gauge", "blue"}, {"layers", ""}, {"server", "purple"}, {}, {"clock", ""},
		{"square-kanban", "blue"}, {"house", "teal"}, {"flag", "green"}, {"funnel", "pink"}, {"split", "red"}, {"play", "teal"},
	}; !slices.Equal(got, want) {
		t.Fatalf("icons %v, want %v", got, want)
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

func TestAStoredConfigLoadsWithoutTheIconsAndColorsThereArent(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 1})
	defer e.Close()
	src := strings.NewReplacer(`"check"`, `"no-such-icon"`, `"orange"`, `"#f80"`).Replace(iconned)
	if _, err := e.Load(context.Background(), src, clock()); err == nil {
		t.Fatal("a config to save must name icons and colors that exist")
	}

	cfg, err := e.Config(context.Background(), "APP", 1, func(context.Context) (string, error) { return src, nil })
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Project
	task, todo := p.Type("task").Icon, p.Workflow("default").Statuses[0].Icon
	if want := (engine.Icon{Color: "red"}); task != want || slices.Contains(p.Icons, "no-such-icon") {
		t.Fatalf("type icon %v, icons %v", task, p.Icons)
	}
	if want := (engine.Icon{Name: "circle"}); todo != want {
		t.Fatalf("status icon %v", todo)
	}
}
