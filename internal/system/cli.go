package system

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// The adar command (macOS): a link, in a folder on the user's PATH, to the script inside Adar's bundle
// (Contents/Resources/bin/adar), which opens a folder or a file with Adar.

// Existing is what is already where adar would be installed.
type Existing struct {
	// Kind is "none", "ours" (a link to an Adar's script) or "other".
	Kind   string
	Detail string
}

// DirState is a folder adar could be installed in.
type DirState struct {
	Dir      string
	Exists   bool
	Writable bool
	Existing Existing
}

// InstallPlan is where adar goes, and whether that needs an administrator; or the conflict that stops it.
type InstallPlan struct {
	Dir        string
	NeedsAdmin bool
	Conflict   string
}

// PlanInstall picks the folder: an existing install of ours first, else the first writable folder, else
// /usr/local/bin as an administrator; never over an unrelated adar unless force.
func PlanInstall(dirs []DirState, force bool) InstallPlan {
	for _, d := range dirs {
		if d.Existing.Kind == "ours" {
			return InstallPlan{Dir: d.Dir, NeedsAdmin: !d.Writable}
		}
	}
	choose := func(d DirState, admin bool) InstallPlan {
		if d.Existing.Kind == "other" && !force {
			return InstallPlan{Conflict: filepath.Join(d.Dir, "adar") + " (" + d.Existing.Detail + ")"}
		}
		return InstallPlan{Dir: d.Dir, NeedsAdmin: admin}
	}
	fallback := DirState{Dir: "/usr/local/bin"}
	for i, d := range dirs {
		if d.Exists && d.Writable {
			return choose(d, false)
		}
		if i == len(dirs)-1 {
			fallback = d
		}
	}
	for _, d := range dirs {
		if d.Dir == "/usr/local/bin" {
			fallback = d
			break
		}
	}
	return choose(fallback, true)
}
func installDirs(source string, dirs []string) []DirState {
	var out []DirState
	for _, dir := range dirs {
		d := DirState{Dir: dir, Existing: Existing{Kind: "none"}}
		if f, e := os.Stat(dir); e == nil && f.IsDir() {
			d.Exists = true
			d.Writable = f.Mode().Perm()&0200 != 0
		}
		p := filepath.Join(dir, "adar")
		if _, e := os.Lstat(p); e == nil {
			d.Existing = Existing{Kind: "other", Detail: "another program"}
			if dest, e := os.Readlink(p); e == nil {
				if !filepath.IsAbs(dest) {
					dest = filepath.Join(dir, dest)
				}
				if dest == source || regexp.MustCompile(`/Adar[^/]*\.app/Contents/Resources/bin/adar$`).MatchString(dest) {
					d.Existing.Kind = "ours"
				} else {
					d.Existing.Detail = "link to " + dest
				}
			}
		}
		out = append(out, d)
	}
	return out
}

// CliStatus says whether source (this build's script) is installed in one of dirs, and whether that folder is on
// pathEnv.
func CliStatus(source string, dirs []string, pathEnv string) (shared.CliStatus, error) {
	var status shared.CliStatus
	if f, e := os.Stat(source); e != nil || !f.Mode().IsRegular() {
		return status, nil
	}
	status.Source = &source
	status.Available = true
	states := installDirs(source, dirs)
	for _, d := range states {
		if d.Existing.Kind == "ours" {
			p := filepath.Join(d.Dir, "adar")
			status.InstalledAt = &p
			status.OnPath = slices.Contains(filepath.SplitList(pathEnv), d.Dir)
			return status, nil
		}
	}
	if c := PlanInstall(states, false).Conflict; c != "" {
		status.Conflict = &c
	}
	return status, nil
}

// InstallCli links adar to source in the folder PlanInstall picks (refusing temporary app locations and, without
// force, an unrelated adar).
func InstallCli(source string, force bool, dirs []string, pathEnv string) (shared.CliStatus, error) {
	st, e := CliStatus(source, dirs, pathEnv)
	if e != nil {
		return st, e
	}
	if !st.Available || !filepath.IsAbs(source) || strings.HasPrefix(source, "/Volumes/") || strings.Contains(source, "/AppTranslocation/") {
		return st, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeInvalidArgument, Message: "Move Adar to your Applications folder and open it from there before installing the adar command."}}
	}
	plan := PlanInstall(installDirs(source, dirs), force)
	if plan.Conflict != "" {
		return st, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeInvalidArgument, Message: "Another \"adar\" command already exists: " + plan.Conflict, Details: []string{plan.Conflict}}}
	}
	info, err := os.Stat(source)
	if err != nil {
		return st, fmt.Errorf("reading adar script permissions: %w", err)
	}
	if mode := info.Mode().Perm(); mode&0o100 == 0 {
		// Keep existing permissions and make the app owner's script executable before linking it.
		if err := os.Chmod(source, mode|0o100); err != nil {
			return st, fmt.Errorf("making adar script executable: %w", err)
		}
	}
	dest := filepath.Join(plan.Dir, "adar")
	if plan.NeedsAdmin {
		if err := runAsAdmin(`mkdir -p "$1" && ln -sfn "$2" "$3"`, plan.Dir, source, dest); err != nil {
			return st, err
		}
		return CliStatus(source, dirs, pathEnv)
	}
	if e := os.Symlink(source, dest); e != nil {
		if !os.IsExist(e) {
			return st, e
		}
		if !force && installDirs(source, []string{plan.Dir})[0].Existing.Kind != "ours" {
			return st, os.ErrExist
		}
		tmp, e := os.MkdirTemp(plan.Dir, ".adar-")
		if e != nil {
			return st, e
		}
		defer os.RemoveAll(tmp)
		link := filepath.Join(tmp, "adar")
		if e := os.Symlink(source, link); e != nil {
			return st, e
		}
		if e := os.Rename(link, dest); e != nil {
			return st, e
		}
	}
	return CliStatus(source, dirs, pathEnv)
}

// UninstallCli removes adar where it is a link of ours, never anything else.
func UninstallCli(source string, dirs []string, pathEnv string) (shared.CliStatus, error) {
	for _, d := range installDirs(source, dirs) {
		if d.Existing.Kind == "ours" {
			link := filepath.Join(d.Dir, "adar")
			if d.Writable {
				if err := os.Remove(link); err != nil {
					return shared.CliStatus{}, err
				}
			} else if err := runAsAdmin(`rm -f "$1"`, link); err != nil {
				return shared.CliStatus{}, err
			}
		}
	}
	return CliStatus(source, dirs, pathEnv)
}
