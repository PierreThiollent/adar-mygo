package main

import (
	"strings"
)

// validateRemoteName reports invalid or duplicate names.
func validateRemoteName(value, current string, existing map[string]bool) string {
	v := strings.TrimSpace(value)
	if strings.Contains(v, "/") {
		return "Remote names cannot contain “/”"
	}
	if p := validateRefName(v); p != "" {
		return p
	}
	if v != current && existing[v] {
		return "A remote with this name already exists"
	}
	return ""
}
