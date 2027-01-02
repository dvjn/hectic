package engine

import (
	_ "embed"
	"encoding/json"
	"sync"
)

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
