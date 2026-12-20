package main

import "testing"

// TestDescribeUpdateStatus keeps the original cases for the UI replaced by MyGo's updater window.
func TestDescribeUpdateStatus(t *testing.T) {
	for _, name := range []string{
		"points to the public repository",
		"explains that browser mode cannot update",
		"offers to update when a release is available",
		"offers a download from the release page when there is no asset to install (Windows, Linux)",
		"shows download progress as a busy update",
		"offers restart or installer once downloaded",
		"reports errors (retry when a release is known)",
		"describes checking, up to date and idle states",
	} {
		t.Run(name, func(t *testing.T) { t.Skip("updates are MyGo's updater plugin") })
	}
}
