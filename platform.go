package main

// What the backend asks of the system, through MyGo: dialogs, links and the file manager.

import (
	"path/filepath"

	"github.com/PierreThiollent/adar-mygo/internal/backend"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo"
)

// platform is the backend's platform on a desktop.
type platform struct{}

var _ backend.Platform = (*platform)(nil)

// BundleID is the installed app's bundle identifier; "" for a development build, which no file should open with.
func (*platform) BundleID() string {
	if !mygo.App.IsPackaged() {
		return ""
	}
	return appIdentifier
}

// CliScript is the adar script shipped with the app.
func (*platform) CliScript() string {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "bin", "adar")
}

// PickDirectory asks for a folder; "" when cancelled.
func (*platform) PickDirectory(opts shared.PickDirectoryOptions) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: opts.Title, DefaultPath: opts.DefaultPath, Directory: true, CreateDirectories: true})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// OpenExternal opens a link in the browser.
func (*platform) OpenExternal(url string) error { return mygo.Shell.OpenExternal(url) }

// ShowInFolder shows a file in the file manager.
func (*platform) ShowInFolder(path string) error { return mygo.Shell.RevealItem(path) }

// PickFile asks for a file; "" when cancelled.
func (*platform) PickFile(opts backend.PickFileDialog) (string, error) {
	var filters []mygo.FileFilter
	for _, f := range opts.Filters {
		filters = append(filters, mygo.FileFilter{Name: f.Name, Extensions: f.Extensions})
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{DefaultPath: opts.DefaultPath, Filters: filters})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// PickSaveFile asks where to save a file; "" when cancelled.
func (*platform) PickSaveFile(defaultPath string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: defaultPath})
}
