package main

// The command palette (src/renderer/src/components/palette/CommandPalette.tsx): Mod+P, a fuzzy search over the
// commands and what the repository in front offers — its tabs, branches, recent repositories, changes and
// conflicts.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Limits of the palette, as Electron's.
const (
	paletteMax        = 50
	paletteMaxFiles   = 20
	paletteFilesFirst = 5
	paletteRecentKey  = "adar.palette.recent"
	paletteRecentMax  = 8
)

// paletteEntry is something the palette runs.
type paletteEntry struct {
	id, label, group, detail string
	// detailIsPath writes the detail in monospace, its end kept when it is cut.
	detailIsPath bool
	shortcut     string
	icon         string
	run          func()
	// idle is the section the entry shows in while nothing is typed; "" hides it then.
	idle string
}

// paletteGroupOrder orders the commands' groups while nothing is typed.
var paletteGroupOrder = []commandGroup{groupRemote, groupBranch, groupStash, groupChanges, groupRepository, groupTerminal, groupView, groupApp}

// paletteGroupIcons are the icons of the commands' groups.
var paletteGroupIcons = map[commandGroup]string{
	groupRepository: "square-stack", groupBranch: "git-branch", groupRemote: "globe", groupStash: "archive",
	groupView: "eye", groupApp: "app-window", groupChanges: "git-commit-horizontal", groupTerminal: "square-terminal",
}

// recentCommands are the ids of the commands run last from the palette, the latest first.
func (a *app) recentCommands() []string {
	var ids []string
	if a.store == nil || json.Unmarshal([]byte(a.store.get(paletteRecentKey)), &ids) != nil {
		return nil
	}
	return ids
}

// rememberCommand puts a command first among the recent ones.
func (a *app) rememberCommand(id string) {
	ids := slices.DeleteFunc(a.recentCommands(), func(x string) bool { return x == id })
	ids = append([]string{id}, ids...)
	if data, err := json.Marshal(ids[:min(len(ids), paletteRecentMax)]); err == nil && a.store != nil {
		a.store.set(paletteRecentKey, string(data))
	}
}

// paletteEntries is what the palette can run, built as it opens.
func (a *app) paletteEntries() []paletteEntry {
	var out []paletteEntry
	var commands []command
	for _, c := range a.commands() {
		if c.id != "command-palette" && (c.when == nil || c.when()) {
			commands = append(commands, c)
		}
	}
	entry := func(c command, section string) paletteEntry {
		e := paletteEntry{id: "cmd:" + c.id, label: c.label, group: string(c.group), icon: paletteGroupIcons[c.group], idle: section}
		if c.shortcut != "" {
			e.shortcut = shortcutLabel(c.shortcut)
		}
		id := c.id
		e.run = func() {
			a.rememberCommand(id)
			a.runCommand(id)
		}
		return e
	}
	// While nothing is typed: the commands used last, the other tabs, then the commands by group.
	recent := map[string]bool{}
	for _, id := range a.recentCommands() {
		if i := slices.IndexFunc(commands, func(c command) bool { return c.id == id }); i >= 0 {
			out = append(out, entry(commands[i], "Recently used"))
			recent[id] = true
		}
	}
	home := a.info.Peek().HomeDir
	active := ui.Untrack(a.activeRepo)
	for _, t := range a.tabs.Peek() {
		if t.Path == active {
			continue
		}
		path := t.Path
		out = append(out, paletteEntry{id: "tab:" + path, label: "Switch to tab " + t.Info.Name, group: "Tab", detail: tildify(path, home), detailIsPath: true, icon: "arrow-left-right", idle: "Tabs", run: func() {
			a.active.Set(path)
			a.saveTabs()
		}})
	}
	rest := slices.DeleteFunc(slices.Clone(commands), func(c command) bool { return recent[c.id] })
	slices.SortStableFunc(rest, func(x, y command) int {
		return slices.Index(paletteGroupOrder, x.group) - slices.Index(paletteGroupOrder, y.group)
	})
	for _, c := range rest {
		out = append(out, entry(c, string(c.group)))
	}
	if active != "" {
		refs := a.refs.Peek()[active]
		for _, b := range refs.Branches {
			if b.IsHead {
				continue
			}
			name := b.Name
			e := paletteEntry{id: "branch:" + b.FullName, label: "Checkout " + name, group: "Branch", icon: "git-branch", run: func() { a.Checkout(active, name) }}
			if b.Upstream != "" {
				e.detail = "↔ " + b.Upstream
			}
			out = append(out, e)
		}
		for _, r := range refs.Remotes {
			if r.IsSymbolic {
				continue
			}
			ref := r
			out = append(out, paletteEntry{id: "remote:" + r.FullName, label: "Checkout " + r.Name, group: "Remote branch", icon: "cloud", run: func() { a.CheckoutRemote(active, ref) }})
		}
	}
	open := map[string]bool{}
	for _, t := range a.tabs.Peek() {
		open[t.Path] = true
	}
	for _, r := range a.recent.Peek() {
		if open[r.Path] {
			continue
		}
		path := r.Path
		out = append(out, paletteEntry{id: "recent:" + path, label: "Open recent " + r.Name, group: "Recent", detail: tildify(path, home), detailIsPath: true, icon: "folder-clock", run: func() { a.openRepo(path) }})
	}
	if st, ok := a.status.Peek()[active]; ok && active != "" {
		conflicted := map[string]bool{}
		for _, c := range st.Conflicted {
			conflicted[c.Path] = true
			path := c.Path
			out = append(out, paletteEntry{id: "conflict:" + path, label: "Resolve conflict " + path, group: "Conflict", detail: string(c.Kind), icon: "file-warning", run: func() {
				a.selectRow(active, selection{Kind: selectWip})
				a.OpenConflict(active, path)
			}})
		}
		diff := func(kind shared.DiffTargetKind, f shared.FileChange, detail string) {
			target := shared.DiffTarget{Kind: kind, Path: f.Path}
			out = append(out, paletteEntry{id: string(kind) + ":" + f.Path, label: "Open diff " + f.Path, group: "Changes", detail: detail, icon: "file-diff", run: func() {
				a.selectRow(active, selection{Kind: selectWip})
				a.openDiff(active, target)
			}})
		}
		for _, f := range st.Unstaged {
			if conflicted[f.Path] {
				continue
			}
			detail := "unstaged"
			if f.Status == shared.FileStatusUntracked {
				detail = "untracked"
			}
			diff(shared.DiffUnstaged, f, detail)
		}
		for _, f := range st.Staged {
			diff(shared.DiffStaged, f, "staged")
		}
	}
	return out
}

// paletteResults are the entries a query finds, best first; while nothing is typed, those with an idle section.
func (a *app) paletteResults(entries []paletteEntry, query, repo string, listing *shared.FileListing) []fuzzyResult[paletteEntry] {
	q := strings.TrimSpace(query)
	pool := entries
	if q == "" {
		pool = slices.DeleteFunc(slices.Clone(entries), func(e paletteEntry) bool { return e.idle == "" })
	}
	commands := fuzzyFilter(pool, q, func(e paletteEntry) string { return e.label }, paletteMax)
	if q == "" || listing == nil || repo == "" {
		return commands
	}
	lower := strings.ToLower(q)
	var strong, others []fuzzyResult[paletteEntry]
	for _, file := range findFiles(*listing, q, paletteMaxFiles) {
		cut := strings.LastIndexByte(file.path, '/') + 1
		name := file.path[cut:]
		entry := paletteEntry{id: "file:" + file.path, label: name, group: "File", detail: strings.TrimSuffix(file.path[:cut], "/"), detailIsPath: true, icon: "file-code-2", run: func() { a.editFile(repo, file.path) }}
		if file.ignored {
			entry.group = "Ignored file"
		}
		hit := fuzzyResult[paletteEntry]{item: entry, fuzzyHit: fuzzyHit{score: file.score, indexes: shiftIndexes(file.indexes, utf8.RuneCountInString(file.path[:cut]))}}
		if strings.HasPrefix(strings.ToLower(name), lower) {
			strong = append(strong, hit)
		} else {
			others = append(others, hit)
		}
	}
	if strings.ContainsAny(q, "./") {
		return slices.Concat(strong, others, commands)
	}
	n := min(len(strong), paletteFilesFirst)
	return slices.Concat(strong[:n], commands, strong[n:], others)
}

// paletteRow is a row of the palette's list: a section's title, or an entry.
type paletteRow struct {
	key, header string
	// index is the entry's among the results.
	index  int
	result fuzzyResult[paletteEntry]
}

// paletteRows are the rows of the results, with a section's title above its first entry while nothing is typed.
func paletteRows(results []fuzzyResult[paletteEntry], query string) []paletteRow {
	idle := strings.TrimSpace(query) == ""
	var rows []paletteRow
	section := ""
	for i, r := range results {
		if idle && r.item.idle != "" && r.item.idle != section {
			section = r.item.idle
			rows = append(rows, paletteRow{key: "h:" + section + strconv.Itoa(i), header: section})
		}
		rows = append(rows, paletteRow{key: r.item.id, index: i, result: r})
	}
	return rows
}

// kbd is a key as the palette's footer and rows show it.
func kbd(text string) {
	ui.Row().Style(s.NoShrink(true), s.Height(18), s.MinWidth(18), s.Padding(0, 5), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Background(tk.Bg3), s.BorderWidth(1), s.BorderColor(tk.BorderStrong)).Children(func() {
		ui.Text(text).Style(s.FontSize(10.5), s.Font(fontMono), s.TextColor(tk.Text1))
	})
}

// palette is the command palette, while it is open.
func (a *app) palette() {
	ui.DialogBase(a.paletteOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Justify(s.Start), s.Align(s.Center), s.PaddingTop(80))
		panel.Label("Command palette").Style(s.Width(620), s.MaxHeight(560), s.Direction(s.Vertical), s.Overflow(s.Clip), s.Background(tk.Bg2), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Radius(12), s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, 0.45)}))
		entries := ui.Untrack(a.paletteEntries)
		repo := ui.Untrack(a.activeRepo)
		listing := ui.NewSignal(a.paletteFiles[repo])
		if repo != "" {
			if a.paletteFiles == nil {
				a.paletteFiles = make(map[string]*shared.FileListing)
			}
			a.paletteLoad++
			load := a.paletteLoad
			var files shared.FileListing
			var err error
			a.run(func() { files, err = a.b.ListFiles(repo) }, func() {
				if err == nil && load == a.paletteLoad {
					a.paletteFiles[repo] = &files
					listing.Set(&files)
				}
			})
		}
		query := ui.NewSignal("")
		active := ui.NewSignal(0)
		results := ui.NewMemoFunc(func() []fuzzyResult[paletteEntry] { return a.paletteResults(entries, query.Get(), repo, listing.Get()) }, func(x, y []fuzzyResult[paletteEntry]) bool { return false })
		ui.Watch(query.Get, func(string, string) { active.Set(0) })
		runEntry := func(i int) {
			list := results.Peek()
			if i < 0 || i >= len(list) {
				return
			}
			e := list[i].item
			a.paletteOpen.Set(false)
			e.run()
		}
		move := func(by int, wrap bool) {
			n := len(results.Peek())
			if n == 0 {
				return
			}
			i := active.Peek() + by
			if wrap {
				i = (i%n + n) % n
			} else {
				i = max(0, min(n-1, i))
			}
			active.Set(i)
		}
		ui.Shortcut(0, ui.KeyDown, func() { move(1, true) })
		ui.Shortcut(0, ui.KeyUp, func() { move(-1, true) })
		ui.Shortcut(0, ui.KeyPageDown, func() { move(8, false) })
		ui.Shortcut(0, ui.KeyPageUp, func() { move(-8, false) })
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Height(48), s.NoShrink(true), s.Padding(0, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
			ui.Icon(icon("search")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Text2))
			in := ui.TextInput(query).Placeholder("Type a command, branch or repository…").OnSubmit(func() { runEntry(active.Peek()) })
			in.Label("Command").Style(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0), s.FontSize(15), s.TextColor(tk.Text0))
			in.Focus()
		})
		rows := ui.NewMemoFunc(func() []paletteRow { return paletteRows(results.Get(), query.Get()) }, func(x, y []paletteRow) bool { return false })
		ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
			ui.Text("Nothing by that name").Style(s.Padding(24, 12), s.Width(s.Fill), s.TextAlign(s.Center), s.TextColor(tk.Text2), s.FontSize(fsSM))
		}, func() {
			ui.List(rows, func(r paletteRow) string { return r.key }, func(r paletteRow, _ ui.ListRow) {
				if r.header != "" {
					ui.Text(upper(r.header)).Style(s.Padding(8, 10, 4, 10), s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(0.5), s.TextColor(tk.Text2))
					return
				}
				a.paletteItem(r, active, query, runEntry)
			}).Style(s.Grow(1), s.MinHeight(0), s.MaxHeight(440), s.Width(s.Fill), s.Padding(4, 6, 6, 6))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(14), s.NoShrink(true), s.Padding(6, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border), s.FontSize(fsXS), s.TextColor(tk.Text2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() { kbd("↑"); kbd("↓"); ui.Text("navigate").Style(s.MarginStart(3)) })
			ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() { kbd("↵"); ui.Text("run").Style(s.MarginStart(3)) })
			ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() { kbd("esc"); ui.Text("close").Style(s.MarginStart(3)) })
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string {
				n := len(results.Get())
				if n >= paletteMax {
					return strconv.Itoa(paletteMax) + "+ results"
				}
				return pluralize(n, "result", "results")
			})
		})
	})
}

// paletteItem is an entry of the palette's list.
func (a *app) paletteItem(r paletteRow, active *ui.Signal[int], query *ui.Signal[string], runEntry func(int)) {
	e := r.result.item
	on := func() bool { return active.Get() == r.index }
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinHeight(32), s.Padding(4, 10), s.Radius(radius), s.Width(s.Fill), s.TextColor(tk.Text0), s.Dynamic(func() s.Attr {
		if on() {
			return s.Of(s.Background(tk.AccentSoft), s.Shadow(s.BoxShadow{X: 2, Color: tk.Accent, Inset: true}))
		}
		return s.Of()
	})).OnHover(func(in bool) {
		if in && !on() {
			active.Set(r.index)
		}
	}).OnClick(func() { runEntry(r.index) }).Children(func() {
		ui.Icon(icon(e.icon)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.MarginX(1), s.Dynamic(func() s.Attr {
			if on() {
				return s.TextColor(tk.Accent)
			}
			return s.TextColor(tk.Text2)
		}))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Baseline)).Children(func() {
			var spans []ui.Span
			for _, seg := range highlightSegments(e.label, r.result.indexes) {
				span := ui.Span{Text: seg.text}
				if seg.match {
					span.Style = s.Of(s.TextColor(tk.Accent), s.FontWeight(s.Bold))
				}
				spans = append(spans, span)
			}
			ui.RichText(func() { ui.Spans(spans) }).Style(s.MinWidth(0), s.Shrink(1), s.MaxLines(1))
			if e.detail != "" {
				look := s.Of(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontSize(fsXS), s.TextColor(tk.Text3))
				if e.detailIsPath {
					look = s.Of(look, s.Font(fontMono), s.FontSize(10.5))
				}
				ui.Text(e.detail).Style(look)
			}
		})
		if strings.TrimSpace(ui.Untrack(query.Get)) != "" {
			ui.Text(e.group).Style(s.NoShrink(true), s.Padding(1, 7), s.Radius(9), s.Background(tk.Bg4), s.TextColor(tk.Text2), s.FontSize(10), s.FontWeight(s.Semibold))
		}
		if e.shortcut != "" {
			kbd(e.shortcut)
		}
	})
}
