package main

// Creating a pull request (src/renderer/src/components/pulls/CreatePullDialog.tsx): the branch and the one it goes
// into, a title and a description written from the branch's commits, pushed first when the remote does not have them.

import (
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pullTitleMax is the longest title the dialog takes.
const pullTitleMax = 256

// createPullTarget is what the create dialog starts from.
type createPullTarget struct {
	Repo, Head, Base string
}

// StartPullRequest opens the create dialog for head (the checked-out branch when ""), or shows its pull request
// when it has one; it turns pull requests on first when they are off.
func (a *app) StartPullRequest(repo, head, base string) {
	tab := a.repoTab(repo)
	if tab == nil || tab.Info == nil {
		return
	}
	h, ok := repoHosting(*tab.Info, knownServersOf(a.settings.Peek()))
	if !ok {
		a.toastWarning("This repository has no GitHub, GitLab, Bitbucket or Azure DevOps remote")
		return
	}
	if !hostingOn(h, a.conns.Peek()) {
		a.openConnect(repo, func() { a.StartPullRequest(repo, head, base) })
		return
	}
	if head == "" {
		if cur := currentBranch(tab.Refs); cur != nil {
			head = cur.Name
		}
	}
	if head == "" {
		a.toastWarning("Check out a branch to create a " + pullNoun(h.Provider, false) + " from it")
		return
	}
	data := a.pulls.Peek()[repo].Data
	if data == nil {
		a.loadPulls(repo, true)
		a.toastWarning("The " + pullNoun(h.Provider, true) + " are still loading: try again in a moment")
		return
	}
	if pr, ok := indexPulls(data, tab.Refs).byLocal[head]; ok && (pr.State == shared.PullStateOpen || pr.State == shared.PullStateDraft) {
		a.selectPull(repo, pr.Number)
		a.toast(head + " already has " + pullNoun(pr.Provider, false) + " " + pullRef(pr))
		return
	}
	a.createPullFor.Set(&createPullTarget{Repo: repo, Head: head, Base: base})
}

// createPullDialog is the dialog that creates a pull request.
func (a *app) createPullDialog() {
	open := ui.NewSignal(false)
	ui.Watch(func() bool { return a.createPullFor.Get() != nil }, func(on, _ bool) { open.Set(on) })
	ui.Watch(open.Get, func(on, _ bool) {
		if !on {
			a.createPullFor.Set(nil)
		}
	})
	ui.Dialog(open, func(panel ui.Element) {
		t := ui.Untrack(a.createPullFor.Get)
		if t == nil {
			return
		}
		a.createPullForm(*t, open, panel)
	})
}

// createPullForm is the create dialog's content.
func (a *app) createPullForm(t createPullTarget, open *ui.Signal[bool], panel ui.Element) {
	repo := t.Repo
	data := a.pulls.Peek()[repo].Data
	refs := a.refs.Peek()[repo]
	remote := ""
	provider := shared.HostingProviderGithub
	if data != nil {
		remote, provider = data.Remote, data.Provider
	}
	noun := pullNoun(provider, false)
	var locals []string
	for _, b := range refs.Branches {
		locals = append(locals, b.Name)
	}
	var bases []string
	for _, r := range refs.Remotes {
		if name, ok := strings.CutPrefix(r.Name, remote+"/"); ok && !r.IsSymbolic {
			bases = append(bases, name)
		}
	}
	if data != nil {
		if i := slices.Index(bases, data.DefaultBranch); i > 0 {
			bases = append([]string{data.DefaultBranch}, slices.Delete(bases, i, i+1)...)
		}
	}
	head := ui.NewSignal(t.Head)
	var initialBase string
	if slices.Contains(bases, t.Base) {
		initialBase = t.Base
	} else if len(bases) > 0 {
		initialBase = bases[0]
	}
	base := ui.NewSignal(initialBase)
	title, body := ui.NewSignal(""), ui.NewSignal("")
	editedTitle, editedBody := false, false
	draft := ui.NewSignal(false)
	commits := ui.NewSignalFunc[[]shared.Commit](nil, func(x, y []shared.Commit) bool { return false })
	loaded := ui.NewSignal(false)
	showCommits := ui.NewSignal(false)
	busy := ui.NewSignal(false)
	errText := ui.NewSignal("")
	// The branch's commits that the base does not have write the title and the description.
	ui.Watch(func() [2]string { return [2]string{head.Get(), base.Get()} }, func(hb, _ [2]string) {
		if hb[0] == "" || hb[1] == "" {
			return
		}
		loaded.Set(false)
		var page shared.CommitPage
		a.run(func() {
			page, _ = a.b.Log(repo, shared.LogOptions{Revisions: []string{hb[0], "^" + remote + "/" + hb[1]}, MaxCount: 100})
		}, func() {
			if head.Peek() != hb[0] || base.Peek() != hb[1] {
				return
			}
			commits.Set(page.Commits)
			loaded.Set(true)
			subjects := make([]string, len(page.Commits))
			for i, c := range page.Commits {
				subjects[i] = c.Subject
			}
			if !editedTitle {
				title.Set(suggestTitle(hb[0], subjects))
			}
			if !editedBody {
				body.Set(suggestBody(subjects))
			}
		})
	})
	plan := func() *pullPushPlan {
		for _, b := range refs.Branches {
			if b.Name == head.Get() {
				p := pushPlan(b, remote)
				return &p
			}
		}
		return nil
	}
	problem := func() string {
		p := plan()
		switch {
		case data == nil:
			return "The " + pullNoun(provider, true) + " of this repository could not be read."
		case head.Get() == "":
			return "Choose the branch to create the " + noun + " from."
		case base.Get() == "":
			return remote + " has no branches to merge into."
		case p != nil && p.kind == pullOtherRemote:
			return head.Get() + " tracks " + p.upstream + ". " + capitalPullNoun(provider, true) + " from other remotes are not supported yet."
		case p != nil && p.kind == pullPushBehind:
			return remote + "/" + p.head + " has " + pluralize(p.behind, "commit", "commits") + " that " + head.Get() + " does not have. Pull first."
		case p != nil && p.head == base.Get() || p == nil && head.Get() == base.Get():
			return "Choose two different branches."
		case loaded.Get() && len(commits.Get()) == 0:
			return head.Get() + " has no commits that " + base.Get() + " does not have."
		}
		return ""
	}
	pushes := func() bool {
		p := plan()
		return p != nil && (p.kind == pullPublish || p.kind == pullPushAhead)
	}
	submit := func() {
		if ui.Untrack(problem) != "" || strings.TrimSpace(title.Peek()) == "" || busy.Peek() {
			return
		}
		busy.Set(true)
		errText.Set("")
		p := *ui.Untrack(plan)
		opts := shared.CreatePullOptions{Head: p.head, Base: base.Peek(), Title: strings.TrimSpace(title.Peek()), Body: body.Peek(), Draft: draft.Peek()}
		h := head.Peek()
		var (
			pr  shared.PullRequest
			err error
		)
		label := "Creating " + noun + "…"
		if p.kind != pullPushNone {
			label = "Pushing…"
		}
		a.runBusy("push", repo, label, func() {
			switch p.kind {
			case pullPublish:
				err = a.b.Push(repo, shared.PushOptions{Branch: h, Remote: remote, RemoteBranch: p.head, SetUpstream: true, OpID: a.newOpID("push")})
			case pullPushAhead:
				err = a.b.Push(repo, shared.PushOptions{Branch: h, OpID: a.newOpID("push")})
			}
			if err == nil {
				pr, err = a.b.CreatePullRequest(repo, opts)
			}
		}, func() {
			busy.Set(false)
			a.refresh(repo)
			a.loadRefs(repo)
			if err != nil {
				errText.Set(shared.DescribeError(err))
				return
			}
			open.Set(false)
			a.notify(toastSuccess, "Created "+noun+" "+pullRef(pr), toastOpts{action: "Open on " + providerName(pr), onAction: func() { a.OpenURL(pr.URL) }})
			a.loadPulls(repo, true)
			a.selectPull(repo, pr.Number)
		})
	}
	panel.Label("Create "+noun).Style(s.Width(600), s.Gap(14))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Icon(icon("git-pull-request")).Style(s.Width(16), s.Height(16))
		ui.Text("Create "+noun).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
	})
	ui.Row().Style(s.Gap(10), s.Align(s.End), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(6), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.Text("From").Style(fieldLabel)
			ui.Select(head, locals).Label("From").Style(s.Width(s.Fill))
		})
		ui.Icon(icon("arrow-right")).Style(s.Width(16), s.Height(16), s.TextColor(tk.Text3), s.MarginBottom(8)).Label("into")
		ui.Column().Style(s.Gap(6), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.Text("Into").Style(fieldLabel)
			ui.Select(base, bases).Label("Into").Style(s.Width(s.Fill))
		})
	})
	ui.Show(func() bool { return problem() != "" }, func() {
		ui.Text(problem).Style(connectError)
	}, func() {
		ui.Show(pushes, func() {
			ui.Row().Style(connectPrivacy).Children(func() {
				ui.Icon(icon("upload")).Style(s.Width(15), s.Height(15), s.NoShrink(true))
				ui.Text(func() string {
					p := plan()
					if p.kind == pullPublish {
						return head.Get() + " is not on " + remote + " yet. Adar pushes it first."
					}
					verb, pron := "are", "them"
					if p.ahead == 1 {
						verb, pron = "is", "it"
					}
					return pluralize(p.ahead, "commit", "commits") + " on " + head.Get() + " " + verb + " not on " + remote + " yet. Adar pushes " + pron + " first."
				}).Style(s.Grow(1), s.MinWidth(0))
			})
		})
	})
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text("Title").Style(fieldLabel)
		in := ui.TextInput(title).OnChange(func() {
			editedTitle = true
			if t := title.Peek(); len(t) > pullTitleMax {
				title.Set(t[:pullTitleMax])
			}
		}).OnSubmit(submit)
		in.Label("Title").Style(s.Width(s.Fill))
		in.Focus()
	})
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
			ui.Text("Description").Style(fieldLabel)
			ui.Text("written from the branch's commits").Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
		})
		ui.TextArea(body).OnChange(func() { editedBody = true }).Label("Description").Style(s.Width(s.Fill), s.MinHeight(110), s.MaxHeight(240))
	})
	ui.Show(func() bool { return len(commits.Get()) > 0 }, func() {
		ui.ButtonBase().Label("Commits").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.FontSize(fsSM), s.TextColor(tk.Text2)).
			OnClick(func() { showCommits.Set(!showCommits.Peek()) }).Children(func() {
			ui.Icon(func() *ui.SVG {
				if showCommits.Get() {
					return icon("chevron-down")
				}
				return icon("chevron-right")
			}).Style(s.Width(13), s.Height(13))
			ui.Text(func() string {
				n := len(commits.Get())
				text := pluralize(n, "commit", "commits")
				if n >= 100 {
					text += " or more"
				}
				return text
			})
		})
		ui.Show(showCommits.Get, func() {
			ui.Column().Style(s.Gap(2), s.MaxHeight(140), s.Overflow(s.Scroll), s.Width(s.Fill)).Children(func() {
				for _, c := range ui.Untrack(commits.Get) {
					ui.Row().Style(s.Gap(10), s.FontSize(fsSM)).Children(func() {
						ui.Text(c.ShortSHA).Style(s.Font(fontMono), s.TextColor(tk.Text3), s.NoShrink(true))
						ui.Text(c.Subject).Style(s.MaxLines(1), s.TextColor(tk.Text1))
					})
				}
			})
		})
	})
	ui.Checkbox(draft, "Create as a draft · not ready for review yet")
	ui.Show(func() bool { return errText.Get() != "" }, func() { ui.Text(errText.Get).Style(connectError) })
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		where := remote
		if data != nil {
			where += " · " + data.Host + "/" + data.Owner + "/" + data.Name
		}
		ui.Text(where).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontSize(fsSM), s.TextColor(tk.Text3), s.Font(fontMono))
		ui.Button("Cancel").OnClick(func() { open.Set(false) })
		ui.PrimaryButton(func() string {
			if pushes() {
				return "Push and create"
			}
			return "Create " + noun
		}).Disabled(func() bool { return busy.Get() || problem() != "" || strings.TrimSpace(title.Get()) == "" }).OnClick(submit)
	})
}
