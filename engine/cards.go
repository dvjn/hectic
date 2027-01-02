package engine

import (
	"math"
	"slices"
)

// Card is what a board or a preview draws for a work item, a line under another.
type Card []CardLine

// CardLine is its entries side by side, or a divider when it has none.
type CardLine []CardEntry

// CardEntry is one attribute or field of a card, as plain text or a chip.
type CardEntry struct {
	Name string `json:"name"`
	Chip bool   `json:"chip,omitzero"`
	// Icon replaces the field's, on a chip.
	Icon  Icon `json:"icon,omitzero"`
	Label bool `json:"label,omitzero"` // a chip that says its field's name
	Lines int  `json:"lines,omitzero"` // the most lines text takes; 0: as many as it needs
	Right bool `json:"right,omitzero"`
}

// Names are the attributes and fields the card shows.
func (c Card) Names() []string {
	var out []string
	for _, line := range c {
		for _, e := range line {
			out = append(out, e.Name)
		}
	}
	return out
}

// Entry is the card's entry of an attribute or field, or nil.
func (c Card) Entry(name string) *CardEntry {
	for _, line := range c {
		for i := range line {
			if line[i].Name == name {
				return &line[i]
			}
		}
	}
	return nil
}

// CardOf is the card a board draws: its own, or else the project's. A board
// with show has none.
func (p *Project) CardOf(v *View) Card {
	switch {
	case v.Layout != BoardLayout || v.Show != nil:
		return nil
	case v.Card != nil:
		return v.Card
	}
	return p.Card
}

func (d *decoder) card(p *Project, path string, line int, v any) Card {
	o := d.decl(path, line, v, "card")
	if o == nil {
		return nil
	}
	card, problems := Card{}, len(d.problems)
	read := func(path string, line int, v any, want string) CardLine {
		e, ok := d.cardEntry(p, path, line, v, want)
		if !ok {
			return nil
		}
		if card.Entry(e.Name) != nil {
			d.addf(lineOf(v, line), path, "%q is on the card twice", e.Name)
		}
		return CardLine{e}
	}
	for i, el := range o.items() {
		at := index(path, i)
		switch kindOf(el) {
		case "divider":
			card = append(card, nil)
		case "row":
			row := d.object(at, o.line, el, "")
			items := row.items()
			if len(items) == 0 {
				row.errf("", "must have at least one entry")
			}
			n := len(card)
			card = append(card, nil)
			for j, x := range items {
				card[n] = append(card[n], read(index(at, j), row.line, x, "a name, h.text{...} or h.chip{...}")...)
			}
			row.done()
		default:
			card = append(card, read(at, o.line, el, "a name, h.text{...}, h.chip{...}, h.row{...} or h.divider"))
		}
	}
	if len(d.problems) == problems && card.Entry("title") == nil {
		o.errf("", "must show the title")
	}
	o.done()
	return card
}

func (d *decoder) cardEntry(p *Project, path string, line int, v any, want string) (CardEntry, bool) {
	e := CardEntry{}
	if name, ok := v.(string); ok {
		e.Name = name
	} else {
		kind := kindOf(v)
		if kind != "text" && kind != "chip" {
			d.addf(lineOf(v, line), path, "must be %s, got %s", want, describe(v))
			return e, false
		}
		o := d.object(path, line, v, "")
		line = o.line
		if !o.has("1") {
			o.errf("", "must start with the name of an attribute or field")
		}
		var ok bool
		if e.Name, ok = o.positional(); !ok {
			return e, false
		}
		if e.Chip = kind == "chip"; e.Chip {
			e.Icon, e.Label = o.icon(), o.boolean("label")
		} else if n := o.number("lines"); n != nil {
			if e.Lines = int(*n); *n < 1 || *n != math.Trunc(*n) {
				o.errf("lines", "must be a whole number of lines, 1 or more")
			}
		}
		switch align := o.str("align", false); align {
		case "", "left":
		case "right":
			e.Right = true
		default:
			o.errf("align", `must be "left" or "right", got %q`, align)
		}
		o.done()
	}
	if !slices.Contains(showable, e.Name) && p.Field(e.Name) == nil {
		d.addf(line, path, "no attribute or field named %q", e.Name)
		return e, false
	}
	return e, true
}
