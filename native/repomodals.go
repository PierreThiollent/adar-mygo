package main

// Starting and cloning a repository (src/renderer/src/components/modals/RepoModals.tsx).

import (
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	fieldLabel = s.Of(s.FontSize(fsSM), s.FontWeight(s.Medium), s.TextColor(tk.Text1))
	fieldError = s.Of(s.FontSize(fsSM), s.TextColor(tk.Danger))
	fieldHint  = s.Of(s.FontSize(fsSM), s.TextColor(tk.Text2))
	dialogHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.FontSize(fsLG), s.FontWeight(s.Semibold))
)

// textField is a labelled text input, with its error (once the user tried) or its hint under it.
func textField(label string, value *ui.Signal[string], placeholder string, mono bool, problem func() string, hint func() string) {
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(fieldLabel)
		in := ui.TextInput(value).Placeholder(placeholder)
		look := s.Of(s.Width(s.Fill))
		if mono {
			look = s.Of(look, s.Font(fontMono), s.FontSize(fsSM))
		}
		in.Label(label).Style(look)
		ui.Show(func() bool { return problem() != "" }, func() {
			ui.Text(problem).Style(fieldError)
		}, func() {
			if hint != nil {
				ui.Text(hint).Style(fieldHint)
			}
		})
	})
}

// pathField is a folder field with a button that picks the folder.
func (a *app) pathField(label string, value *ui.Signal[string], title string, problem func() string, hint func() string) {
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(fieldLabel)
		ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			ui.TextInput(value).Label(label).Style(s.Grow(1), s.Font(fontMono), s.FontSize(fsSM))
			ui.Button("Choose…").OnClick(func() {
				var picked string
				a.run(func() {
					picked, _ = a.b.PickDirectory(shared.PickDirectoryOptions{Title: title, DefaultPath: expandHome(value.Peek(), a.info.Peek().HomeDir)})
				}, func() {
					if picked != "" {
						value.Set(picked)
					}
				})
			})
		})
		ui.Show(func() bool { return problem() != "" }, func() { ui.Text(problem).Style(fieldError) }, func() {
			ui.Text(hint).Style(fieldHint)
		})
	})
}

// parentProblem says what is wrong with a parent folder typed, "" when nothing.
func parentProblem(p string) string {
	switch p = strings.TrimSpace(p); {
	case p == "":
		return "Choose a folder"
	case !isAbsolutePath(p):
		return "Use an absolute path (e.g. ~/Projects)"
	}
	return ""
}

// defaultParent is where new repositories go: the last folder used, else ~/Projects.
func (a *app) defaultParent() string {
	if p := a.lastParent.Peek(); p != "" {
		return p
	}
	if home := a.info.Peek().HomeDir; home != "" {
		return joinPath(home, "Projects")
	}
	return ""
}

// initDialog starts a local repository.
func (a *app) initDialog() {
	ui.Dialog(a.initOpen, func(panel ui.Element) {
		panel.Label("Start a local repository").Style(s.Width(520), s.Gap(16))
		name := ui.NewSignal("")
		parent := ui.NewSignal(a.defaultParent())
		branch := ui.NewSignal("main")
		touched := ui.NewSignal(false)
		busy := ui.NewSignal(false)
		nameProblem := func() string {
			if !touched.Get() {
				return ""
			}
			return validateFolderName(name.Get())
		}
		target := func() string {
			return joinPath(expandHome(normalizePathInput(parent.Get()), a.info.Get().HomeDir), strings.TrimSpace(name.Get()))
		}
		submit := func() {
			touched.Set(true)
			if validateFolderName(name.Peek()) != "" || parentProblem(parent.Peek()) != "" || strings.TrimSpace(branch.Peek()) == "" || busy.Peek() {
				return
			}
			busy.Set(true)
			a.lastParent.Set(strings.TrimSpace(parent.Peek()))
			dir := ui.Untrack(target)
			var (
				info shared.RepoInfo
				err  error
			)
			a.run(func() {
				info, err = a.b.InitRepo(dir, shared.InitRepoOptions{InitialBranch: strings.TrimSpace(branch.Peek())})
			}, func() {
				busy.Set(false)
				if err != nil {
					a.toast(shared.DescribeError(err))
					return
				}
				a.initOpen.Set(false)
				a.showTab(info)
				a.refreshRecent()
			})
		}
		ui.Row().Style(dialogHead).Children(func() {
			ui.Icon(icon("folder-plus")).Style(s.Width(16), s.Height(16))
			ui.Text("Start a local repository")
		})
		textField("Name", name, "my-project", true, nameProblem, nil)
		a.pathField("Initialize in", parent, "Choose the parent folder", func() string {
			if !touched.Get() {
				return ""
			}
			return parentProblem(parent.Get())
		}, func() string {
			if strings.TrimSpace(name.Get()) != "" && parentProblem(parent.Get()) == "" {
				return tildify(target(), a.info.Get().HomeDir)
			}
			return "The new folder is created inside this one."
		})
		textField("Initial branch", branch, "main", true, func() string {
			if strings.TrimSpace(branch.Get()) == "" {
				return "Branch name is required"
			}
			return ""
		}, func() string { return "Usually main or master." })
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.initOpen.Set(false) })
			ui.PrimaryButton("Create repository").OnClick(submit).Disabled(busy)
		})
	})
}

// cloneDialog clones a repository, showing git's progress.
func (a *app) cloneDialog() {
	ui.Dialog(a.cloneOpen, func(panel ui.Element) {
		panel.Label("Clone a repository").Style(s.Width(560), s.Gap(16))
		url := ui.NewSignal("")
		name := ui.NewSignal("")
		nameEdited := false
		parent := ui.NewSignal(a.defaultParent())
		touched := ui.NewSignal(false)
		cloning := ui.NewSignal(false)
		submit := func() {
			touched.Set(true)
			if validateCloneURL(url.Peek()) != "" || validateFolderName(name.Peek()) != "" || parentProblem(parent.Peek()) != "" || cloning.Peek() {
				return
			}
			cloning.Set(true)
			a.lastParent.Set(strings.TrimSpace(parent.Peek()))
			a.progress.Set("")
			u, dir, folder := strings.TrimSpace(url.Peek()), expandHome(normalizePathInput(parent.Peek()), a.info.Peek().HomeDir), strings.TrimSpace(name.Peek())
			var (
				info shared.RepoInfo
				err  error
			)
			a.run(func() {
				info, err = a.b.CloneRepo(u, dir, shared.CloneOptions{DirName: folder, OpID: a.newOpID("clone")})
			}, func() {
				cloning.Set(false)
				if err != nil {
					a.toast(shared.DescribeError(err))
					return
				}
				a.cloneOpen.Set(false)
				a.showTab(info)
				a.refreshRecent()
			})
		}
		ui.Row().Style(dialogHead).Children(func() {
			ui.Icon(icon("download")).Style(s.Width(16), s.Height(16))
			ui.Text("Clone a repository")
		})
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text("Repository URL").Style(fieldLabel)
			in := ui.TextInput(url).Placeholder("https://github.com/org/repo.git or git@github.com:org/repo.git").OnChange(func() {
				if !nameEdited {
					name.Set(repoNameFromURL(url.Peek()))
				}
			})
			in.Label("Repository URL").Style(s.Width(s.Fill), s.Font(fontMono), s.FontSize(fsSM))
			ui.Text(func() string {
				if touched.Get() || strings.TrimSpace(url.Get()) != "" {
					if p := validateCloneURL(url.Get()); p != "" {
						return p
					}
				}
				return cloneURLWarning(url.Get())
			}).Style(s.Dynamic(func() s.Attr {
				if validateCloneURL(url.Get()) != "" {
					return fieldError
				}
				return s.Of(fieldHint, s.TextColor(tk.Warning))
			}))
		})
		a.pathField("Clone into", parent, "Choose where to clone", func() string {
			if !touched.Get() {
				return ""
			}
			return parentProblem(parent.Get())
		}, func() string {
			if strings.TrimSpace(name.Get()) == "" {
				return "The repository's folder is created inside this one."
			}
			return tildify(joinPath(expandHome(normalizePathInput(parent.Get()), a.info.Get().HomeDir), strings.TrimSpace(name.Get())), a.info.Get().HomeDir)
		})
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			ui.Text("Folder name").Style(fieldLabel)
			ui.TextInput(name).OnChange(func() { nameEdited = true }).Label("Folder name").Style(s.Width(s.Fill), s.Font(fontMono), s.FontSize(fsSM))
		})
		ui.Show(cloning, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(fsSM), s.TextColor(tk.Text1)).Children(func() {
				ui.Spinner().Style(s.Width(14), s.Height(14))
				ui.Text(func() string {
					if p := a.progress.Get(); p != "" {
						return p
					}
					return "Cloning…"
				}).Style(s.MaxLines(1))
			})
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.cloneOpen.Set(false) })
			ui.PrimaryButton("Clone").OnClick(submit).Disabled(cloning)
		})
	})
}
