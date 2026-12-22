package main

import (
	"encoding/json"
	"runtime"
)

// quoted is a path in a JSON file: Windows' have backslashes.
func quoted(path string) string {
	data, err := json.Marshal(path)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// rooted is a made-up absolute path on this system: Windows' start with a drive.
func rooted(path string) string {
	if runtime.GOOS == "windows" {
		return "C:" + path
	}
	return path
}
