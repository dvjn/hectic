package engine

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// Icon is what a config shows beside a name: a Lucide icon and its color. A
// color alone is a dot, and a name alone is gray.
type Icon struct {
	Name  string
	Color string
}

var (
	colors    = []string{"gray", "red", "orange", "green", "teal", "blue", "purple", "pink"}
	colorList = strings.Join(colors[:len(colors)-1], ", ") + " or " + colors[len(colors)-1]
)

// Known is the icon without a name Lucide lacks or a color there isn't.
func (i Icon) Known() Icon {
	if IconShapes(i.Name) == nil {
		i.Name = ""
	}
	if !slices.Contains(colors, i.Color) {
		i.Color = ""
	}
	return i
}

// MarshalText is how a page gets it: "bug", "bug:red", ":red" for a dot, or ""
// for none.
func (i Icon) MarshalText() ([]byte, error) {
	if i.Color == "" {
		return []byte(i.Name), nil
	}
	return []byte(i.Name + ":" + i.Color), nil
}

// Lucide's icons by name: an icon's shapes, or for a name it had before, its
// name now. `mise run build:icons` writes the file from lucide-react.
//
//go:embed icons.json
var iconFile []byte

var icons = sync.OnceValue(func() map[string]json.RawMessage {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(iconFile, &all); err != nil {
		panic(err)
	}
	return all
})

// IconShapes are the shapes that draw a Lucide icon, each a tag and its
// attributes, or nil when there's no icon by the name.
func IconShapes(name string) json.RawMessage {
	shapes := icons()[name]
	var now string
	if json.Unmarshal(shapes, &now) == nil {
		return icons()[now]
	}
	return shapes
}
