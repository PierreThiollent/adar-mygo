package main

import (
	"strings"
	"testing"
)

// TestValidateRemoteName covers validateRemoteName.
func TestValidateRemoteName(t *testing.T) {
	t.Run("accepts a new valid name and the unchanged name", func(t *testing.T) {
		existing := map[string]bool{"origin": true, "upstream": true}
		for _, name := range []string{"fork", "origin"} {
			eq(t, name, validateRemoteName(name, "origin", existing), "")
		}
	})
	t.Run("rejects duplicates, slashes and invalid ref names", func(t *testing.T) {
		existing := map[string]bool{"origin": true, "upstream": true}
		for name, part := range map[string]string{"upstream": "already exists", "a/b": "/", "bad name": "Spaces", "  ": "required"} {
			eq(t, name, strings.Contains(validateRemoteName(name, "origin", existing), part), true)
		}
	})
}
