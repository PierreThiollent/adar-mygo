package main

// Talking to remotes (src/renderer/src/actions/git.tsx: pull, push, fetchAll, fetchRemote, silentFetch,
// handleOperationResult): the toolbar's Pull and Push, the menus' fetches, and auto-fetch.

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/incoming"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// operationLabels name the operations that stop on conflicts.
var operationLabels = map[shared.RepoOperationState]string{
	shared.RepoOperationStateMerge:             "Merge",
	shared.RepoOperationStateRebase:            "Rebase",
	shared.RepoOperationStateRebaseInteractive: "Rebase",
	shared.RepoOperationStateCherryPick:        "Cherry-pick",
	shared.RepoOperationStateRevert:            "Revert",
}

// operationDone says how an operation that can stop on conflicts ended: done (success, when not ""), stopped
// on conflicts or paused (the staging area then shows), or failed. It reports whether it was done.
func (a *app) operationDone(repo string, res shared.OperationResult, success string) bool {
	switch {
	case res.OK:
		if success != "" {
			a.toastSuccess(success)
		}
		return true
	case len(res.Conflicts) > 0:
		label := operationLabels[res.State]
		if label == "" {
			label = "Operation"
		}
		first := res.Conflicts[0]
		a.notify(toastWarning, fmt.Sprintf("%s stopped with %d conflicted file%s", label, len(res.Conflicts), plural(len(res.Conflicts))), toastOpts{action: "Resolve conflicts", onAction: func() { a.OpenConflict(repo, first) }})
		a.selectRow(repo, selection{Kind: selectWip})
	case res.State == shared.RepoOperationStateRebase || res.State == shared.RepoOperationStateRebaseInteractive:
		a.toast(cmpOr(res.Message, "Rebase paused. Make your changes, then Continue."))
		a.selectRow(repo, selection{Kind: selectWip})
	default:
		a.notify(toastError, cmpOr(summarizeOutput(res.Message), "Operation failed"), toastOpts{detail: strings.TrimSpace(res.Message)})
	}
	return false
}

// gitNoise are the lines of git's output a toast leaves out.
var gitNoise = regexp.MustCompile(`^(hint:|\(use "git|On branch|Your branch|nothing to commit|$)`)

// summarizeOutput is the first meaningful line of git's output, without hints nor error: and fatal: prefixes.
func summarizeOutput(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if gitNoise.MatchString(line) {
			continue
		}
		for _, p := range []string{"error: ", "fatal: "} {
			line = strings.TrimPrefix(line, p)
		}
		return line
	}
	return ""
}

// Pull pulls the checked-out branch from its upstream as the settings say; branches that diverged pull again
// merging or rebasing, as the user chooses.
func (a *app) Pull(repo string) { a.pull(repo, a.settings.Peek().DefaultPullMode) }

func (a *app) pull(repo string, mode shared.PullMode) {
	refs := a.refs.Peek()[repo]
	cur := currentBranch(&refs)
	switch {
	case cur == nil:
		a.toastWarning("Cannot pull: HEAD is detached")
		return
	case cur.Upstream == "":
		a.toastWarning(cur.Name + " has no upstream branch: set one from its menu")
		return
	}
	name, upstream := cur.Name, cur.Upstream
	var (
		res shared.OperationResult
		err error
	)
	a.runBusy("pull", repo, "Pulling…", func() { res, err = a.b.Pull(repo, shared.PullOptions{Mode: mode, OpID: a.newOpID("pull")}) }, func() {
		a.markFetched(repo)
		a.refresh(repo)
		a.loadRefs(repo)
		if err != nil {
			a.toastError(err)
			return
		}
		if mode == shared.PullFFOnly && !res.OK && len(res.Conflicts) == 0 && divergedMessage.MatchString(res.Message) {
			const rebase, merge = "Pull (rebase): replay your local commits on top of the remote ones", "Pull (merge): create a merge commit"
			q := &question{title: "Branches have diverged", message: name + " and " + upstream + " have diverged and cannot be fast-forwarded.", choices: []string{rebase, merge}, choiceLabel: "Pull", confirm: "Pull"}
			q.onConfirm = func(how string) {
				if how == merge {
					a.pull(repo, shared.PullMerge)
				} else {
					a.pull(repo, shared.PullRebase)
				}
			}
			a.ask(q)
			return
		}
		success := "Pulled " + upstream + " into " + name
		if strings.Contains(strings.ToLower(res.Message), "up to date") {
			success = name + " is already up to date"
		}
		a.operationDone(repo, res, success)
	})
}

var divergedMessage = regexp.MustCompile(`(?i)not possible to fast-forward|diverg`)

// Push pushes a branch (the checked-out one for ""): one without an upstream to the remote chosen, setting
// it up; one behind its upstream, or refused by its lease, only once the user agrees to overwrite.
func (a *app) Push(repo, branch string) {
	tab := a.repoTab(repo)
	var remotes []string
	if tab != nil && tab.Info != nil {
		for _, r := range tab.Info.Remotes {
			remotes = append(remotes, r.Name)
		}
	}
	if len(remotes) == 0 {
		a.toastWarning("This repository has no remotes")
		return
	}
	refs := a.refs.Peek()[repo]
	if branch == "" {
		if cur := currentBranch(&refs); cur != nil {
			branch = cur.Name
		}
	}
	if branch == "" {
		a.toastWarning("Cannot push: HEAD is detached")
		return
	}
	var ref shared.Ref
	for _, b := range refs.Branches {
		if b.Name == branch {
			ref = b
		}
	}
	if ref.Upstream == "" {
		def := a.defaultRemote(repo)
		q := &question{title: "Push " + branch, message: branch + " has no upstream. Choose where to push it:", choices: remotes, choiceLabel: "Remote", confirm: "Push"}
		for i, r := range remotes {
			if r == def {
				q.choice = i
			}
		}
		q.onConfirm = func(remote string) {
			a.push(repo, branch, shared.PushOptions{Branch: branch, Remote: remote, RemoteBranch: branch, SetUpstream: true}, remote+"/"+branch)
		}
		a.ask(q)
		return
	}
	opts := shared.PushOptions{Branch: branch}
	// Behind its upstream, a plain push can only be refused: offer the force push at once.
	if behind := deref(ref.Behind); behind > 0 && !ref.UpstreamGone {
		message := fmt.Sprintf("%s has %d commit%s that %s does not have. Force pushing replaces %s with your local %s and removes them from the remote for everyone.", ref.Upstream, behind, plural(behind), branch, ref.Upstream, branch)
		a.confirmAction("Force push "+branch+"?", message, "Force push", true, func() {
			opts.Force = shared.ForcePushWithLease
			a.push(repo, branch, opts, ref.Upstream)
		})
		return
	}
	a.push(repo, branch, opts, ref.Upstream)
}

var pushRejectedRe = regexp.MustCompile(`(?i)rejected|non-fast-forward|fetch first|stale info`)
var leaseRefusedRe = regexp.MustCompile(`(?i)force push refused|stale info|remote ref updated since checkout`)

// push runs a push, offering to overwrite what someone else pushed when the lease refuses.
func (a *app) push(repo, branch string, opts shared.PushOptions, dest string) {
	opts.OpID = a.newOpID("push")
	var err error
	a.runBusy("push", repo, "Pushing…", func() { err = a.b.Push(repo, opts) }, func() {
		a.refresh(repo)
		a.loadRefs(repo)
		switch {
		case err == nil:
			msg := "Pushed " + branch + " to " + dest
			if opts.Force == shared.ForcePushWithLease || opts.Force == shared.ForcePushForce {
				a.toastSuccess("Force pushed " + branch)
			} else if a.shouldOfferPullRequest(repo, branch) {
				noun := "pull request"
				if d := a.pulls.Peek()[repo].Data; d != nil {
					noun = pullNoun(d.Provider, false)
				}
				a.notify(toastSuccess, msg, toastOpts{action: "Create " + noun, onAction: func() { a.StartPullRequest(repo, branch, "") }})
			} else {
				a.toastSuccess(msg)
			}
			a.loadPulls(repo, true)
		case opts.Force == "" && pushRejectedRe.MatchString(shared.DescribeError(err)+errorDetail(err)):
			a.confirmAction("Push rejected", dest+" has commits that "+branch+" does not have. Force pushing replaces "+dest+" with your local "+branch+" and removes them from the remote for everyone.", "Force push", true, func() {
				opts.Force = shared.ForcePushWithLease
				a.push(repo, branch, opts, dest)
			})
		case opts.Force == shared.ForcePushWithLease && leaseRefusedRe.MatchString(shared.DescribeError(err)+errorDetail(err)):
			a.confirmAction("Someone else pushed to this branch", "The remote has commits that your local "+branch+" never contained. Overwriting removes them from the remote for everyone. Pull and review them first unless you are sure.", "Overwrite remote commits", true, func() {
				opts.Force = shared.ForcePushForce
				a.push(repo, branch, opts, dest)
			})
		default:
			a.toastError(err)
		}
	})
}

// FetchAll fetches every remote, pruning the branches deleted there.
func (a *app) FetchAll(repo string) {
	a.fetch(repo, shared.FetchOptions{All: true, Prune: true, OpID: a.newOpID("fetch")}, "Fetched all remotes", false)
}

// FetchRemote fetches one remote.
func (a *app) FetchRemote(repo, name string) {
	a.fetch(repo, shared.FetchOptions{Remote: name, Prune: true, OpID: a.newOpID("fetch")}, "Fetched "+name, false)
}

// fetch runs a fetch, unless one runs already; a quiet one (auto-fetch) says nothing, not even its errors.
func (a *app) fetch(repo string, opts shared.FetchOptions, success string, quiet bool) {
	a.fetchThen(repo, opts, func(err error) {
		switch {
		case quiet:
		case err != nil:
			a.toastError(err)
		default:
			a.toastSuccess(success)
		}
	})
}

// fetchThen fetches, unless a fetch runs already, then calls then with how it went.
func (a *app) fetchThen(repo string, opts shared.FetchOptions, then func(error)) {
	if a.fetching[repo] {
		return
	}
	a.fetching[repo] = true
	var came []incoming.Commits
	var err error
	label := "Fetching…"
	if opts.Remote != "" {
		label = "Fetching " + opts.Remote + "…"
	}
	a.runBusy("fetch", repo, label, func() {
		before, unknown := a.b.Refs(repo)
		if err = a.b.Fetch(repo, opts); err != nil || unknown != nil {
			return
		}
		if after, err := a.b.Refs(repo); err == nil {
			came = incoming.Between(before, after)
		}
	}, func() {
		a.tellIncoming(repo, came)
		a.fetching[repo] = false
		if err == nil {
			a.markFetched(repo)
		}
		then(err)
		a.loadRefs(repo)
	})
}

// tellIncoming notifies the commits a fetch brought to a repository's branches.
func (a *app) tellIncoming(repo string, came []incoming.Commits) {
	st := a.settings.Peek()
	if len(came) == 0 || !st.NotifyNewCommits || a.notifyCommits == nil {
		return
	}
	title := folderName(repo)
	if g := settingsGroupOf(st.TabGroups, repo); g != nil && g.Name != "" {
		title += " · " + g.Name
	}
	a.notifyCommits(title, incoming.Text(came), repo)
}

// markFetched remembers when a repository was fetched last, for the status bar.
func (a *app) markFetched(repo string) {
	m := maps.Clone(a.fetchedAt.Peek())
	m[repo] = time.Now()
	a.fetchedAt.Set(m)
}

// autoFetch fetches the open repositories with remotes every AutoFetchMinutes, quietly; it ticks every
// minute, moving now on for the status bar's "fetched … ago".
func (a *app) autoFetch() {
	minutes := a.settings.Peek().AutoFetchMinutes
	if minutes > 0 {
		for _, t := range a.tabs.Peek() {
			if len(t.Info.Remotes) > 0 && time.Since(a.fetchedAt.Peek()[t.Path]) >= time.Duration(minutes)*time.Minute {
				a.fetch(t.Path, shared.FetchOptions{All: true, Prune: true}, "", true)
			}
		}
	}
	a.now.Set(time.Now())
	a.window.After(time.Minute, a.autoFetch)
}
