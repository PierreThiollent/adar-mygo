package main

// The adar command and the app Markdown files open with, on macOS (src/renderer/src/actions/cli.tsx and
// markdown.tsx): installed from the menu, the palette or the settings.

import (
	"errors"
	"path/filepath"
	"runtime"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// onMac tells whether Adar runs on macOS.
func onMac() bool { return runtime.GOOS == "darwin" }

func onWindows() bool { return runtime.GOOS == "windows" }

// installCli links the adar command into the PATH, over another program of that name when force; done runs after.
func (a *app) installCli(force bool, done func()) {
	var st shared.CliStatus
	var err error
	a.run(func() { st, err = a.b.CliInstall(shared.CliInstallOptions{Force: force}) }, func() {
		if done != nil {
			done()
		}
		var failure *shared.AdarError
		switch {
		case errors.As(err, &failure) && failure.Code == shared.CodeCancelled:
		case errors.As(err, &failure) && failure.Code == shared.CodeInvalidArgument && len(failure.Details) > 0:
			a.confirmAction("Replace the existing \"adar\" command?", "Another command named adar is already installed: "+failure.Details[0], "Replace it", true, func() { a.installCli(true, done) })
		case err != nil:
			a.toastError(err)
		case st.InstalledAt == nil:
			a.toastError(errors.New("could not install the adar command"))
		case st.OnPath:
			a.toastSuccess("Installed " + *st.InstalledAt + ". Run \"adar\" in any repository folder to open it in Adar.")
		default:
			a.notify(toastWarning, "Installed "+*st.InstalledAt+", but "+filepath.Dir(*st.InstalledAt)+" is not on your PATH. Add it to your shell profile to use \"adar\".", toastOpts{sticky: true})
		}
	})
}

// uninstallCli removes the adar command; done runs after.
func (a *app) uninstallCli(done func()) {
	var err error
	a.run(func() { _, err = a.b.CliUninstall() }, func() {
		done()
		var failure *shared.AdarError
		switch {
		case errors.As(err, &failure) && failure.Code == shared.CodeCancelled:
		case err != nil:
			a.toastError(err)
		default:
			a.toastSuccess("Removed the adar command")
		}
	})
}

// cliDescription is what the settings say of the command.
func cliDescription(st shared.CliStatus) string {
	if st.InstalledAt == nil {
		return "Adds an \"adar\" command to your terminal: run it in a repository folder to open it in Adar, like \"code .\" for VS Code."
	}
	text := "Run \"adar\" in a repository folder (or \"adar <path>\") to open it here. Installed at " + *st.InstalledAt
	if !st.OnPath {
		text += " (that folder is not on your PATH)"
	}
	return text + "."
}

// cliSettings is the Command line group of the Integrations page, where this build has the command.
func (a *app) cliSettings() {
	status := ui.NewSignalFunc(shared.CliStatus{}, deepEqual[shared.CliStatus])
	reload := func() {
		var st shared.CliStatus
		a.run(func() { st, _ = a.b.CliStatus() }, func() { status.Set(st) })
	}
	reload()
	ui.DynamicOn(status.Get, func(st shared.CliStatus) {
		if !st.Available {
			return
		}
		settingGroup("COMMAND LINE", func() {
			settingRow("Command line tool", cliDescription(st), false, func() {
				if st.InstalledAt != nil {
					ui.Button("Uninstall").OnClick(func() { a.uninstallCli(reload) })
					return
				}
				ui.PrimaryButton("Install “adar” command").OnClick(func() { a.installCli(false, reload) })
			})
		})
	})
}

// openMarkdownWithAdar makes Adar the app Markdown files open with, after asking.
func (a *app) openMarkdownWithAdar() {
	var already *bool
	var err error
	a.run(func() { already, err = a.b.MarkdownDefaultApp() }, func() {
		switch {
		case err != nil:
			a.toastError(err)
		case already == nil:
			a.toast("Only Adar installed on a Mac can become the app Markdown files open with. Elsewhere, choose Adar under \"Open with\" in your file manager.")
		case *already:
			a.toast("Markdown files already open with Adar.")
		default:
			a.confirmAction("Open Markdown files with Adar?", "Opening a .md file from the Finder will show its preview in Adar instead of starting another app. You can change it back in the Finder: Get Info → Open with → Change All…", "Open with Adar", false, func() {
				a.run(func() { err = a.b.SetMarkdownDefaultApp() }, func() {
					if err != nil {
						a.toastError(err)
						return
					}
					a.toastSuccess("Markdown files now open with Adar.")
				})
			})
		}
	})
}
