package main

import "testing"

func TestValidateRefName(t *testing.T) {
	for name, want := range map[string]string{
		"feature/login": "",
		" ":             "Name is required",
		"a b":           "Spaces are not allowed",
		"a~b":           "Contains invalid characters (~ ^ : ? * [ \\)",
		"a..b":          `".." is not allowed`,
		"a@{b":          `"@{" is not allowed`,
		"a//b":          `Invalid use of "/"`,
		"a.lock":        `Cannot end with "." or ".lock"`,
		"-a":            `Cannot start with "-"`,
		"@":             `"@" is not a valid name`,
		"a/.b":          `Components cannot start with "."`,
	} {
		eq(t, name, validateRefName(name), want)
	}
}
