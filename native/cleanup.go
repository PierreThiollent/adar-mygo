package main

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// keepRules combines repository patterns and provider protections.
type keepRules struct{ mine, protected []string }

// keepKind identifies which protection took precedence.
type keepKind string

const (
	keepBase       keepKind = "base"
	keepEverywhere keepKind = "everywhere"
	keepMine       keepKind = "mine"
	keepProtected  keepKind = "protected"
)

// keptReason identifies the policy excluding a branch and any matching pattern.
type keptReason struct {
	kind keepKind
	rule string
}

// cleanupKind distinguishes the evidence supporting a deletion.
type cleanupKind string

const (
	cleanupMerged cleanupKind = "merged"
	cleanupPull   cleanupKind = "pull"
	cleanupGone   cleanupKind = "gone"
)

// cleanupScope identifies where a branch would be removed.
type cleanupScope string

const (
	cleanupHere     cleanupScope = "local"
	cleanupOnRemote cleanupScope = "remote"
)

// cleanupReason records a merge, merged request or vanished upstream.
type cleanupReason struct {
	kind          cleanupKind
	ref, upstream string
	unique        int
}

// cleanupItem describes a deletion candidate and the commits at risk.
type cleanupItem struct {
	key                       string
	scope                     cleanupScope
	name, label, sha, subject string
	date                      shared.UnixSeconds
	reason                    cleanupReason
	isHead                    bool
	loses                     int
	environment, ticked       bool
}

// keptSummary groups exclusions by policy.
type keptSummary struct {
	base                        string
	everywhere, protected, mine []string
}

// branchCleanup groups candidates separately from excluded worktrees and rules.
type branchCleanup struct {
	base, remoteName     string
	inBase, gone, remote []cleanupItem
	kept                 keptSummary
	inWorktrees          []string
}

var releaseRe = regexp.MustCompile(`^(release|releases|hotfix|support)[/-]`)

// isRelease tells a release branch: listed, never ticked for the user.
func isRelease(name string) bool { return releaseRe.MatchString(name) }

// environments are names environments' branches often have (pre-production, integration, QA…): listed, never
// ticked for the user.
var environments = []string{"pre", "preprod", "pre-prod", "preproduction", "pre-production", "int", "integration", "qa", "uat", "test", "testing", "stage", "stg", "prod", "prd", "sandbox", "demo"}

// looksLikeEnvironment tells a branch named as an environment's.
func looksLikeEnvironment(name string) bool {
	return slices.Contains(environments, strings.ToLower(name))
}

// mergedPullOf is the merged pull request that took this very commit of a local branch, if any: its work is in
// the base branch even when git cannot see it there (squash and rebase merges). A branch that moved on since is
// not it.
func mergedPullOf(pulls *shared.RepoPullRequests, b shared.LocalCleanupBranch) *shared.PullRequest {
	if pulls == nil {
		return nil
	}
	for i, p := range pulls.Pulls {
		if p.State != "merged" || !shared.SameCommit(p.HeadSha, b.SHA) {
			continue
		}
		var same bool
		switch {
		case p.HeadFork != nil:
			same = forkBranch(p) == b.Name
		case b.Upstream != nil:
			same = *b.Upstream == pulls.Remote+"/"+p.HeadRef
		default:
			same = b.Name == p.HeadRef
		}
		if same {
			return &pulls.Pulls[i]
		}
	}
	return nil
}

// newestFirst orders cleanup items by their last commit, newest first, then by name.
func newestFirst(a, b cleanupItem) int {
	if a.date != b.date {
		return int(b.date - a.date)
	}
	return strings.Compare(a.name, b.name)
}

// cleanupPlan classifies local and remote branches without changing them.
func cleanupPlan(info shared.BranchCleanupInfo, pulls *shared.RepoPullRequests, rules keepRules) branchCleanup {
	keep := func(name string) bool { return keptBy(name, info.Base, rules) != nil }
	var remoteName string
	if info.RemoteName != nil {
		remoteName = *info.RemoteName
	}
	plan := branchCleanup{base: info.Base, remoteName: remoteName}
	// Upstreams of local branches that stay: their remote branches stay too.
	staying := map[string]bool{}
	for _, b := range info.Local {
		if keep(b.Name) || b.Worktree != nil {
			if b.Worktree != nil && !keep(b.Name) {
				plan.inWorktrees = append(plan.inWorktrees, b.Name)
			}
			if b.Upstream != nil {
				staying[*b.Upstream] = true
			}
			continue
		}
		item := func(reason cleanupReason, loses int) cleanupItem {
			env := looksLikeEnvironment(b.Name)
			return cleanupItem{
				key: "local:" + b.Name, scope: cleanupHere, name: b.Name, label: b.Name, sha: b.SHA, subject: b.Subject, date: b.Date,
				reason: reason, isHead: b.IsHead, loses: loses, environment: env,
				ticked: loses == 0 && !isRelease(b.Name) && !env,
			}
		}
		var pr *shared.PullRequest
		if !b.Merged {
			pr = mergedPullOf(pulls, b)
		}
		switch {
		case b.Merged:
			plan.inBase = append(plan.inBase, item(cleanupReason{kind: cleanupMerged}, 0))
		case pr != nil:
			plan.inBase = append(plan.inBase, item(cleanupReason{kind: cleanupPull, ref: pullRef(*pr)}, 0))
		case b.UpstreamGone && b.Upstream != nil:
			plan.gone = append(plan.gone, item(cleanupReason{kind: cleanupGone, upstream: *b.Upstream, unique: b.Unique}, b.Unique))
		case b.Upstream != nil:
			staying[*b.Upstream] = true
		}
	}
	// A remote branch that a kept local branch still tracks stays, merged or not.
	if remoteName != "" {
		for _, r := range info.Remote {
			if !r.Merged || keep(r.Name) || staying[remoteName+"/"+r.Name] {
				continue
			}
			env := looksLikeEnvironment(r.Name)
			plan.remote = append(plan.remote, cleanupItem{
				key: "remote:" + r.Name, scope: cleanupOnRemote, name: r.Name, label: remoteName + "/" + r.Name, sha: r.SHA, subject: r.Subject, date: r.Date,
				reason: cleanupReason{kind: cleanupMerged}, environment: env, ticked: !isRelease(r.Name) && !env,
			})
		}
	}
	slices.SortStableFunc(plan.inBase, newestFirst)
	slices.SortStableFunc(plan.gone, newestFirst)
	slices.SortStableFunc(plan.remote, newestFirst)

	shielded := slices.DeleteFunc(slices.Clone(rules.protected), func(p string) bool { return p == info.Base })
	plan.kept = keptSummary{base: info.Base, protected: shielded}
	for _, b := range info.Local {
		if b.Name != info.Base && slices.Contains(longLived, b.Name) {
			plan.kept.everywhere = append(plan.kept.everywhere, b.Name)
		}
	}
	for _, p := range rules.mine {
		if p != info.Base && !slices.Contains(shielded, p) {
			plan.kept.mine = append(plan.kept.mine, p)
		}
	}
	return plan
}

// defaultSelection is what the dialog ticks when it opens: the safe local branches (the remote ones wait until
// asked for).
func defaultSelection(plan branchCleanup) map[string]struct{} {
	out := map[string]struct{}{}
	for _, i := range slices.Concat(plan.inBase, plan.gone) {
		if i.ticked {
			out[i.key] = struct{}{}
		}
	}
	return out
}

// keepMatches checks a branch against a name or pattern.
func keepMatches(pattern, name string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == name
	}
	parts := strings.Split(pattern, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	ok, _ := regexp.MatchString("^"+strings.Join(parts, ".*")+"$", name)
	return ok
}

// keptMatches lists matching branches without repeating local names.
func keptMatches(pattern string, locals []string, remote string, remotes []string) []string {
	var out []string
	for _, n := range locals {
		if keepMatches(pattern, n) {
			out = append(out, n)
		}
	}
	if remote == "" {
		return out
	}
	here := slices.Clone(out)
	for _, n := range remotes {
		if keepMatches(pattern, n) && !slices.Contains(here, n) {
			out = append(out, remote+"/"+n)
		}
	}
	return out
}

// keptBy identifies the applicable protection, if any.
func keptBy(name, base string, rules keepRules) *keptReason {
	switch {
	case name == base:
		return &keptReason{kind: keepBase}
	case slices.Contains(longLived, name):
		return &keptReason{kind: keepEverywhere}
	case slices.Contains(rules.mine, name):
		return &keptReason{kind: keepMine, rule: name}
	}
	if i := slices.IndexFunc(rules.protected, func(p string) bool { return keepMatches(p, name) }); i >= 0 {
		return &keptReason{kind: keepProtected, rule: rules.protected[i]}
	}
	if i := slices.IndexFunc(rules.mine, func(p string) bool { return keepMatches(p, name) }); i >= 0 {
		return &keptReason{kind: keepMine, rule: rules.mine[i]}
	}
	return nil
}

// longLived are the branches kept in every repository.
var longLived = []string{"main", "master", "develop", "development", "dev", "trunk", "staging", "production", "stable"}

// cleanupBase chooses the reference branch for cleanup.
func cleanupBase(refs *shared.RefsResult, pulls *shared.RepoPullRequests, mainLocal *shared.Ref) string {
	if pulls != nil && pulls.DefaultBranch != "" {
		return pulls.DefaultBranch
	}
	if refs != nil {
		if head := defaultRemoteHead(refs); head != nil && head.Remote != "" && strings.HasPrefix(head.Target, head.Remote+"/") {
			return head.Target[len(head.Remote)+1:]
		}
	}
	if mainLocal != nil {
		return mainLocal.Name
	}
	return "main"
}

// cleanupSummary describes how many branches were removed.
func cleanupSummary(local, remote int, remoteName string) string {
	n := func(k int) string {
		if k == 1 {
			return "1 branch"
		}
		return strconv.Itoa(k) + " branches"
	}
	if remoteName == "" {
		remoteName = "the remote"
	}
	switch {
	case remote == 0:
		return "Deleted " + n(local)
	case local == 0:
		return "Deleted " + n(remote) + " on " + remoteName
	}
	return "Deleted " + n(local) + " here and " + strconv.Itoa(remote) + " on " + remoteName
}

// The dialogs of "Clean up branches" (BranchCleanupDialog.tsx, KeptBranchesDialog.tsx and actions/cleanup.tsx):
// what can go, after a fetch with prune, and the repository's branches never offered. Pull requests (squash
// merges, what the service protects) come with feature 10, Undo with feature 5.

var (
	cleanupGroupBox = s.Of(s.Width(s.Fill), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.Border), s.Background(tk.Bg1))
	cleanupGroupHd  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Width(s.Fill))
	cleanupRowLook  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(6, 10), s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border))
	cleanupNote     = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Start), s.Width(s.Fill), s.Padding(8, 10), s.Radius(radius), s.Background(tk.WarningSoft), s.FontSize(fsSM), s.LineHeight(1.45), s.TextColor(tk.Text0))
	cleanupTagLook  = s.Of(s.Height(18), s.Padding(0, 7), s.Radius(9), s.FontSize(fsXS), s.FontWeight(s.Medium), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	cleanupLink     = s.Of(s.TextColor(tk.Accent), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)))
	cleanupMono     = s.Of(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text0))
)

// cleanupData is what the cleanup dialog read: the branches as git sees them, and why the fetch before failed.
type cleanupData struct {
	info     shared.BranchCleanupInfo
	fetchErr string
}

// tabInfo is what an open repository's tab knows of it.
func (a *app) tabInfo(repo string) shared.RepoInfo {
	for _, t := range a.tabs.Get() {
		if t.Path == repo {
			return t.Info
		}
	}
	return shared.RepoInfo{}
}

// keepRulesOf are the repository's own kept branches; what its service protects comes with pull requests.
func (a *app) keepRulesOf(repo string) keepRules {
	return keepRules{mine: a.tabInfo(repo).KeptBranches}
}

// defaultRemote is the remote the checked-out branch tracks, else origin, else the first, "" for none.
func defaultRemote(refs *shared.RefsResult, remotes []string) string {
	if cur := currentBranch(refs); cur != nil && cur.Upstream != "" {
		for _, r := range remotes {
			if strings.HasPrefix(cur.Upstream, r+"/") {
				return r
			}
		}
	}
	if slices.Contains(remotes, "origin") {
		return "origin"
	}
	if len(remotes) > 0 {
		return remotes[0]
	}
	return ""
}

// remoteNames are the names of a repository's remotes.
func remoteNames(info shared.RepoInfo) []string {
	var out []string
	for _, r := range info.Remotes {
		out = append(out, r.Name)
	}
	return out
}

// CleanUpBranches opens "Clean up branches" for a repository.
func (a *app) CleanUpBranches(repo string) { a.cleanupFor.Set(repo) }

// KeptBranches opens the repository's branches never cleaned up.
func (a *app) KeptBranches(repo string) { a.keptFor.Set(repo) }

// loadCleanup reads what can be cleaned up in a repository, after fetching its remote with prune when fetch is
// set (a failed fetch is said, not fatal).
func (a *app) loadCleanup(repo string, fetch bool, done func(*cleanupData, error)) {
	refs := a.refs.Peek()[repo]
	remote := defaultRemote(&refs, remoteNames(a.tabInfo(repo)))
	var (
		data cleanupData
		err  error
	)
	a.run(func() {
		if fetch && remote != "" {
			if ferr := a.b.Fetch(repo, shared.FetchOptions{Remote: remote, Prune: true}); ferr != nil {
				data.fetchErr = shared.DescribeError(ferr)
			}
			if fresh, rerr := a.b.Refs(repo); rerr == nil {
				refs = fresh
			}
		}
		opts := shared.BranchCleanupOptions{Base: cleanupBase(&refs, nil, mainBranch(&refs, ""))}
		if remote != "" {
			opts.Remote = &remote
		}
		data.info, err = a.b.BranchCleanup(repo, opts)
	}, func() {
		if fetch && remote != "" {
			if data.fetchErr == "" {
				a.markFetched(repo)
			}
			a.loadRefs(repo)
		}
		if err != nil {
			done(nil, err)
			return
		}
		done(&data, nil)
	})
}

// cleanUp deletes the chosen branches (local ones forced: their work is in the base branch, or the user said
// so). Git cannot delete the checked-out branch: Adar switches to the base branch and pulls it first, as after a
// merged pull request.
func (a *app) cleanUp(repo string, plan branchCleanup, chosen []cleanupItem) {
	var local, remote []cleanupItem
	for _, i := range chosen {
		switch {
		case i.scope == cleanupHere:
			local = append(local, i)
		case plan.remoteName != "":
			remote = append(remote, i)
		}
	}
	if len(local) == 0 && len(remote) == 0 {
		return
	}
	refs := a.refs.Peek()[repo]
	switchTo := ""
	if slices.ContainsFunc(local, func(i cleanupItem) bool { return i.isHead }) {
		switch {
		case slices.ContainsFunc(refs.Branches, func(b shared.Ref) bool { return b.Name == plan.base }):
			switchTo = plan.base
		case plan.remoteName != "" && slices.ContainsFunc(refs.Remotes, func(r shared.Ref) bool { return r.Name == plan.remoteName+"/"+plan.base }):
			switchTo = plan.remoteName + "/" + plan.base
		default:
			a.toastWarning("Nothing was deleted: Adar could not switch to " + plan.base)
			return
		}
	}
	mode := a.settings.Peek().DefaultPullMode
	var (
		switchErr, pullErr error
		deleted, onRemote  int
		failed             []string
	)
	a.run(func() {
		if switchTo != "" {
			if switchErr = a.b.Checkout(repo, switchTo, shared.ForceOptions{}); switchErr != nil {
				return
			}
			if fresh, err := a.b.Refs(repo); err == nil {
				if cur := currentBranch(&fresh); cur != nil && cur.Upstream != "" {
					_, pullErr = a.b.Pull(repo, shared.PullOptions{Mode: mode})
				}
			}
		}
		for _, i := range local {
			if err := a.b.DeleteBranch(repo, i.name, shared.ForceOptions{Force: true}); err != nil {
				failed = append(failed, i.label+": "+shared.DescribeError(err))
				continue
			}
			deleted++
		}
		for _, i := range remote {
			if err := a.b.DeleteRemoteBranch(repo, plan.remoteName, i.name); err != nil {
				failed = append(failed, i.label+": "+shared.DescribeError(err))
				continue
			}
			onRemote++
		}
	}, func() {
		a.refresh(repo)
		if switchErr != nil {
			a.toastWarning("Nothing was deleted: Adar could not switch to " + plan.base + ": " + shared.DescribeError(switchErr))
			return
		}
		summary := cleanupSummary(deleted, onRemote, plan.remoteName)
		switch len(failed) {
		case 0:
		case 1:
			summary += ". One could not be deleted: " + failed[0]
		default:
			summary += ". " + strconv.Itoa(len(failed)) + " could not be deleted: " + strings.Join(failed, "; ")
		}
		if pullErr != nil {
			summary += ". Pulling " + plan.base + " failed: " + shared.DescribeError(pullErr)
		}
		a.toastSuccess(summary)
	})
}

// pluralize is "1 branch", "2 branches".
func pluralize(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// joinNames is "a", "a and b", "a, b and c".
func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// keptLine is the dialog's last line: what Clean up branches always keeps.
func keptLine(plan branchCleanup) string {
	k := plan.kept
	parts := []string{k.base + " (default branch)"}
	if len(k.everywhere) > 0 {
		parts = append(parts, joinNames(k.everywhere)+" (kept in every repository)")
	}
	if len(k.protected) > 0 {
		parts = append(parts, joinNames(k.protected)+" (protected on the service)")
	}
	if len(k.mine) > 0 {
		parts = append(parts, joinNames(k.mine)+" (kept in this repository)")
	}
	remote := plan.remoteName
	if remote == "" {
		remote = "a remote"
	}
	parts = append(parts, "branches with work of their own that are still on "+remote)
	if len(plan.inWorktrees) > 0 {
		parts = append(parts, "branches checked out in a worktree ("+joinNames(plan.inWorktrees)+")")
	}
	return "Always kept: " + joinNames(parts) + "."
}

// cleanupTag is the reason a row shows beside its name, and its colors.
func cleanupTag(i cleanupItem, base string) (string, s.Attr) {
	switch {
	case i.isHead:
		return "checked out", s.Of(s.Background(tk.Bg4), s.TextColor(tk.Text1))
	case i.reason.kind == cleanupPull:
		return i.reason.ref + " merged", s.Of(s.Background(tk.Info.Alpha(0.14)), s.TextColor(tk.Info))
	case i.reason.kind == cleanupGone:
		return i.reason.upstream + " deleted", s.Of(s.Background(tk.WarningSoft), s.TextColor(tk.Warning))
	case i.scope == cleanupOnRemote:
		return "in " + base, s.Of(s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
	}
	return "merged into " + base, s.Of(s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
}

// cleanupRowNote is what a row says under its name: its last commit, and what to know before deleting it.
func cleanupRowNote(i cleanupItem, base string, now int64) string {
	note := i.subject
	if i.date != 0 {
		note += " · " + relativeTime(int64(i.date), now)
	}
	if i.environment {
		note += " · looks like an environment branch, not ticked"
	}
	if i.reason.kind == cleanupPull {
		note += " · squash or rebase merged, so git alone would call it unmerged"
	}
	if i.isHead {
		note += " · Adar switches to " + base + " first"
	}
	if i.loses > 0 {
		note += " · " + pluralize(i.loses, "commit", "commits") + " not in " + base
	}
	return note
}

// cleanupWarning is a warning of the cleanup dialog.
func cleanupWarning(text func() string) {
	ui.Row().Style(cleanupNote).Children(func() {
		ui.Icon(icon("triangle-alert")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Warning))
		ui.Text(text).Style(s.Grow(1), s.Shrink(1))
	})
}

// losingWarning says what the chosen branches with commits of their own lose, "" when none has any.
func losingWarning(picked []cleanupItem) string {
	var losing []cleanupItem
	total := 0
	for _, i := range picked {
		if i.loses > 0 {
			losing = append(losing, i)
			total += i.loses
		}
	}
	switch len(losing) {
	case 0:
		return ""
	case 1:
		verb := "are"
		if total == 1 {
			verb = "is"
		}
		return losing[0].label + " has " + pluralize(total, "commit", "commits") + " that " + verb + " in no other branch."
	}
	return strconv.Itoa(len(losing)) + " branches have " + pluralize(total, "commit", "commits") + " that are in no other branch."
}

// cleanupDialog shows "Clean up branches" for the repository cleanupFor names.
func (a *app) cleanupDialog() {
	ui.DialogFor(a.cleanupFor, func(repo string, panel ui.Element) {
		close := func() { a.cleanupFor.Set("") }
		loaded := ui.NewSignal[*cleanupData](nil)
		failure := ui.NewSignal("")
		chosen := ui.NewSignalFunc(map[string]bool{}, maps.Equal[map[string]bool])
		remoteOpen := ui.NewSignal(false)
		load := func(fetch bool) {
			loaded.Set(nil)
			failure.Set("")
			a.loadCleanup(repo, fetch, func(d *cleanupData, err error) {
				if err != nil {
					failure.Set(shared.DescribeError(err))
					return
				}
				loaded.Set(d)
				picked := map[string]bool{}
				for k := range defaultSelection(cleanupPlan(d.info, nil, a.keepRulesOf(repo))) {
					picked[k] = true
				}
				chosen.Set(picked)
			})
		}
		load(true)
		// Redone whenever the kept branches change (Never clean up here, a branch's menu, the list's dialog).
		plan := ui.NewMemoFunc(func() *branchCleanup {
			d := loaded.Get()
			if d == nil {
				return nil
			}
			p := cleanupPlan(d.info, nil, a.keepRulesOf(repo))
			return &p
		}, func(x, y *branchCleanup) bool { return x == y })
		picked := func() []cleanupItem {
			p := plan.Get()
			if p == nil {
				return nil
			}
			var out []cleanupItem
			for _, i := range slices.Concat(p.inBase, p.gone, p.remote) {
				if chosen.Get()[i.key] {
					out = append(out, i)
				}
			}
			return out
		}
		nothing := func() bool {
			p := plan.Get()
			return p != nil && len(p.inBase)+len(p.gone)+len(p.remote) == 0
		}
		toggle := func(keys []string, on bool) {
			next := maps.Clone(chosen.Peek())
			for _, k := range keys {
				if on {
					next[k] = true
				} else {
					delete(next, k)
				}
			}
			chosen.Set(next)
		}

		panel.Label("Clean up branches").Style(s.Dynamic(func() s.Attr {
			w := float32(640)
			if nothing() {
				w = 460
			}
			return s.Of(s.Width(w), s.MaxWidth(w), s.Gap(14), s.MaxHeight(760))
		}))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icon("brush-cleaning")).Style(s.Width(16), s.Height(16))
			ui.Text("Clean up branches").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		})
		ui.Show(func() bool { return !nothing() }, func() {
			ui.Text(func() string {
				base, remote := "the main branch", "the remote"
				if p := plan.Get(); p != nil {
					base = p.base
					if p.remoteName != "" {
						remote = p.remoteName
					}
				}
				return "Local branches whose work is already in " + base + ", and branches whose copy on " + remote + " was deleted."
			}).Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		})
		ui.Show(func() bool { return failure.Get() != "" }, func() { cleanupWarning(failure.Get) })
		ui.Show(func() bool { return failure.Get() == "" && loaded.Get() == nil }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
				ui.Spinner().Style(s.Width(14), s.Height(14))
				ui.Text("Fetching to see which branches are gone…")
			})
		})
		fetchFailed := func() bool { d := loaded.Get(); return d != nil && d.fetchErr != "" }
		ui.Show(func() bool { return plan.Get() != nil }, func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
				ui.Icon(func() *ui.SVG {
					if fetchFailed() {
						return icon("triangle-alert")
					}
					return icon("check")
				}).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.Dynamic(func() s.Attr {
					if fetchFailed() {
						return s.TextColor(tk.Danger)
					}
					return s.TextColor(tk.Accent)
				}))
				ui.Text(func() string {
					d, p := loaded.Get(), plan.Get()
					switch {
					case d == nil || p == nil:
						return ""
					case d.fetchErr != "":
						return "Could not fetch: " + d.fetchErr + ". This is what Adar knew."
					case p.remoteName != "":
						return "Checked against " + p.remoteName + " just now"
					}
					return "This repository has no remote"
				}).Style(s.Shrink(1))
				ui.Show(func() bool { p := plan.Get(); return p != nil && p.remoteName != "" }, func() {
					ui.Text("·")
					ui.ButtonBase().Label("Fetch again").Style(cleanupLink).OnClick(func() { load(true) }).Children(func() { ui.Text("Fetch again") })
				})
			})
		})
		ui.Show(nothing, func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Padding(18, 0), s.Width(s.Fill)).Children(func() {
				ui.Icon(icon("sparkle")).Style(s.Width(26), s.Height(26), s.TextColor(tk.Accent))
				ui.Text("Nothing to clean up").Style(s.FontWeight(s.Semibold))
				ui.Text(func() string {
					p := plan.Get()
					if p == nil {
						return ""
					}
					text := "Every local branch has work that is not in " + p.base + " yet"
					if p.remoteName != "" {
						text += ", and is still on " + p.remoteName
					}
					return text + "."
				}).Style(s.TextColor(tk.Text2), s.TextAlign(s.Center))
			})
		})
		ui.Show(func() bool { return plan.Get() != nil && !nothing() }, func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
					p := plan.Peek()
					remoteName := p.remoteName
					if remoteName == "" {
						remoteName = "the remote"
					}
					group := func(title, why string, items func(*branchCleanup) []cleanupItem, foldable bool) {
						ui.Show(func() bool { p := plan.Get(); return p != nil && len(items(p)) > 0 }, func() {
							a.cleanupGroup(plan, chosen, toggle, title, why, items, foldable, remoteOpen, repo)
						})
					}
					group("Already in "+p.base, "Nothing is lost", func(p *branchCleanup) []cleanupItem { return p.inBase }, false)
					group("Gone from "+remoteName, "Their commits are in no other branch", func(p *branchCleanup) []cleanupItem { return p.gone }, false)
					group("On "+remoteName, "already in "+p.base, func(p *branchCleanup) []cleanupItem { return p.remote }, true)
					ui.Show(func() bool { return losingWarning(picked()) != "" }, func() {
						cleanupWarning(func() string { return losingWarning(picked()) + " Once deleted, nothing in Adar brings them back yet." })
					})
					ui.Show(func() bool {
						return slices.ContainsFunc(picked(), func(i cleanupItem) bool { return i.scope == cleanupOnRemote })
					}, func() {
						cleanupWarning(func() string {
							p := plan.Get()
							return "Branches on " + p.remoteName + " are deleted for everyone who works on it, and nothing brings them back. Their commits stay in " + p.base + "."
						})
					})
					ui.Row().Style(s.Gap(4), s.Align(s.Start), s.Width(s.Fill), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
						ui.Text(func() string { return keptLine(*plan.Get()) }).Style(s.Shrink(1), s.LineHeight(1.45))
						ui.ButtonBase().Label("Edit…").Style(cleanupLink, s.NoShrink(true)).OnClick(func() { a.keptFor.Set(repo) }).Children(func() { ui.Text("Edit…") })
					})
				})
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Text(func() string {
				var here, there int
				for _, i := range picked() {
					if i.scope == cleanupHere {
						here++
					} else {
						there++
					}
				}
				if there == 0 || plan.Get() == nil {
					return ""
				}
				return strconv.Itoa(here) + " here · " + strconv.Itoa(there) + " on " + plan.Get().remoteName
			}).Style(s.Grow(1), s.FontSize(fsSM), s.TextColor(tk.Text2))
			ui.Show(nothing, func() {
				ui.Button("Close").OnClick(close)
			}, func() {
				ui.Button("Cancel").OnClick(close)
				label := func() string {
					if n := len(picked()); n > 0 {
						return "Delete " + pluralize(n, "branch", "branches")
					}
					return "Delete branches"
				}
				ui.ButtonBase().Label(label).Style(dangerButton, s.Dynamic(func() s.Attr {
					if len(picked()) == 0 {
						return s.Of(s.Opacity(0.5), s.Cursor(s.CursorDefault))
					}
					return s.Of()
				})).Disabled(func() bool { return len(picked()) == 0 }).OnClick(func() {
					p, items := plan.Peek(), picked()
					if p == nil || len(items) == 0 {
						return
					}
					close()
					a.cleanUp(repo, *p, items)
				}).Children(func() { ui.Text(label) })
			})
		})
	})
}

// cleanupGroup is a group of the cleanup dialog: a box ticking its rows, then a row per branch. The remote's
// group folds.
func (a *app) cleanupGroup(plan ui.Reader[*branchCleanup], chosen ui.Reader[map[string]bool], toggle func([]string, bool), title, why string, items func(*branchCleanup) []cleanupItem, foldable bool, open *ui.Signal[bool], repo string) {
	list := func() []cleanupItem {
		if p := plan.Get(); p != nil {
			return items(p)
		}
		return nil
	}
	checkOf := func() ui.CheckState {
		on, all := 0, list()
		for _, i := range all {
			if chosen.Get()[i.key] {
				on++
			}
		}
		switch {
		case on == 0:
			return ui.CheckOff
		case on == len(all):
			return ui.CheckOn
		}
		return ui.CheckMixed
	}
	state := ui.NewSignal(ui.CheckOff)
	ui.Watch(checkOf, func(v, _ ui.CheckState) { state.Set(v) })
	ui.Column().Style(cleanupGroupBox).Children(func() {
		ui.Row().Style(cleanupGroupHd).Children(func() {
			if foldable {
				ui.ButtonBase().Label(func() string {
					if open.Get() {
						return "Hide"
					}
					return "Show"
				}).Style(s.Width(18), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2)).
					OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
					ui.Icon(func() *ui.SVG {
						if open.Get() {
							return icon("chevron-down")
						}
						return icon("chevron-right")
					}).Style(s.Width(13), s.Height(13))
				})
			}
			// Ticking the group ticks what Adar would pick; unticking it clears all.
			ui.CheckboxStateBase(state).Label(title).OnChange(func() {
				var keys, safe []string
				for _, i := range list() {
					keys = append(keys, i.key)
					if i.ticked {
						safe = append(safe, i.key)
					}
				}
				if state.Peek() == ui.CheckOff {
					toggle(keys, false)
					return
				}
				if len(safe) == 0 {
					safe = keys
				}
				toggle(safe, true)
			})
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.FontSize(fsSM))
			if !foldable {
				ui.Text(func() string { return strconv.Itoa(len(list())) }).Style(s.FontSize(fsXS), s.TextColor(tk.Text2), s.Padding(1, 6), s.Radius(8), s.Background(tk.Bg3))
			}
			ui.Box().Style(s.Grow(1))
			if foldable {
				fold := func() string { return foldLabel(len(list()), why, open.Get()) }
				ui.ButtonBase().Label(fold).Style(cleanupLink, s.FontSize(fsSM)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() { ui.Text(fold) })
			} else {
				ui.Text(why).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
			}
		})
		ui.Show(func() bool { return !foldable || open.Get() }, func() {
			ui.For(ui.NewMemoFunc(list, slices.Equal[[]cleanupItem]), func(i cleanupItem) string { return i.key }, func(i cleanupItem) {
				a.cleanupRow(i, plan.Peek().base, chosen, toggle, repo)
			})
		})
	})
}

// foldLabel is what the remote's group says beside its title.
func foldLabel(n int, why string, open bool) string {
	if open {
		return "Hide"
	}
	return pluralize(n, "branch", "branches") + " " + why + " · Show"
}

// cleanupRow is a branch of the cleanup dialog: its box, name, reason, last commit and Never clean up.
func (a *app) cleanupRow(i cleanupItem, base string, chosen ui.Reader[map[string]bool], toggle func([]string, bool), repo string) {
	ticked := ui.NewSignal(chosen.Peek()[i.key])
	ui.Watch(func() bool { return chosen.Get()[i.key] }, func(v, _ bool) { ticked.Set(v) })
	ui.Row().Style(cleanupRowLook).Children(func() {
		ui.Checkbox(ticked, "").Label(i.label).OnChange(func() { toggle([]string{i.key}, ticked.Peek()) })
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(i.label).Style(cleanupMono, s.MaxLines(1))
				tag, look := cleanupTag(i, base)
				ui.Text(tag).Style(cleanupTagLook, look)
			})
			ui.Text(func() string { return cleanupRowNote(i, base, a.now.Get().Unix()) }).Style(s.FontSize(fsXS), s.TextColor(tk.Text2), s.LineHeight(1.4))
		})
		ui.ButtonBase().Label("Never clean up "+i.name).Tooltip("Clean up branches never offers "+i.name+" again, here or on the remote").
			Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.NoShrink(true), s.Padding(2, 6), s.Radius(radiusSM), s.FontSize(fsXS), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0))).
			OnClick(func() { a.SetKept(repo, i.name, true) }).
			Children(func() {
				ui.Icon(icon("pin")).Style(s.Width(12), s.Height(12))
				ui.Text("Never clean up")
			})
	})
}

// keptRow is a row of the branches never cleaned up: the default branch, or one the repository keeps.
type keptRow struct{ name, kind string }

// keptDialog shows the branches Clean up branches never offers in the repository keptFor names.
func (a *app) keptDialog() {
	ui.DialogFor(a.keptFor, func(repo string, panel ui.Element) {
		value := ui.NewSignal("")
		refs := func() shared.RefsResult { return a.refs.Get()[repo] }
		base := func() string { r := refs(); return cleanupBase(&r, nil, mainBranch(&r, "")) }
		remote := func() string { r := refs(); return defaultRemote(&r, remoteNames(a.tabInfo(repo))) }
		problem := func() string {
			name := strings.TrimSpace(value.Get())
			rules := a.keepRulesOf(repo)
			switch {
			case name == "":
				return ""
			case !shared.IsKeepPattern(name):
				return "Use a branch name, or a pattern such as env/*"
			case name == base():
				return name + " is the default branch: it is always kept"
			case slices.Contains(longLived, name):
				return name + " is kept in every repository already"
			case slices.Contains(rules.protected, name):
				return name + " is protected on the service already"
			case slices.Contains(rules.mine, name):
				return name + " is kept already"
			}
			return ""
		}
		add := func() {
			name := strings.TrimSpace(value.Peek())
			if name == "" || problem() != "" {
				return
			}
			value.Set("")
			a.SetKept(repo, name, true)
		}
		keptIn := func() string {
			info := a.tabInfo(repo)
			switch {
			case info.MainWorktree != nil:
				return folderName(*info.MainWorktree)
			case info.Name != "":
				return info.Name
			}
			return folderName(repo)
		}
		panel.Label("Branches never cleaned up").Style(s.Width(560), s.Gap(14))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icon("pin")).Style(s.Width(16), s.Height(16))
			ui.Text("Branches never cleaned up").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		})
		ui.Text(func() string {
			text := "Clean up branches never offers these in " + keptIn()
			if r := remote(); r != "" {
				text += ", here or on " + r
			}
			return text + ". You can still delete them by hand."
		}).Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		rows := ui.NewMemoFunc(func() []keptRow {
			b := base()
			out := []keptRow{{b, "base"}}
			for _, p := range a.keepRulesOf(repo).mine {
				if p != b {
					out = append(out, keptRow{p, "mine"})
				}
			}
			return out
		}, slices.Equal[[]keptRow])
		ui.Column().Style(cleanupGroupBox).Children(func() {
			ui.For(rows, func(r keptRow) string { return r.kind + ":" + r.name }, func(r keptRow) {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 10), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(r.name).Style(cleanupMono)
							if r.kind == "base" {
								ui.Text("default branch").Style(cleanupTagLook, s.Background(tk.Bg4), s.TextColor(tk.Text1))
							} else {
								ui.Text("kept by you").Style(cleanupTagLook, s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
							}
						})
						if strings.Contains(r.name, "*") {
							ui.Text(func() string {
								rr, rem := refs(), remote()
								var locals, remotes []string
								for _, b := range rr.Branches {
									locals = append(locals, b.Name)
								}
								for _, x := range rr.Remotes {
									if rem != "" && x.Remote == rem && !x.IsSymbolic {
										remotes = append(remotes, strings.TrimPrefix(x.Name, rem+"/"))
									}
								}
								return matchesLine(keptMatches(r.name, locals, rem, remotes))
							}).Style(s.FontSize(fsXS), s.TextColor(tk.Text2))
						}
					})
					if r.kind == "mine" {
						ui.ButtonBase().Label("Stop keeping " + r.name).Tooltip("Stop keeping it").Style(tabClose).OnClick(func() { a.SetKept(repo, r.name, false) }).
							Children(func() { ui.Icon(icon("x")).Style(s.Width(14), s.Height(14)) })
					}
				})
			})
		})
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text("Keep another branch").Style(fieldLabel)
			ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				in := ui.TextInput(value).Placeholder("qa, or env/*").OnSubmit(add)
				in.Label("Keep another branch").Style(s.Grow(1), s.Font(fontMono), s.FontSize(fsSM))
				in.Focus()
				ui.Button("Keep").OnClick(add).Disabled(func() bool { return strings.TrimSpace(value.Get()) == "" || problem() != "" })
			})
			ui.Show(func() bool { return problem() != "" }, func() { ui.Text(problem).Style(fieldError) }, func() {
				ui.Text("A name or a pattern: * stands for any text, so env/* keeps env/eu and env/us.").Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
			})
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Start), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
			ui.Icon(icon("info")).Style(s.Width(13), s.Height(13), s.NoShrink(true))
			ui.Text(func() string {
				b := base()
				return "Kept in every repository too: " + joinNames(slices.DeleteFunc(slices.Clone(longLived), func(n string) bool { return n == b })) + "."
			}).Style(s.Shrink(1))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Text(func() string { return "Saved in " + keptIn() + ", so its worktrees share it." }).Style(s.Grow(1), s.FontSize(fsSM), s.TextColor(tk.Text2))
			ui.PrimaryButton("Done").OnClick(func() { a.keptFor.Set("") })
		})
	})
}

// matchesLine is what a kept pattern covers: "Matches env/eu, env/us and 2 more".
func matchesLine(names []string) string {
	const shown = 4
	switch {
	case len(names) == 0:
		return "Matches no branch yet"
	case len(names) <= shown:
		return "Matches " + joinNames(names)
	}
	return "Matches " + strings.Join(names[:shown], ", ") + " and " + strconv.Itoa(len(names)-shown) + " more"
}
