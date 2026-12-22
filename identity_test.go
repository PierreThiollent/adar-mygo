package main

import (
	"strings"
	"testing"
)

// TestIdentityValidation covers identity validation.
func TestIdentityValidation(t *testing.T) {
	t.Run("requires a name and a plausible email", func(t *testing.T) {
		eq(t, "valid", validateIdentity("Jane Doe", "jane@example.com"), "")
		for _, tc := range []struct{ name, email, part string }{
			{"", "jane@example.com", "Name"}, {"Jane <x>", "jane@example.com", "cannot contain"}, {"Jane", "", "Email is required"}, {"Jane", "not-an-email", "valid email"}, {"Jane", "jane doe@x.com", "valid email"},
		} {
			eq(t, tc.part, strings.Contains(validateIdentity(tc.name, tc.email), tc.part), true)
		}
	})
	t.Run("describes config scopes", func(t *testing.T) {
		eq(t, "global", strings.Contains(scopeDescription("global"), "gitconfig"), true)
		eq(t, "none", strings.Contains(scopeDescription("none"), "no identity"), true)
	})
}
