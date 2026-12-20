package main

import (
	"io/fs"
	"strings"
	"testing"
)

func TestIcons(t *testing.T) {
	t.Run("parses every icon kept", func(t *testing.T) {
		entries, err := fs.ReadDir(iconFiles, "resources/icons")
		if err != nil || len(entries) == 0 {
			t.Fatalf("icons: %v", err)
		}
		for _, e := range entries {
			if icon(strings.TrimSuffix(e.Name(), ".svg")) == nil {
				t.Errorf("no icon %s", e.Name())
			}
		}
	})
}
