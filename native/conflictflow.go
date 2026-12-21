package main

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
	"path"
	"time"
)

type continueOffer struct {
	state  shared.RepoOperationState
	toast  ui.Toast
	id     string
	cancel func()
}

func (a *app) dismissContinue(repo string) {
	if o := a.continueOffers[repo]; o != nil {
		delete(a.continueOffers, repo)
		if o.cancel != nil {
			o.cancel()
			a.window.CloseToast(o.id)
		}
	}
}
func (a *app) checkContinue(repo string) {
	if o := a.continueOffers[repo]; o != nil && (a.repoStateOf(repo) != o.state || len(a.status.Peek()[repo].Conflicted) > 0) {
		a.dismissContinue(repo)
	}
}
func (a *app) expireContinue(repo string, o *continueOffer) {
	if a.continueOffers[repo] == o {
		delete(a.continueOffers, repo)
	}
}
func (a *app) offerContinue(repo string) {
	a.dismissContinue(repo)
	state := a.repoStateOf(repo)
	noun := operationNouns[state]
	const msg = "All conflicts resolved"
	if noun == "" || state == shared.RepoOperationStateBisect {
		a.toastSuccess(msg)
		return
	}
	if a.continueOffers == nil {
		a.continueOffers = make(map[string]*continueOffer)
	}
	o := &continueOffer{state: state}
	a.continueOffers[repo] = o
	o.toast = ui.Toast{Title: msg, Type: string(toastSuccess), Timeout: 10 * time.Second, Action: "Continue " + noun, OnAction: func() {
		if a.continueOffers[repo] != o || a.repoStateOf(repo) != state || len(a.status.Peek()[repo].Conflicted) > 0 {
			a.toast("Nothing to continue: the " + noun + " is no longer in progress")
			return
		}
		a.ContinueOperation(repo)
	}}
	if a.window != nil {
		o.id = a.window.AddToast(o.toast)
		o.cancel = a.window.After(o.toast.Timeout, func() { a.expireContinue(repo, o) })
	}
}

func (a *app) afterResolve(repo, file string, order []string, quiet bool) {
	if a.repoTab(repo) == nil {
		return
	}
	remaining := a.conflictedPaths(repo)
	here := a.conflictOpen.Peek()[repo] == file
	if next := nextConflictPath(order, file, remaining); next != "" {
		if !quiet {
			a.toastSuccess("Resolved " + path.Base(file) + " · " + pluralize(len(remaining), "conflicted file", "conflicted files") + " left")
		}
		if here {
			a.OpenConflict(repo, next)
		}
		return
	}
	if here {
		a.closeConflict(repo)
		a.selectRow(repo, selection{Kind: selectWip})
	}
	a.offerContinue(repo)
}

func isChangedOnDisk(err error, res shared.ConflictResolution) bool {
	return res.Kind == shared.ResolveContent && (res.Expected != nil || res.ExpectedAbsent) && codeOfErr(err) == shared.CodeConflict
}

func (a *app) markResolvedAndAdvance(repo, file string) {
	a.writeResolution(repo, file, true, func() error { return a.b.StageFiles(repo, []string{file}) }, a.toastError)
}

func (a *app) writeResolution(repo, file string, mark bool, write func() error, failed func(error)) {
	order := a.conflictedPaths(repo)
	var err error
	a.runBusy("resolve", repo, "Resolving "+path.Base(file)+"…", func() { err = write() }, func() {
		if err != nil {
			failed(err)
			return
		}
		if mark {
			a.toastSuccess("Marked " + path.Base(file) + " as resolved")
		}
		a.refresh(repo)
		a.loadStatus(repo, func() { a.afterResolve(repo, file, order, mark) })
	})
}

func (a *app) resolveConflict(repo, file string, res shared.ConflictResolution, reload func()) {
	a.writeResolution(repo, file, false, func() error { return a.b.ResolveConflict(repo, file, res) }, func(err error) {
		if !isChangedOnDisk(err, res) {
			a.toastError(err)
			return
		}
		q := &question{title: path.Base(file) + " changed on disk", message: "Saving now would replace changes made outside Adar.", danger: true, confirm: "Overwrite"}
		if reload != nil {
			q.choices = []string{"Reload from disk", "Overwrite"}
			q.confirm = "Continue"
		}
		q.onConfirm = func(choice string) {
			if reload != nil && choice != "Overwrite" {
				reload()
				return
			}
			a.resolveConflict(repo, file, shared.ConflictResolution{Kind: shared.ResolveContent, Content: res.Content}, nil)
		}
		a.ask(q)
	})
}
