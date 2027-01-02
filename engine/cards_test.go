package engine_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"app/engine"
)

const cardFields = `  fields = {
    points = f.estimate {},
    due = f.date { label = "Due" },
  },
`

func cardConfig(body string) string { return config(cardFields + body) }

func TestACardDecodes(t *testing.T) {
	p := load(t, cardConfig(`  card = h.card {
    h.row { "key", "type", h.text { "status", align = "right" } },
    h.text { "title", lines = 2 },
    "description",
    h.divider,
    h.chip { "points", icon = "gauge", color = "blue" },
    h.chip { "due", label = true, align = "right" },
  },`)).Project
	want := engine.Card{
		{{Name: "key"}, {Name: "type"}, {Name: "status", Right: true}},
		{{Name: "title", Lines: 2}},
		{{Name: "description"}},
		nil,
		{{Name: "points", Chip: true, Icon: engine.Icon{Name: "gauge", Color: "blue"}}},
		{{Name: "due", Chip: true, Label: true, Right: true}},
	}
	if !reflect.DeepEqual(p.Card, want) {
		t.Fatalf("card %+v, want %+v", p.Card, want)
	}
	if got := fmt.Sprint(p.Card.Names()); got != "[key type status title description points due]" {
		t.Fatalf("names %s", got)
	}
	if fmt.Sprint(p.Icons) != "[gauge]" {
		t.Fatalf("icons %v", p.Icons)
	}
}

func TestWhichCardABoardDraws(t *testing.T) {
	views := `  views = {
    plain = h.view { label = "Plain", layout = "board", columns = "status" },
    shows = h.view { label = "Shows", layout = "board", columns = "status", show = { "tags" } },
    bare = h.view { label = "Bare", layout = "board", columns = "status", show = {} },
    own = h.view { label = "Own", layout = "board", columns = "status", card = h.card { "title", "due" } },
    list = h.view { label = "List", layout = "list" },
  },`
	project := `  card = h.card { "title", "points" },
`
	for name, test := range map[string]struct {
		src  string
		want map[string]string
	}{
		"with a project's card":    {cardConfig(project + views), map[string]string{"plain": "[title points]", "shows": "[]", "bare": "[]", "own": "[title due]", "list": "[]"}},
		"without one":              {cardConfig(views), map[string]string{"plain": "[]", "shows": "[]", "bare": "[]", "own": "[title due]", "list": "[]"}},
		"the built-in board":       {cardConfig(project), map[string]string{"board": "[title points]", "list": "[]"}},
		"the built-in one without": {cardConfig(""), map[string]string{"board": "[]", "list": "[]"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := load(t, test.src).Project
			for view, want := range test.want {
				if got := fmt.Sprint(p.CardOf(p.View(view)).Names()); got != want {
					t.Errorf("%s draws %s, want %s", view, got, want)
				}
			}
		})
	}
}

func TestCardProblems(t *testing.T) {
	const entries = `must be a name, h.text{...}, h.chip{...}, h.row{...} or h.divider, got `
	card := func(lines string) string {
		return cardConfig("  card = h.card {\n    \"title\",\n    " + lines + "\n  },")
	}
	for name, test := range map[string]struct {
		src  string
		want want
	}{
		"not a card":       {cardConfig(`  card = { "title" },`), want{projectLine, "card", "must be h.card{...}, got a list"}},
		"no title":         {cardConfig(`  card = h.card { "key" },`), want{"h.card", "card", "must show the title"}},
		"empty":            {cardConfig(`  card = h.card {},`), want{"h.card", "card", "must show the title"}},
		"a plain table":    {card(`{ "due", lines = 2 },`), want{"h.card", "card[2]", entries + "a table"}},
		"a field":          {card(`f.text { "due" },`), want{"f.text", "card[2]", entries + "f.text{...}"}},
		"a function":       {card(`h.row,`), want{"h.card", "card[2]", entries + "a function"}},
		"an unknown name":  {card(`"dew",`), want{"h.card", "card[2]", `no attribute or field named "dew"`}},
		"in a row":         {card(`h.row { "key", h.chip { "dew" } },`), want{`"dew"`, "card[2][2]", `no attribute or field named "dew"`}},
		"a row in a row":   {card(`h.row { h.row { "key" } },`), want{"h.row", "card[2][1]", "must be a name, h.text{...} or h.chip{...}, got h.row{...}"}},
		"a divided row":    {card(`h.row { "key", h.divider },`), want{"h.row", "card[2][2]", "got h.divider"}},
		"an empty row":     {card(`h.row {},`), want{"h.row", "card[2]", "must have at least one entry"}},
		"a row's keys":     {card(`h.row { "key", align = "right" },`), want{"h.row", "card[2].align", "unknown key"}},
		"no name":          {card(`h.chip { icon = "gauge" },`), want{"h.chip", "card[2]", "must start with the name of an attribute or field"}},
		"two names":        {card(`h.text { "key", "due" },`), want{"h.text", "card[2]", "has an unexpected item 2"}},
		"twice":            {card(`h.row { "due", h.chip { "due" } },`), want{"h.chip", "card[2][2]", `"due" is on the card twice`}},
		"no lines":         {card(`h.text { "description", lines = 0 },`), want{"h.text", "card[2].lines", "must be a whole number of lines, 1 or more"}},
		"a chip's lines":   {card(`h.chip { "due", lines = 2 },`), want{"h.chip", "card[2].lines", "unknown key"}},
		"a text's icon":    {card(`h.text { "due", icon = "gauge" },`), want{"h.text", "card[2].icon", "unknown key"}},
		"an align":         {card(`h.text { "due", align = "center" },`), want{"h.text", "card[2].align", `must be "left" or "right", got "center"`}},
		"an icon":          {card(`h.chip { "due", icon = "guage" },`), want{"h.chip", "card[2].icon", `no icon named "guage"`}},
		"on a list":        {cardConfig(`  views = { all = h.view { label = "All", layout = "list", card = h.card { "title" } } },`), want{"h.view", "views.all.card", "only boards have cards"}},
		"beside show":      {cardConfig(`  views = { all = h.view { label = "All", layout = "board", columns = "status", show = {}, card = h.card { "title" } } },`), want{"h.view", "views.all.card", "takes show or card, not both"}},
		"on a board":       {cardConfig(`  views = { all = h.view { label = "All", layout = "board", columns = "status", card = h.card { "due" } } },`), want{"h.card", "views.all.card", "must show the title"}},
		"called on a name": {cardConfig(`  card = h.card { h.chip "title" },`), want{"h.chip", "", "h.chip takes a table: h.chip{ ... }"}},
	} {
		t.Run(name, func(t *testing.T) { expectProblems(t, test.src, test.want) })
	}
}

func TestAStoredCardLoadsWithoutAnIconThereIsnt(t *testing.T) {
	e := engine.New(engine.Settings{MaxWorkers: 1})
	defer e.Close()
	src := cardConfig(`  card = h.card { "title", h.chip { "points", icon = "no-such-icon" } },`)
	cfg, err := e.Config(context.Background(), "APP", 1, func(context.Context) (string, error) { return src, nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Project.Card.Entry("points"); got == nil || got.Icon != (engine.Icon{}) {
		t.Fatalf("points %+v", got)
	}
}
