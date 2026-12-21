package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
	"github.com/egoist/mygo"
)

func queueArgs(q *system.OpenRequests, args []string, cwd string) {
	for _, arg := range args {
		if path, ok := strings.CutPrefix(arg, "--open-repo="); ok && strings.TrimSpace(path) != "" {
			if !filepath.IsAbs(path) {
				path = filepath.Join(cwd, path)
			}
			q.Request(path)
			continue
		}
		for _, path := range shared.ParsePathArgs([]string{"adar", arg}) {
			if len(path) > 3 && path[0] == '/' && filepath.VolumeName(path[1:]) != "" {
				path = path[1:]
			}
			q.Request(path)
		}
	}
}

func focusAdar() {
	if windows := mygo.Windows(); len(windows) > 0 {
		w := windows[0]
		w.Restore()
		w.Show()
		w.Focus()
		mygo.App.Focus()
	}
}

func listenForOpens() *system.OpenRequests {
	q := new(system.OpenRequests)
	queueArgs(q, os.Args[1:], "")
	mygo.App.OnSecondInstance(func(args []string, cwd string) { queueArgs(q, args, cwd); focusAdar() })
	mygo.App.OnOpenFile(func(path string) { q.Request(path); focusAdar() })
	mygo.App.OnOpenURL(func(raw string) {
		if strings.HasPrefix(strings.ToLower(raw), "file:///") {
			queueArgs(q, []string{raw}, "")
			focusAdar()
		}
	})
	return q
}

func (a *app) takeOpens(q *system.OpenRequests, post func(func())) {
	push := func(path string) {
		post(func() {
			var kind shared.PathKind
			a.run(func() { kind, _ = a.b.PathKind(path) }, func() {
				switch kind {
				case shared.PathFolder:
					a.openRepo(path)
				case shared.PathMarkdown, shared.PathFile:
					a.openDocument(path)
				}
			})
		})
	}
	for _, path := range q.Take(push) {
		push(path)
	}
}
