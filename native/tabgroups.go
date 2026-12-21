package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// openGroup opens the saved paths, not the neighbours of whichever tab is active during a status read.
func (a *app) openGroup(id string) {
	for _, g := range a.groupsPeek() {
		if g.ID == id {
			a.openMembers(id, g.Name, g.Repos)
			return
		}
	}
}

func (a *app) openMembers(id, name string, paths []string) {
	var opened, missing []string
	var next func()
	next = func() {
		for len(paths) > 0 {
			p := paths[0]
			paths = paths[1:]
			if a.repoTab(p) != nil {
				opened = append(opened, p)
				continue
			}
			var info shared.RepoInfo
			var err error
			a.run(func() { info, err = a.b.OpenRepo(p) }, func() {
				switch {
				case codeOfErr(err) == shared.CodeNotFound || codeOfErr(err) == shared.CodeNotARepo:
					missing = append(missing, p)
				case err != nil:
					a.toastError(err)
				case strings.HasPrefix(p, info.Path+string(filepath.Separator)):
					// An enclosing repository is not a replacement for a missing member.
					missing = append(missing, p)
				default:
					if info.Path != p && id != "" && groupOf(a.groupsPeek(), info.Path) == nil {
						groups := withMembership(a.groupsPeek(), info.Path, id)
						a.saveGroups(withMembership(groups, p, ""))
					}
					if !slices.Contains(opened, info.Path) {
						opened = append(opened, info.Path)
					}
					a.showTab(info)
					a.loadStatus(info.Path)
				}
				next()
			})
			return
		}
		groups := a.groupsPeek()
		if id == "" && len(opened) > 1 {
			for _, p := range opened {
				groups = withMembership(groups, p, "")
			}
			groups = append(groups, &shared.TabGroup{ID: newGroupID(), Name: name, Color: shared.GroupColor(nextGroupColor(groups)), Repos: opened})
		} else {
			for _, g := range groups {
				if g.ID == id {
					g.Collapsed = false
				}
			}
		}
		a.saveGroups(groups)
		if len(opened) > 0 {
			a.active.Set(opened[0])
		}
		a.arrangeTabs()
		var order []string
		for _, tab := range a.tabs.Peek() {
			order = append(order, tab.Path)
		}
		a.saveGroups(syncGroupOrder(groups, order))
		a.refreshRecent()
		if len(missing) > 0 {
			a.toastWarning("Repositories not found: " + strings.Join(missing, ", "))
		}
	}
	next()
}

func (a *app) openFolderOfRepos(dir string, found []shared.FoundRepo) {
	folder := parentFolder(found[0].Path)
	if saved := groupForFolder(a.groupsPeek(), folder); saved != nil {
		a.openGroup(saved.ID)
		return
	}
	name := folderName(folder)
	var paths, names []string
	for _, r := range found {
		paths = append(paths, r.Path)
		names = append(names, r.Name)
	}
	label := "Open them as the group “" + name + "”"
	if len(found) == 1 {
		label = "Open " + found[0].Name
	}
	q := &question{title: name + " is not a Git repository", message: "It contains: " + strings.Join(names, ", "), choices: []string{label, "Initialize a repository here"}, confirm: "Continue"}
	q.onConfirm = func(choice string) {
		if choice == label {
			a.openMembers("", name, paths)
			return
		}
		if choice != q.choices[1] {
			return
		}
		var info shared.RepoInfo
		var err error
		a.run(func() { info, err = a.b.InitRepo(dir, shared.InitRepoOptions{}) }, func() {
			if err != nil {
				a.toastError(err)
				return
			}
			a.showTab(info)
			a.refreshRecent()
		})
	}
	a.ask(q)
}

// indexedTab identifies a repository in the original tab strip.
type indexedTab struct {
	path  string
	index int
}

// tabSegment is either one tab or a run of tabs in a group.
type tabSegment struct {
	tab   indexedTab
	group *shared.TabGroup
	tabs  []indexedTab
}

// tabPlacement describes the new index and optional group after a drop.
type tabPlacement struct {
	to      int
	groupID string
}

// suggestedGroup names a folder and its open repositories.
type suggestedGroup struct {
	folder, name string
	paths        []string
}

// arrangeTabs brings group members together, preserving the slice when possible.
func arrangeTabs(tabs []string, groups []*shared.TabGroup) []string {
	out := make([]string, 0, len(tabs))
	placed := map[string]bool{}
	for _, t := range tabs {
		if placed[t] {
			continue
		}
		run := []string{t}
		if g := groupOf(groups, t); g != nil {
			run = run[:0]
			for _, x := range tabs {
				if groupOf(groups, x) == g {
					run = append(run, x)
				}
			}
		}
		for _, x := range run {
			out = append(out, x)
			placed[x] = true
		}
	}
	if slices.Equal(out, tabs) {
		return tabs
	}
	return out
}

// groupOf is the group path belongs to, nil for none.
func groupOf(groups []*shared.TabGroup, path string) *shared.TabGroup {
	for _, g := range groups {
		if slices.Contains(g.Repos, path) {
			return g
		}
	}
	return nil
}

// syncGroupOrder orders open members first, preserving unchanged groups.
func syncGroupOrder(groups []*shared.TabGroup, tabs []string) []*shared.TabGroup {
	out := make([]*shared.TabGroup, len(groups))
	for i, g := range groups {
		var repos []string
		for _, t := range tabs {
			if slices.Contains(g.Repos, t) {
				repos = append(repos, t)
			}
		}
		for _, p := range g.Repos {
			if !slices.Contains(repos, p) {
				repos = append(repos, p)
			}
		}
		if slices.Equal(repos, g.Repos) {
			out[i] = g
			continue
		}
		moved := *g
		moved.Repos = repos
		out[i] = &moved
	}
	return out
}

// tabSegments partitions an arranged strip into runs.
func tabSegments(tabs []string, groups []*shared.TabGroup) []tabSegment {
	var out []tabSegment
	for i, t := range tabs {
		g := groupOf(groups, t)
		it := indexedTab{path: t, index: i}
		switch {
		case g == nil:
			out = append(out, tabSegment{tab: it})
		case len(out) > 0 && out[len(out)-1].group != nil && out[len(out)-1].group.ID == g.ID:
			out[len(out)-1].tabs = append(out[len(out)-1].tabs, it)
		default:
			out = append(out, tabSegment{group: g, tabs: []indexedTab{it}})
		}
	}
	return out
}

// dropPlacement resolves group boundaries, including collapsed groups.
func dropPlacement(tabs []string, groups []*shared.TabGroup, from, over int, after bool, activePath string) tabPlacement {
	splice := func(insertion int) int {
		if insertion > from {
			return insertion - 1
		}
		return insertion
	}
	insertion := over
	if after {
		insertion++
	}
	to := splice(insertion)
	if from < 0 || from >= len(tabs) || over < 0 || over >= len(tabs) {
		return tabPlacement{to: to}
	}
	g := groupOf(groups, tabs[over])
	if g == nil {
		return tabPlacement{to: to}
	}
	if d := groupOf(groups, tabs[from]); d != nil && d.ID == g.ID {
		return tabPlacement{to: to, groupID: g.ID}
	}
	var members, visible []int
	for i, t := range tabs {
		if m := groupOf(groups, t); m != nil && m.ID == g.ID {
			members = append(members, i)
			if !g.Collapsed || t == activePath {
				visible = append(visible, i)
			}
		}
	}
	onEdge := len(visible) > 0 && (!after && over == visible[0] || after && over == visible[len(visible)-1])
	if !onEdge {
		return tabPlacement{to: to, groupID: g.ID}
	}
	// Outside the whole run, hidden members included.
	if after {
		return tabPlacement{to: splice(members[len(members)-1] + 1)}
	}
	return tabPlacement{to: splice(members[0])}
}

// moveGroupTabs moves a complete run without splitting another group.
func moveGroupTabs(tabs []string, groups []*shared.TabGroup, groupID string, over int, after bool) []string {
	var g *shared.TabGroup
	for _, x := range groups {
		if x.ID == groupID {
			g = x
		}
	}
	if g == nil || over < 0 || over >= len(tabs) || slices.Contains(g.Repos, tabs[over]) {
		return tabs
	}
	var moving, rest []string
	for _, t := range tabs {
		if slices.Contains(g.Repos, t) {
			moving = append(moving, t)
		} else {
			rest = append(rest, t)
		}
	}
	if len(moving) == 0 {
		return tabs
	}
	target := tabs[over]
	run := []string{target}
	if tgroup := groupOf(groups, target); tgroup != nil {
		run = run[:0]
		for _, t := range tabs {
			if slices.Contains(tgroup.Repos, t) {
				run = append(run, t)
			}
		}
	}
	at := slices.Index(rest, run[0])
	if after {
		at = slices.Index(rest, run[len(run)-1]) + 1
	}
	out := slices.Concat(rest[:at], moving, rest[at:])
	if slices.Equal(out, tabs) {
		return tabs
	}
	return out
}

// withMembership assigns path to a group or removes it for an empty ID.
func withMembership(groups []*shared.TabGroup, path, groupID string) []*shared.TabGroup {
	var out []*shared.TabGroup
	for _, g := range groups {
		has := slices.Contains(g.Repos, path)
		next := g
		switch {
		case g.ID == groupID && !has:
			c := *g
			c.Repos = append(slices.Clone(g.Repos), path)
			next = &c
		case g.ID != groupID && has:
			c := *g
			c.Repos = slices.DeleteFunc(slices.Clone(g.Repos), func(p string) bool { return p == path })
			next = &c
		}
		if len(next.Repos) > 0 {
			out = append(out, next)
		}
	}
	return out
}

// nextGroupColor selects a Basoa palette entry.
func nextGroupColor(groups []*shared.TabGroup) shared.TabGroupColor {
	used := map[shared.GroupColor]bool{}
	for _, g := range groups {
		used[g.Color] = true
	}
	for _, c := range shared.TabGroupColors {
		if c != shared.TabGroupColorMist && !used[shared.GroupColor(c)] {
			return c
		}
	}
	return shared.TabGroupColors[len(groups)%(len(shared.TabGroupColors)-1)]
}

// parentFolder returns the enclosing folder without a trailing separator.
func parentFolder(path string) string {
	trimmed := strings.TrimRight(path, "\\/")
	if i := strings.LastIndexAny(trimmed, "\\/"); i > 0 {
		return trimmed[:i]
	}
	return ""
}

// folderName returns the last folder component.
func folderName(path string) string {
	trimmed := strings.TrimRight(path, "\\/")
	return trimmed[strings.LastIndexAny(trimmed, "\\/")+1:]
}

// groupSuggestion finds open siblings outside the home directory.
func groupSuggestion(tabs []string, groups []*shared.TabGroup, path, homeDir string) *suggestedGroup {
	folder := parentFolder(path)
	if folder == "" || homeDir != "" && folder == strings.TrimRight(homeDir, "\\/") || groupOf(groups, path) != nil {
		return nil
	}
	var paths []string
	for _, p := range tabs {
		if parentFolder(p) == folder && groupOf(groups, p) == nil {
			paths = append(paths, p)
		}
	}
	if len(paths) < 2 || !slices.Contains(paths, path) {
		return nil
	}
	return &suggestedGroup{folder: folder, name: folderName(folder), paths: paths}
}

// groupForFolder finds the saved group for a folder.
func groupForFolder(groups []*shared.TabGroup, folder string) *shared.TabGroup {
	f := strings.TrimRight(folder, "\\/")
	for _, g := range groups {
		if len(g.Repos) > 0 && !slices.ContainsFunc(g.Repos, func(p string) bool { return parentFolder(p) != f }) {
			return g
		}
	}
	return nil
}
