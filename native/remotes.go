package main

// The remotes of a repository (RemotesModal.tsx): the list with each one's URLs, fetching, editing, renaming and
// removing one, and adding one.

import (
	"maps"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	remotesHead   = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Padding(6, 8), s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.BorderStrong), s.FontSize(fsXS), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(tk.Text2))
	remotesRow    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Padding(8), s.Width(s.Fill), s.Align(s.Start), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.Hover(s.Background(tk.Bg3)))
	remotesURL    = s.Of(s.Font(fontMono), s.FontSize(fsSM), s.TextColor(tk.Text1), s.MaxLines(1), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(tk.Text0)))
	remotesAction = s.Of(s.Width(26), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg4), s.TextColor(tk.Text0)))
	remotesDanger = s.Of(remotesAction, s.Hover(s.Background(tk.Danger.Alpha(0.12)), s.TextColor(tk.Danger)))
)

// remoteNameSet is the names of a repository's remotes, as validateRemoteName takes them.
func remoteNameSet(info shared.RepoInfo) map[string]bool {
	out := map[string]bool{}
	for _, r := range info.Remotes {
		out[r.Name] = true
	}
	return out
}

// ManageRemotes opens a repository's remotes.
func (a *app) ManageRemotes(repo string) { a.remotesFor.Set(repo) }

// AddRemote asks the name and URL of a remote to add.
func (a *app) AddRemote(repo string) { a.addRemoteFor.Set(repo) }

// EditRemoteURL asks a remote's new URL; an unchanged one changes nothing.
func (a *app) EditRemoteURL(repo, name, url string) {
	q := &question{title: "Edit URL of " + name, confirm: "Save"}
	q.field.label, q.field.value, q.field.placeholder, q.field.mono = "Remote URL", url, "git@github.com:org/repo.git", true
	q.field.validate = validateCloneURL
	q.onConfirm = func(u string) {
		if u = strings.TrimSpace(u); u == "" || u == url {
			return
		}
		a.act(repo, name+" now points at "+u, func() error { return a.b.SetRemoteURL(repo, name, u) })
	}
	a.ask(q)
}

// RenameRemote asks a remote's new name.
func (a *app) RenameRemote(repo, name string) {
	existing := remoteNameSet(a.tabInfo(repo))
	q := &question{title: "Rename remote " + name, confirm: "Rename"}
	q.field.label, q.field.value, q.field.mono = "New name", name, true
	q.field.validate = func(v string) string { return validateRemoteName(v, name, existing) }
	q.onConfirm = func(to string) {
		if to = strings.TrimSpace(to); to == name {
			return
		}
		a.act(repo, "Renamed "+name+" to "+to, func() error { return a.b.RenameRemote(repo, name, to) })
	}
	a.ask(q)
}

// RemoveRemote removes a remote, and its remote-tracking branches, once confirmed.
func (a *app) RemoveRemote(repo, name string) {
	a.confirmAction("Remove remote "+name+"?", "Its remote-tracking branches go too. Nothing changes on the server.", "Remove", true, func() {
		a.act(repo, "Removed remote "+name, func() error { return a.b.RemoveRemote(repo, name) })
	})
}

// remotesDialog lists the remotes of the repository remotesFor names.
func (a *app) remotesDialog() {
	ui.DialogFor(a.remotesFor, func(repo string, panel ui.Element) {
		// working is the remote a row action runs on, "" when none does.
		working := ui.NewSignal("")
		remotes := ui.NewMemoFunc(func() []shared.RemoteInfo { return a.tabInfo(repo).Remotes }, slices.Equal[[]shared.RemoteInfo])
		fetchOne := func(name string) {
			if a.fetching[repo] {
				a.toast("A fetch is already in progress")
				return
			}
			working.Set(name)
			a.fetching[repo] = true
			var err error
			a.run(func() {
				err = a.b.Fetch(repo, shared.FetchOptions{Remote: name, Prune: true, OpID: a.newOpID("fetch")})
			}, func() {
				a.fetching[repo] = false
				working.Set("")
				if err != nil {
					a.toast(shared.DescribeError(err))
					return
				}
				a.markFetched(repo)
				a.toast("Fetched " + name)
				a.loadRefs(repo)
			})
		}
		panel.Label("Remotes").Style(s.Width(760), s.MaxWidth(760), s.Gap(14))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icon("network")).Style(s.Width(16), s.Height(16))
			ui.Text("Remotes").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
			ui.Text(func() string { return "· " + a.tabInfo(repo).Name }).Style(s.FontSize(fsLG), s.TextColor(tk.Text2))
		})
		ui.Show(func() bool { return len(remotes.Get()) == 0 }, func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Padding(24, 16), s.Width(s.Fill)).Children(func() {
				ui.Icon(icon("network")).Style(s.Width(28), s.Height(28), s.TextColor(tk.Text3))
				ui.Text("No remotes").Style(s.FontWeight(s.Semibold))
				ui.Text("Add a remote (for example origin) to push and pull. Any host works: GitHub, GitLab, Bitbucket, Azure DevOps or your own server.").
					Style(s.TextColor(tk.Text2), s.TextAlign(s.Center), s.LineHeight(1.45))
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Row().Style(remotesHead).Children(func() {
					ui.Text("NAME").Style(s.Width(160), s.NoShrink(true))
					ui.Text("URL").Style(s.Grow(1))
				})
				ui.For(remotes, func(r shared.RemoteInfo) string { return r.Name }, func(r shared.RemoteInfo) {
					ui.Row().Style(remotesRow).Children(func() {
						ui.Row().Style(s.Width(160), s.NoShrink(true), s.Gap(6), s.Align(s.Center), s.MinHeight(24)).Children(func() {
							ui.Text(r.Name).Style(s.FontWeight(s.Semibold), s.MaxLines(1), s.Shrink(1))
							if host := urlHost(r.FetchURL); host != "" {
								if p := hostingProvider(host, false); p != "" {
									ui.Text(p).Style(credTag)
								}
							}
						})
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Overflow(s.Clip), s.Gap(4), s.Padding(4, 0)).Children(func() {
							url := r.FetchURL
							if url == "" {
								ui.Text("(no URL)").Style(s.FontSize(fsSM), s.TextColor(tk.Text3))
							} else {
								ui.ButtonBase().Label(url).Tooltip(url+"\nClick to copy").Style(s.Width(s.Fill), s.MinWidth(0)).
									OnClick(func() { a.CopyText(url, "URL copied") }).Children(func() { ui.Text(url).Style(remotesURL, s.Width(s.Fill)) })
							}
							if r.PushURL != "" && r.PushURL != r.FetchURL {
								push := r.PushURL
								ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
									ui.Text("push").Style(credTag, s.Background(tk.Bg4), s.TextColor(tk.Text2))
									ui.ButtonBase().Label(push).Tooltip(push+"\nClick to copy").Style(s.Width(s.Fill), s.MinWidth(0)).
										OnClick(func() { a.CopyText(push, "URL copied") }).Children(func() { ui.Text(push).Style(remotesURL, s.Width(s.Fill)) })
								})
							}
						})
						ui.Row().Style(s.Width(124), s.NoShrink(true), s.Justify(s.End), s.Gap(2)).Children(func() {
							ui.Show(func() bool { return working.Get() == r.Name }, func() {
								ui.Spinner().Style(s.Width(14), s.Height(14), s.Margin(5, 8))
							}, func() {
								busy := func() bool { return working.Get() != "" }
								action := func(label, iconName string, look s.Attr, run func()) {
									ui.ButtonBase().Label(label).Tooltip(label).Style(look).Disabled(busy).OnClick(run).
										Children(func() { ui.Icon(icon(iconName)).Style(s.Width(13), s.Height(13)) })
								}
								action("Fetch "+r.Name, "refresh-cw", remotesAction, func() { fetchOne(r.Name) })
								action("Edit URL of "+r.Name, "pencil", remotesAction, func() { a.EditRemoteURL(repo, r.Name, r.FetchURL) })
								action("Rename "+r.Name, "text-cursor-input", remotesAction, func() { a.RenameRemote(repo, r.Name) })
								action("Remove "+r.Name, "trash", remotesDanger, func() { a.RemoveRemote(repo, r.Name) })
							})
						})
					})
				})
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Button("Fetch all").Disabled(func() bool { return len(remotes.Get()) == 0 }).OnClick(func() { a.FetchAll(repo) })
			ui.Box().Style(s.Grow(1))
			ui.Button("Close").OnClick(func() { a.remotesFor.Set("") })
			ui.PrimaryButton("Add remote").OnClick(func() { a.AddRemote(repo) })
		})
	})
}

// addRemoteDialog asks the name and URL of a remote to add to the repository addRemoteFor names, and fetches it
// after when asked.
func (a *app) addRemoteDialog() {
	ui.DialogFor(a.addRemoteFor, func(repo string, panel ui.Element) {
		existing := remoteNameSet(a.tabInfo(repo))
		first := "origin"
		switch {
		case existing["origin"] && existing["upstream"]:
			first = ""
		case existing["origin"]:
			first = "upstream"
		}
		name, url := ui.NewSignal(first), ui.NewSignal("")
		fetch := ui.NewSignal(true)
		touched := ui.NewSignal(false)
		nameProblem := func() string {
			if !touched.Get() && name.Get() == first {
				return ""
			}
			return validateCloneRemoteName(name.Get(), slices.Collect(maps.Keys(existing)))
		}
		urlProblem := func() string {
			if !touched.Get() {
				return ""
			}
			return validateCloneURL(url.Get())
		}
		submit := func() {
			touched.Set(true)
			if nameProblem() != "" || urlProblem() != "" {
				return
			}
			n, u, then := strings.TrimSpace(name.Peek()), strings.TrimSpace(url.Peek()), fetch.Peek()
			a.addRemoteFor.Set("")
			var err error
			a.run(func() {
				if err = a.b.AddRemote(repo, n, u); err == nil && then {
					err = a.b.Fetch(repo, shared.FetchOptions{Remote: n, Prune: true, OpID: a.newOpID("fetch")})
				}
			}, func() {
				a.refresh(repo)
				switch {
				case err != nil:
					a.toast(shared.DescribeError(err))
				case then:
					a.markFetched(repo)
					a.toast("Added and fetched " + n)
				default:
					a.toast("Added remote " + n)
				}
			})
		}
		field := func(label, placeholder string, value *ui.Signal[string], problem func() string, focus bool) {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text(label).Style(fieldLabel)
				in := ui.TextInput(value).Placeholder(placeholder).OnSubmit(submit)
				in.Label(label).Style(s.Width(s.Fill), s.Font(fontMono), s.FontSize(fsSM))
				if focus {
					in.Focus()
				}
				ui.Show(func() bool { return problem() != "" }, func() { ui.Text(problem).Style(fieldError) })
			})
		}
		panel.Label("Add remote").Style(s.Width(460), s.Gap(14))
		ui.Text("Add remote").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		ui.Text("HTTPS and SSH URLs work for public and private repositories.").Style(s.TextColor(tk.Text1))
		field("Name", "", name, nameProblem, false)
		field("URL", "git@github.com:org/repo.git", url, urlProblem, true)
		ui.Checkbox(fetch, "Fetch after adding")
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.addRemoteFor.Set("") })
			ui.PrimaryButton("Add remote").OnClick(submit).Disabled(func() bool { return nameProblem() != "" || urlProblem() != "" })
		})
	})
}
