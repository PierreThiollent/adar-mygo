package main

// The lucide icons Adar shows (version 1.59.0, as the Electron version), by their lucide names.

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icons/*.svg
var iconFiles embed.FS

var (
	iconsMu sync.Mutex
	icons   = map[string]*ui.SVG{}
)

// icon is the lucide icon of that name, parsed once; an unknown name is a programming mistake.
func icon(name string) *ui.SVG {
	iconsMu.Lock()
	defer iconsMu.Unlock()
	if svg, ok := icons[name]; ok {
		return svg
	}
	data, err := iconFiles.ReadFile("resources/icons/" + name + ".svg")
	if err != nil {
		panic("no icon " + name)
	}
	svg := ui.MustParseSVG(data)
	icons[name] = svg
	return svg
}
