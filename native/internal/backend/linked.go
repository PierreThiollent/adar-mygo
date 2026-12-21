package backend

import (
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

func realFolder(p string) string {
	if v, e := filepath.EvalSymlinks(p); e == nil {
		return v
	}
	return filepath.Clean(p)
}
func gitAbsolute(repo, p string) (string, error) {
	if loc, ok := gitrun.WSLTarget(repo, runtime.GOOS); ok {
		if v, ok := gitrun.WindowsToWSL(loc.Distro, p); ok {
			return v, nil
		}
		return "", invalidArgument("Path inaccessible from WSL")
	}
	return p, nil
}
func (b *Backend) linkedRefs(repo string, r *shared.RefsResult) {
	here := realFolder(repo)
	for _, w := range b.listWorktrees(repo) {
		if w.Bare || realFolder(w.Path) == here {
			continue
		}
		if w.Branch == "" && w.SHA != "" {
			r.WorktreeHeads = append(r.WorktreeHeads, shared.WorktreeHead{Path: w.Path, Name: filepath.Base(w.Path), SHA: w.SHA, Missing: w.Prunable || !isDir(w.Path)})
			continue
		}
		for i := range r.Branches {
			if r.Branches[i].Name == w.Branch {
				r.Branches[i].Worktree = w.Path
			}
		}
	}
	if f, e := os.Lstat(filepath.Join(repo, ".gitmodules")); e != nil || !f.Mode().IsRegular() {
		return
	}
	o := gitrun.RunOptions{AllowFailure: true, Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}}
	status, e := b.git(repo, []string{"submodule", "status"}, o)
	if e != nil {
		return
	}
	cfg, e := b.git(repo, []string{"config", "-z", "-f", ".gitmodules", "--get-regexp", "^submodule[.].*[.](path|url)$"}, o)
	if e != nil {
		return
	}
	r.Submodules = gitrun.BuildSubmodules(gitrun.ParseSubmoduleStatus(status.Stdout), gitrun.ParseGitmodulesConfig(cfg.Stdout), status.Code != 0)
}

// Worktrees lists linked folders and a short summary of local changes.
func (b *Backend) Worktrees(repo string) ([]shared.Worktree, error) {
	if _, e := b.assertRepo(repo); e != nil {
		return nil, e
	}
	here := realFolder(repo)
	var out []shared.Worktree
	for i, w := range b.listWorktrees(repo) {
		v := shared.Worktree{Path: w.Path, Name: filepath.Base(w.Path), IsMain: i == 0, IsCurrent: realFolder(w.Path) == here, Detached: !w.Bare && w.Branch == "", Locked: w.Locked, Missing: w.Prunable || !isDir(w.Path)}
		if w.Branch != "" {
			v.Branch = &w.Branch
		}
		if w.SHA != "" {
			v.SHA = &w.SHA
		}
		if !v.Missing && !w.Bare {
			r, e := b.git(w.Path, []string{"status", "--porcelain", "-z"}, gitrun.RunOptions{Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}})
			if e == nil {
				n := 0
				skip := false
				for entry := range strings.SplitSeq(r.Stdout, "\x00") {
					if skip {
						skip = false
						continue
					}
					if len(entry) < 4 {
						continue
					}
					n++
					if n <= 5 {
						v.ChangedFiles = append(v.ChangedFiles, entry[3:])
					}
					skip = strings.ContainsAny(entry[:2], "RC")
				}
				v.Changes = &n
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// AddWorktree creates a new folder, never reusing an existing one.
func (b *Backend) AddWorktree(repo string, opts shared.AddWorktreeOptions) (string, error) {
	if _, e := b.assertRepo(repo); e != nil {
		return "", e
	}
	p := filepath.Clean(opts.Path)
	if !filepath.IsAbs(p) || regexp.MustCompile("[[:cntrl:]]").MatchString(p) {
		return "", invalidArgument("Choose an absolute path")
	}
	if e := assertNoDotGitComponent(p); e != nil {
		return "", e
	}
	if !isDir(filepath.Dir(p)) {
		return "", invalidArgument("Parent folder does not exist")
	}
	if _, e := NameArg(opts.Branch, "branch"); e != nil {
		return "", e
	}
	path, e := gitAbsolute(repo, p)
	if e != nil {
		return "", e
	}
	a := []string{"worktree", "add"}
	if opts.From != "" {
		if _, e := Arg(opts.From, "from"); e != nil {
			return "", e
		}
		if opts.Track {
			a = append(a, "--track")
		}
		a = append(a, "-b", opts.Branch, path, opts.From)
	} else {
		a = append(a, path, opts.Branch)
	}
	e = exclusive(repo, func() error {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			return invalidArgument(p + " already exists")
		}
		_, err := b.git(repo, a, gitrun.RunOptions{})
		if err != nil && strings.Contains(stderrOf(err), "already") {
			return invalidArgument(opts.Branch + " is already checked out in another worktree")
		}
		return err
	})
	if e != nil {
		return "", e
	}
	return p, nil
}
func (b *Backend) changeLinkedFolder(repo, p, verb string, force bool) error {
	if _, e := b.assertRepo(repo); e != nil {
		return e
	}
	return exclusive(repo, func() error {
		a := []string{"worktree", verb}
		if verb != "prune" {
			if !filepath.IsAbs(p) {
				return invalidArgument("Expected an absolute path")
			}
			p = filepath.Clean(p)
			found := false
			for i, w := range b.listWorktrees(repo) {
				if w.Path != p {
					continue
				}
				found = true
				if i == 0 {
					return invalidArgument("Cannot remove the main worktree")
				}
				if realFolder(repo) == realFolder(p) {
					return invalidArgument("Open another tab first")
				}
				if verb == "remove" && w.Locked {
					return invalidArgument("Worktree is locked")
				}
				break
			}
			if !found {
				return invalidArgument("Unknown worktree")
			}
			if force {
				a = append(a, "--force")
			}
			path, e := gitAbsolute(repo, p)
			if e != nil {
				return e
			}
			a = append(a, path)
		}
		_, e := b.git(repo, a, gitrun.RunOptions{})
		if e != nil && verb == "remove" && strings.Contains(stderrOf(e), "modified or untracked") {
			return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: shared.CodeDirtyWorktree, Message: "Worktree has modified or untracked files"}}
		}
		return e
	})
}

// RemoveWorktree removes a linked folder but keeps its branch.
func (b *Backend) RemoveWorktree(repo, worktree string, opts shared.ForceOptions) error {
	return b.changeLinkedFolder(repo, worktree, "remove", opts.Force)
}

// SetWorktreeLocked controls whether git may prune the folder.
func (b *Backend) SetWorktreeLocked(repo, worktree string, locked bool) error {
	v := "unlock"
	if locked {
		v = "lock"
	}
	return b.changeLinkedFolder(repo, worktree, v, false)
}

// PruneWorktrees forgets missing worktrees.
func (b *Backend) PruneWorktrees(repo string) error {
	return b.changeLinkedFolder(repo, "", "prune", false)
}

// UpdateSubmodules updates the configured submodules.
func (b *Backend) UpdateSubmodules(repo string, opts shared.SubmoduleOptions) error {
	if _, e := b.assertRepo(repo); e != nil {
		return e
	}
	a := []string{"submodule", "update"}
	if opts.Init {
		a = append(a, "--init")
	}
	if opts.Recursive {
		a = append(a, "--recursive")
	}
	return exclusive(repo, func() error { _, e := b.gitNetwork(repo, a, "", gitrun.RunOptions{}); return e })
}
