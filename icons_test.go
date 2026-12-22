package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// iconUses are the icon names the code writes literally: icon("x"), Icon: "x", icon: "x", and the first argument of
// the helpers that take one.
var iconUses = regexp.MustCompile(`(?:icon\(|[Ii]con: +|(?:ghostAction|searchButton|viewMessage|diffNote|edNotice|toolBusy|toolAction|toolActionIf|toolTool|diffAction)\((?:true, |false, )?)"([a-z0-9]+(?:-[a-z0-9]+)*)"`)

func TestEveryIconUsedIsEmbedded(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range iconUses.FindAllSubmatch(src, -1) {
			name := string(m[1])
			if _, err := iconFiles.Open("resources/icons/" + name + ".svg"); err != nil {
				t.Errorf("%s uses the icon %q, which is not in resources/icons", f, name)
			}
		}
	}
}

func TestThePalettesIconsAreEmbedded(t *testing.T) {
	names := []string{"arrow-left-right", "folder-clock", "file-warning", "file-diff", "git-branch", "cloud"}
	for _, name := range paletteGroupIcons {
		names = append(names, name)
	}
	for _, name := range names {
		if _, err := iconFiles.Open("resources/icons/" + name + ".svg"); err != nil {
			t.Errorf("the palette shows the icon %q, which is not in resources/icons", name)
		}
	}
}
