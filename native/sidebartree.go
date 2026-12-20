package main

import (
	"slices"
	"strconv"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// sectionID identifies a top-level sidebar section.
type sectionID string

const (
	sectionLocal      sectionID = "local"
	sectionRemote     sectionID = "remote"
	sectionPulls      sectionID = "pulls"
	sectionWorktrees  sectionID = "worktrees"
	sectionTags       sectionID = "tags"
	sectionStashes    sectionID = "stashes"
	sectionSubmodules sectionID = "submodules"
)

// sidebarKind distinguishes sidebar containers, leaves and informational rows.
type sidebarKind string

const (
	sidebarKindSection    sidebarKind = "section"
	sidebarKindFolder     sidebarKind = "folder"
	sidebarKindRemote     sidebarKind = "remote"
	sidebarKindHint       sidebarKind = "hint"
	sidebarKindRef        sidebarKind = "ref"
	sidebarKindHead       sidebarKind = "head"
	sidebarKindStash      sidebarKind = "stash"
	sidebarKindSubmodule  sidebarKind = "submodule"
	sidebarKindPull       sidebarKind = "pull"
	sidebarKindPullPrompt sidebarKind = "pull-prompt"
	sidebarKindWorktree   sidebarKind = "worktree"
)

// sidebarNode is a section, a container or a searchable leaf. Sections and
// containers share children so ref collection can walk either kind.
type sidebarNode struct {
	kind                   sidebarKind
	key, label, search     string
	id, section            sectionID
	title, hint            string
	total                  int
	children               []sidebarNode
	name, path, url        string
	leafCount              int
	containsHead, detached bool
	sha                    *string
	ref                    *shared.Ref
	stash                  *shared.Stash
	submodule              *shared.Submodule
	pull, merged           *shared.PullRequest
	worktree               *shared.Worktree
}

// sidebarRow is one visible section, container, leaf or hint.
type sidebarRow struct {
	kind             sidebarKind
	key, title, text string
	id, section      sectionID
	node             sidebarNode
	count, depth     int
	expanded         bool
}

// flattenOptions separates saved choices from temporary filter overrides.
type flattenOptions struct {
	filter            string
	collapsedSections map[sectionID]bool
	folders           folderChoices
	filterCollapsed   map[string]bool
}

// sectionKey identifies a section row.
func sectionKey(id sectionID) string { return "s:" + string(id) }

// remoteKey identifies a remote row.
func remoteKey(name string) string { return "r:" + name }

// folderKey identifies a nested folder.
func folderKey(section sectionID, path string) string { return "f:" + string(section) + ":" + path }

// naturalCompare compares names numerically with a stable case tie-breaker.
func naturalCompare(a, b string) int { return gitrun.CompareNatural(a, b) }

// buildTree builds sidebar sections from repository data.
func buildTree(refs shared.RefsResult, remotes []shared.RemoteInfo, pulls *sidebarPulls, worktrees *sidebarWorktrees) []sidebarNode {
	var sections []sidebarNode
	// LOCAL, with a row for a detached HEAD or an unborn branch.
	local := groupRefs(refs.Branches, func(r shared.Ref) string { return r.Name }, sectionLocal, "")
	head := refs.Head
	switch {
	case head.Detached && head.SHA != nil:
		sha := *head.SHA
		local = append([]sidebarNode{{kind: sidebarKindHead, key: "head", label: "HEAD (detached at " + sha[:min(7, len(sha))] + ")", sha: &sha, detached: true, search: strings.ToLower("head " + sha)}}, local...)
	case head.Unborn && head.Branch != nil && !slices.ContainsFunc(refs.Branches, func(b shared.Ref) bool { return b.Name == *head.Branch }):
		local = append([]sidebarNode{{kind: sidebarKindHead, key: "head", label: *head.Branch + " (no commits yet)", search: strings.ToLower(*head.Branch)}}, local...)
	}
	sections = append(sections, sidebarNode{kind: sidebarKindSection, id: sectionLocal, key: sectionKey(sectionLocal), title: sectionTitles[sectionLocal], children: local, total: len(refs.Branches)})
	// REMOTE: a node per remote, configured or seen in the refs.
	byRemote := map[string][]shared.Ref{}
	urls := map[string]string{}
	var names []string
	for _, r := range remotes {
		if _, ok := byRemote[r.Name]; !ok {
			names = append(names, r.Name)
		}
		byRemote[r.Name] = []shared.Ref{}
		urls[r.Name] = r.FetchURL
		if urls[r.Name] == "" {
			urls[r.Name] = r.PushURL
		}
	}
	remoteTotal := 0
	for _, r := range refs.Remotes {
		if r.IsSymbolic {
			continue
		}
		name := sidebarRemoteOf(r)
		if _, ok := byRemote[name]; !ok {
			names = append(names, name)
		}
		byRemote[name] = append(byRemote[name], r)
		remoteTotal++
	}
	slices.SortFunc(names, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == "origin":
			return -1
		case b == "origin":
			return 1
		}
		return naturalCompare(a, b)
	})
	var remoteNodes []sidebarNode
	for _, name := range names {
		list := byRemote[name]
		remoteNodes = append(remoteNodes, sidebarNode{kind: sidebarKindRemote, key: remoteKey(name), label: name, name: name, url: urls[name], children: groupRefs(list, branchPathInRemote, sectionRemote, name+"/"), leafCount: len(list)})
	}
	sections = append(sections, sidebarNode{kind: sidebarKindSection, id: sectionRemote, key: sectionKey(sectionRemote), title: sectionTitles[sectionRemote], children: remoteNodes, total: remoteTotal})
	if pulls != nil {
		sections = append(sections, pullsSection(*pulls))
	}
	if worktrees != nil {
		var children []sidebarNode
		if len(worktrees.list) > 1 {
			for _, w := range worktrees.list {
				w := w
				node := sidebarNode{kind: sidebarKindWorktree, key: "wt:" + w.Path, label: w.Name, worktree: &w}
				branch := ""
				if w.Branch != nil {
					branch = *w.Branch
					if pr, ok := worktrees.merged[branch]; ok && !w.IsMain && !w.IsCurrent {
						node.merged = &pr
					}
				}
				node.search = strings.ToLower(w.Name + " " + branch + " " + w.Path)
				children = append(children, node)
			}
		}
		sections = append(sections, sidebarNode{kind: sidebarKindSection, id: sectionWorktrees, key: sectionKey(sectionWorktrees), title: sectionTitles[sectionWorktrees], children: children, total: len(children)})
	}
	// TAGS, flat, in natural order.
	var tags []sidebarNode
	for _, t := range refs.Tags {
		t := t
		tags = append(tags, sidebarNode{kind: sidebarKindRef, key: t.FullName, label: t.Name, ref: &t, search: strings.ToLower(t.Name)})
	}
	slices.SortStableFunc(tags, func(a, b sidebarNode) int { return naturalCompare(a.label, b.label) })
	sections = append(sections, sidebarNode{kind: sidebarKindSection, id: sectionTags, key: sectionKey(sectionTags), title: sectionTitles[sectionTags], children: tags, total: len(tags)})
	// STASHES, newest first.
	stashList := slices.Clone(refs.Stashes)
	slices.SortStableFunc(stashList, func(a, b shared.Stash) int { return a.Index - b.Index })
	var stashes []sidebarNode
	for _, st := range stashList {
		st := st
		label := st.Message
		if label == "" {
			label = st.Ref
		}
		stashes = append(stashes, sidebarNode{kind: sidebarKindStash, key: "stash:" + st.SHA, label: label, stash: &st, search: strings.ToLower(st.Message + " " + st.Ref + " " + st.Branch)})
	}
	sections = append(sections, sidebarNode{kind: sidebarKindSection, id: sectionStashes, key: sectionKey(sectionStashes), title: sectionTitles[sectionStashes], children: stashes, total: len(stashes)})
	// SUBMODULES, only when there are some.
	if len(refs.Submodules) > 0 {
		var subs []sidebarNode
		for _, sm := range refs.Submodules {
			sm := sm
			subs = append(subs, sidebarNode{kind: sidebarKindSubmodule, key: "sub:" + sm.Path, label: sm.Path, submodule: &sm, search: strings.ToLower(sm.Path + " " + sm.URL)})
		}
		slices.SortStableFunc(subs, func(a, b sidebarNode) int { return naturalCompare(a.label, b.label) })
		sections = append(sections, sidebarNode{kind: sidebarKindSection, id: sectionSubmodules, key: sectionKey(sectionSubmodules), title: sectionTitles[sectionSubmodules], children: subs, total: len(subs)})
	}
	return sections
}

// sectionTitles are the sections' titles.
var sectionTitles = map[sectionID]string{
	sectionLocal: "Local", sectionWorktrees: "Worktrees", sectionRemote: "Remote", sectionPulls: "Pull requests",
	sectionTags: "Tags", sectionStashes: "Stashes", sectionSubmodules: "Submodules",
}

// emptyHints say what an empty section lacks.
var emptyHints = map[sectionID]string{
	sectionLocal: "No local branches", sectionWorktrees: "No other worktrees", sectionRemote: "No remotes",
	sectionPulls: "No open pull requests", sectionTags: "No tags", sectionStashes: "No stashes", sectionSubmodules: "No submodules",
}

// lastSegment is a path's last part.
func lastSegment(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

// groupRefs groups refs into folders by "/" in pathOf(ref); prefix namespaces the folders' keys ("origin/").
func groupRefs(refs []shared.Ref, pathOf func(shared.Ref) string, section sectionID, prefix string) []sidebarNode {
	// Folders are built as pointers, then copied out once filled.
	type folder struct {
		node     sidebarNode
		children []any // *folder or sidebarNode
	}
	var root []any
	folders := map[string]*folder{}
	var folderFor func(p string) *folder
	folderFor = func(p string) *folder {
		if f, ok := folders[p]; ok {
			return f
		}
		f := &folder{node: sidebarNode{kind: sidebarKindFolder, key: folderKey(section, prefix+p), label: lastSegment(p), path: p, section: section}}
		folders[p] = f
		if i := strings.LastIndex(p, "/"); i >= 0 {
			parent := folderFor(p[:i])
			parent.children = append(parent.children, f)
		} else {
			root = append(root, f)
		}
		return f
	}
	for _, r := range refs {
		r := r
		p := pathOf(r)
		leaf := sidebarNode{kind: sidebarKindRef, key: r.FullName, label: lastSegment(p), ref: &r, search: strings.ToLower(r.Name)}
		slash := strings.LastIndex(p, "/")
		if slash <= 0 || slash == len(p)-1 {
			root = append(root, leaf)
			continue
		}
		dir := p[:slash]
		f := folderFor(dir)
		f.children = append(f.children, leaf)
		for d := dir; d != ""; {
			folders[d].node.leafCount++
			if r.IsHead {
				folders[d].node.containsHead = true
			}
			if i := strings.LastIndex(d, "/"); i >= 0 {
				d = d[:i]
			} else {
				d = ""
			}
		}
	}
	var build func(items []any) []sidebarNode
	build = func(items []any) []sidebarNode {
		out := []sidebarNode{}
		for _, it := range items {
			switch v := it.(type) {
			case *folder:
				n := v.node
				n.children = build(v.children)
				out = append(out, n)
			case sidebarNode:
				out = append(out, v)
			}
		}
		// Folders first, then by name.
		slices.SortStableFunc(out, func(a, b sidebarNode) int {
			fa, fb := a.kind != sidebarKindFolder, b.kind != sidebarKindFolder
			if fa != fb {
				if fa {
					return 1
				}
				return -1
			}
			return naturalCompare(a.label, b.label)
		})
		return out
	}
	return build(root)
}

// sidebarRemoteOf is the remote of a remote-tracking ref ("origin" for "origin/main").
func sidebarRemoteOf(r shared.Ref) string {
	if r.Remote != "" {
		return r.Remote
	}
	name, _, _ := strings.Cut(r.Name, "/")
	return name
}

// branchPathInRemote is a remote branch's name within its remote.
func branchPathInRemote(r shared.Ref) string {
	remote := sidebarRemoteOf(r)
	if strings.HasPrefix(r.Name, remote+"/") {
		return r.Name[len(remote)+1:]
	}
	return r.Name
}

// pullsSection is the pull requests' section: a prompt while they are off, loading, an error, or the list.
func pullsSection(in sidebarPulls) sidebarNode {
	title := in.title
	if title == "" {
		title = sectionTitles[sectionPulls]
	}
	base := sidebarNode{kind: sidebarKindSection, id: sectionPulls, key: sectionKey(sectionPulls), title: title}
	switch in.state {
	case "off":
		base.children = []sidebarNode{{kind: sidebarKindPullPrompt, key: "pull-prompt", label: "Show " + strings.ToLower(title) + " from " + in.provider + "…"}}
	case "loading":
		base.hint = "Loading…"
	case "error":
		base.hint = in.message
	case "on":
		for _, pr := range in.pulls {
			pr := pr
			author := ""
			if pr.AuthorName != nil {
				author = *pr.AuthorName
			}
			base.children = append(base.children, sidebarNode{kind: sidebarKindPull, key: "pull:" + strconv.Itoa(pr.Number), label: pr.Title, pull: &pr, search: strings.ToLower(pullRef(pr) + " " + pr.Title + " " + pr.HeadRef + " " + pr.Author + " " + author)})
		}
		base.total = len(base.children)
		if in.title != "" {
			base.hint = "No open " + strings.ToLower(title)
		}
	}
	return base
}

// flattenTree filters and expands sections into visible rows.
func flattenTree(sections []sidebarNode, opts flattenOptions) []sidebarRow {
	q := strings.ToLower(strings.TrimSpace(opts.filter))
	var rows []sidebarRow
	for _, s := range sections {
		ctx := flattenCtx{q: q, folders: opts.folders, filterCollapsed: opts.filterCollapsed, section: s.id}
		if q != "" {
			var inner []sidebarRow
			n := emitRows(s.children, 1, ctx, &inner)
			if len(inner) == 0 {
				continue
			}
			expanded := !opts.filterCollapsed[s.key]
			rows = append(rows, sidebarRow{kind: sidebarKindSection, key: s.key, id: s.id, title: s.title, count: n, expanded: expanded, node: s})
			if expanded {
				rows = append(rows, inner...)
			}
			continue
		}
		expanded := !opts.collapsedSections[s.id]
		rows = append(rows, sidebarRow{kind: sidebarKindSection, key: s.key, id: s.id, title: s.title, count: s.total, expanded: expanded, node: s})
		if !expanded {
			continue
		}
		if len(s.children) > 0 {
			emitRows(s.children, 1, ctx, &rows)
			continue
		}
		hint := s.hint
		if hint == "" {
			hint = emptyHints[s.id]
		}
		rows = append(rows, sidebarRow{kind: sidebarKindHint, key: "hint:" + s.key, text: hint, depth: 1})
	}
	return rows
}

// flattenCtx is what emitRows reads.
type flattenCtx struct {
	q               string
	folders         folderChoices
	filterCollapsed map[string]bool
	section         sectionID
}

// isContainerExpanded says whether a folder or remote is open: the user's choice, else remotes open and folders
// closed unless they hold the checked-out branch.
func isContainerExpanded(node sidebarNode, folders folderChoices) bool {
	for i := len(folders) - 1; i >= 0; i-- {
		if folders[i].key == node.key {
			return folders[i].expanded
		}
	}
	return node.kind == sidebarKindRemote || node.containsHead
}

// emitRows appends the visible rows of nodes and returns how many leaves they count.
func emitRows(nodes []sidebarNode, depth int, ctx flattenCtx, out *[]sidebarRow) int {
	count := 0
	for _, node := range nodes {
		switch node.kind {
		case sidebarKindFolder, sidebarKindRemote:
			if ctx.q != "" {
				var inner []sidebarRow
				n := emitRows(node.children, depth+1, ctx, &inner)
				nameMatch := node.kind == sidebarKindRemote && strings.Contains(strings.ToLower(node.name), ctx.q)
				if n == 0 && !nameMatch {
					continue
				}
				expanded := !ctx.filterCollapsed[node.key]
				*out = append(*out, sidebarRow{kind: node.kind, key: node.key, node: node, count: n, expanded: expanded, depth: depth})
				if expanded {
					*out = append(*out, inner...)
				}
				count += n
				continue
			}
			expanded := isContainerExpanded(node, ctx.folders)
			*out = append(*out, sidebarRow{kind: node.kind, key: node.key, node: node, count: node.leafCount, expanded: expanded, depth: depth})
			if expanded {
				if len(node.children) > 0 {
					emitRows(node.children, depth+1, ctx, out)
				} else if node.kind == sidebarKindRemote {
					*out = append(*out, sidebarRow{kind: sidebarKindHint, key: "hint:" + node.key, text: "No branches", depth: depth + 1})
				}
			}
			count += node.leafCount
		case sidebarKindPullPrompt:
			if ctx.q == "" {
				*out = append(*out, sidebarRow{kind: node.kind, key: node.key, node: node, depth: depth})
			}
		default:
			if ctx.q != "" && !strings.Contains(node.search, ctx.q) {
				continue
			}
			row := sidebarRow{kind: node.kind, key: node.key, node: node, depth: depth}
			if node.kind == sidebarKindRef {
				row.section = ctx.section
			}
			*out = append(*out, row)
			if node.kind != sidebarKindHead {
				count++
			}
		}
	}
	return count
}

// collectRefs collects descendant refs.
func collectRefs(node sidebarNode) []shared.Ref {
	var out []shared.Ref
	var walk func(nodes []sidebarNode)
	walk = func(nodes []sidebarNode) {
		for _, n := range nodes {
			switch n.kind {
			case sidebarKindRef:
				out = append(out, *n.ref)
			case sidebarKindFolder, sidebarKindRemote:
				walk(n.children)
			}
		}
	}
	walk(node.children)
	return out
}

// collectContainerKeys lists folders and remotes for one or all sections.
func collectContainerKeys(sections []sidebarNode, only sectionID) []sidebarNode {
	var out []sidebarNode
	var walk func(nodes []sidebarNode)
	walk = func(nodes []sidebarNode) {
		for _, n := range nodes {
			if n.kind == sidebarKindFolder || n.kind == sidebarKindRemote {
				out = append(out, n)
				walk(n.children)
			}
		}
	}
	for _, s := range sections {
		if only == "" || s.id == only {
			walk(s.children)
		}
	}
	return out
}

// headFolders finds the ancestors of the checked-out branch.
func headFolders(sections []sidebarNode) []sidebarNode {
	var out []sidebarNode
	var walk func(nodes []sidebarNode)
	walk = func(nodes []sidebarNode) {
		for _, n := range nodes {
			if n.kind == sidebarKindFolder && n.containsHead {
				out = append(out, n)
				walk(n.children)
			}
		}
	}
	for _, s := range sections {
		if s.id == sectionLocal {
			walk(s.children)
		}
	}
	return out
}

// withToggled records an explicit expansion toggle.
func withToggled(folders folderChoices, node sidebarNode) folderChoices {
	return withExpanded(folders, []sidebarNode{node}, !isContainerExpanded(node, folders))
}

// withExpanded records the latest bulk expansion choices.
func withExpanded(folders folderChoices, nodes []sidebarNode, expanded bool) folderChoices {
	out := slices.Clone(folders)
	for _, n := range nodes {
		out = slices.DeleteFunc(out, func(c folderChoice) bool { return c.key == n.key })
		out = append(out, folderChoice{key: n.key, expanded: expanded})
	}
	return out
}

// stepIndex moves through navigable rows without passing either end.
func stepIndex(rows []sidebarRow, from, dir, steps int) int {
	navigable := func(i int) bool { return i >= 0 && i < len(rows) && rows[i].kind != sidebarKindHint }
	start := max(-1, min(len(rows), from))
	idx, found, remaining := start, -1, max(1, steps)
	for remaining > 0 {
		idx += dir
		if idx < 0 || idx >= len(rows) {
			break
		}
		if navigable(idx) {
			found = idx
			remaining--
		}
	}
	if found >= 0 {
		return found
	}
	if navigable(start) {
		return start
	}
	if dir == 1 {
		for i := len(rows) - 1; i >= 0; i-- {
			if navigable(i) {
				return i
			}
		}
		return -1
	}
	for i := range rows {
		if navigable(i) {
			return i
		}
	}
	return -1
}

// parentIndex finds the enclosing container.
func parentIndex(rows []sidebarRow, index int) int {
	if index < 0 || index >= len(rows) {
		return -1
	}
	for i := index - 1; i >= 0; i-- {
		if rows[i].depth < rows[index].depth {
			return i
		}
	}
	return -1
}

// firstLeafIndex finds the first selectable leaf.
func firstLeafIndex(rows []sidebarRow) int {
	return slices.IndexFunc(rows, func(r sidebarRow) bool {
		return r.kind == sidebarKindRef || r.kind == sidebarKindStash || r.kind == sidebarKindHead || r.kind == sidebarKindSubmodule
	})
}

// splitMatch marks every case-insensitive occurrence.
func splitMatch(text, query string) []highlightSegment {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return []highlightSegment{{text, false}}
	}
	hay := strings.ToLower(text)
	var out []highlightSegment
	for i := 0; i < len(text); {
		j := strings.Index(hay[i:], needle)
		if j < 0 {
			out = append(out, highlightSegment{text[i:], false})
			break
		}
		if j > 0 {
			out = append(out, highlightSegment{text[i : i+j], false})
		}
		out = append(out, highlightSegment{text[i+j : i+j+len(needle)], true})
		i += j + len(needle)
	}
	if len(out) == 0 {
		return []highlightSegment{{text, false}}
	}
	return out
}
