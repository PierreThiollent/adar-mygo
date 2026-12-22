package backend

// The core of the backend: running git, locating repositories, opening them behind the trust gate, the app's
// settings, recent repositories and identity (src/main/git/read/repo.ts, common.ts and app.ts).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	gitrun "github.com/PierreThiollent/adar-mygo/internal/git"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/PierreThiollent/adar-mygo/internal/system"
)

// maxFoundRepos is the most repositories FindRepositories reports.
const maxFoundRepos = 100

// interactiveRebaseMarker marks, in the git dir, a rebase started by Adar's interactive rebase.
const interactiveRebaseMarker = "adar-interactive-rebase"

// keepBranchKey is the config key of the branches Clean up never offers.
const keepBranchKey = "adar.keepBranch"

// core is the state behind the backend's methods.
type core struct {
	once     sync.Once
	settings *system.SettingsStore

	versionMu sync.Mutex
	// gitVersions are the versions of git asked for: "" for Adar's own, a WSL distribution's by its name.
	gitVersions map[string]string
}

func (b *Backend) store() *system.SettingsStore {
	b.core.once.Do(func() { b.core.settings = system.NewSettingsStore(b.opts.UserDataDir) })
	return b.core.settings
}

// git runs git in dir (a repository, or "" for none), answering from gitOverride in tests.
func (b *Backend) git(dir string, args []string, opts gitrun.RunOptions) (gitrun.Result, error) {
	if b.gitOverride != nil {
		if stdout, stderr, code, ok := b.gitOverride(dir, args); ok {
			r := gitrun.Result{Stdout: stdout, Stderr: stderr, Code: code}
			if code != 0 && !opts.AllowFailure && !slices.Contains(opts.OKCodes, code) {
				return r, gitrun.GitError(gitrun.CommandDisplay(args), r)
			}
			return r, nil
		}
	}
	if b.activity != nil && len(args) > 0 {
		switch args[0] {
		case "commit", "cherry-pick", "merge", "rebase", "revert", "pull", "push", "fetch", "reset", "checkout", "switch", "update-ref", "stash":
			b.activity.OwnStart(dir)
			defer b.activity.OwnEnd(dir)
		}
	}
	opts.Dir = dir
	return gitrun.RunGit(context.Background(), args, opts)
}

func invalidArgument(message string) *shared.AdarError {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: message, Code: shared.CodeInvalidArgument}}
}

func notFound(message, stderr string) *shared.AdarError {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: message, Code: shared.CodeNotFound, Stderr: stderr}}
}

// notARepo says p is no repository; detail replaces the usual message.
func notARepo(p, detail, stderr string) *shared.AdarError {
	if detail == "" {
		detail = fmt.Sprintf("\"%s\" is not a Git repository. Choose a folder that contains a .git directory, or initialise one.", p)
	}
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: detail, Code: shared.CodeNotARepo, Stderr: stderr}}
}

func codeOf(err error) shared.AdarErrorCode {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func stderrOf(err error) string {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Stderr
	}
	return ""
}

// expandHome replaces a leading ~ with the home folder.
func expandHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// gitDir is the absolute git dir of repo.
func (b *Backend) gitDir(repo string) (string, error) {
	r, err := b.git(repo, []string{"rev-parse", "--absolute-git-dir"}, gitrun.RunOptions{})
	if err != nil {
		return "", err
	}
	return gitrun.NativePath(repo, strings.TrimSpace(r.Stdout)), nil
}

// assertRepo checks repo is an existing repository folder and returns its git dir: NOT_FOUND for a missing folder
// (the UI must not offer to initialise a repository that moved), NOT_A_REPO otherwise.
func (b *Backend) assertRepo(repo string) (string, error) {
	if strings.TrimSpace(repo) == "" {
		return "", invalidArgument("Repository path is required")
	}
	if !filepath.IsAbs(repo) {
		return "", notARepo(repo, "", "")
	}
	fi, err := os.Stat(repo)
	if err != nil {
		return "", notFound("Repository folder not found: "+repo, "")
	}
	if !fi.IsDir() {
		return "", notARepo(repo, "", "")
	}
	dir, err := b.gitDir(repo)
	if err != nil {
		if c := codeOf(err); c == shared.CodeGitNotInstalled || c == shared.CodeNotFound {
			return "", err
		}
		return "", notARepo(repo, "", stderrOf(err))
	}
	return dir, nil
}

// readHead reads where HEAD is.
func (b *Backend) readHead(repo string) shared.HeadInfo {
	var sym, rev gitrun.Result
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		sym, _ = b.git(repo, []string{"symbolic-ref", "-q", "--short", "HEAD"}, gitrun.RunOptions{AllowFailure: true})
	}()
	go func() {
		defer wg.Done()
		rev, _ = b.git(repo, []string{"rev-parse", "-q", "--verify", "HEAD"}, gitrun.RunOptions{AllowFailure: true})
	}()
	wg.Wait()
	var h shared.HeadInfo
	if s := strings.TrimSpace(sym.Stdout); sym.Code == 0 && s != "" {
		h.Branch = &s
	}
	if s := strings.TrimSpace(rev.Stdout); rev.Code == 0 && s != "" {
		h.SHA = &s
	}
	h.Detached = h.Branch == nil
	h.Unborn = h.SHA == nil && h.Branch != nil
	return h
}

// operationState is the operation in progress (merge, rebase, cherry-pick…), from the files in the git dir.
func operationState(gitDir string) shared.RepoOperationState {
	state := readOperationState(gitDir)
	if state != shared.RepoOperationStateRebase && state != shared.RepoOperationStateRebaseInteractive {
		// A marker left by an interactive rebase that ended outside Adar would make the next plain rebase look
		// interactive.
		os.Remove(filepath.Join(gitDir, interactiveRebaseMarker)) // best effort: usually there is none
	}
	return state
}

// readOperationState tells the operation in progress from the files git keeps in the git dir.
func readOperationState(gitDir string) shared.RepoOperationState {
	has := func(p string) bool {
		_, err := os.Stat(filepath.Join(gitDir, filepath.FromSlash(p)))
		return err == nil
	}
	switch {
	case has("rebase-merge"):
		// git writes rebase-merge/interactive for every merge-backend rebase: only Adar's interactive rebase
		// leaves its marker.
		if has(interactiveRebaseMarker) {
			return shared.RepoOperationStateRebaseInteractive
		}
		return shared.RepoOperationStateRebase
	case has("rebase-apply"):
		if has("rebase-apply/applying") {
			return shared.RepoOperationStateAm
		}
		return shared.RepoOperationStateRebase
	case has("MERGE_HEAD"):
		return shared.RepoOperationStateMerge
	case has("CHERRY_PICK_HEAD"):
		return shared.RepoOperationStateCherryPick
	case has("REVERT_HEAD"):
		return shared.RepoOperationStateRevert
	case has("BISECT_LOG"):
		return shared.RepoOperationStateBisect
	case has("sequencer/todo"):
		// A multi-commit cherry-pick or revert stopped without its *_HEAD keeps a sequencer.
		if opts, err := os.ReadFile(filepath.Join(gitDir, "sequencer", "opts")); err == nil && revertActionRe.Match(opts) {
			return shared.RepoOperationStateRevert
		}
		return shared.RepoOperationStateCherryPick
	}
	return shared.RepoOperationStateNone
}

var revertActionRe = regexp.MustCompile(`action\s*=\s*revert`)

// keptBranches are the branch names and patterns Clean up never offers.
func (b *Backend) keptBranches(repo string) []string {
	r, _ := b.git(repo, []string{"config", "--local", "--get-all", keepBranchKey}, gitrun.RunOptions{AllowFailure: true})
	if r.Code != 0 {
		return nil
	}
	var out []string
	for _, l := range strings.Split(r.Stdout, "\n") {
		if l = strings.TrimSpace(l); shared.IsKeepPattern(l) && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// RepoInfo reads what a repository is: its root, git dir, HEAD, operation in progress and remotes.
func (b *Backend) RepoInfo(repo string) (shared.RepoInfo, error) {
	gitDir, err := b.assertRepo(repo)
	if err != nil {
		return shared.RepoInfo{}, err
	}
	var (
		bare, remotes gitrun.Result
		head          shared.HeadInfo
		kept          []string
		wg            sync.WaitGroup
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		bare, _ = b.git(repo, []string{"rev-parse", "--is-bare-repository"}, gitrun.RunOptions{AllowFailure: true})
	}()
	go func() { defer wg.Done(); head = b.readHead(repo) }()
	go func() {
		defer wg.Done()
		remotes, _ = b.git(repo, []string{"remote", "-v"}, gitrun.RunOptions{AllowFailure: true})
	}()
	go func() { defer wg.Done(); kept = b.keptBranches(repo) }()
	wg.Wait()
	root := repo
	if len(root) > 1 {
		root = strings.TrimRight(root, "\\/")
	}
	info := shared.RepoInfo{
		Path:         root,
		Name:         filepath.Base(root),
		GitDir:       gitDir,
		IsBare:       strings.TrimSpace(bare.Stdout) == "true",
		Head:         head,
		State:        operationState(gitDir),
		Remotes:      []shared.RemoteInfo{},
		KeptBranches: kept,
	}
	if remotes.Code == 0 {
		info.Remotes = gitrun.ParseRemotesVerbose(remotes.Stdout)
	}
	// A linked worktree's git dir names the main repository's in its commondir file.
	if rel, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		common := gitrun.NativePath(gitDir, strings.TrimSpace(string(rel)))
		main := common
		if filepath.Base(common) == ".git" {
			main = filepath.Dir(common)
		}
		info.MainWorktree = &main
	}
	if loc, ok := gitrun.WSLTarget(repo, runtime.GOOS); ok {
		info.WSL = &shared.RepoWSL{Distro: loc.Distro, GitVersion: b.gitVersion(repo)}
	}
	return info, nil
}

// repoLocation is where a repository is: its root (worktree or bare git dir), git dir and common git dir.
type repoLocation struct {
	root, gitDir, commonDir string
	isBare                  bool
}

var dubiousRe = regexp.MustCompile(`(?i)dubious ownership`)

// locateRepo finds the repository containing dir.
func (b *Backend) locateRepo(dir string) (repoLocation, error) {
	r, err := b.git(dir, []string{"rev-parse", "--absolute-git-dir", "--is-bare-repository"}, gitrun.RunOptions{AllowFailure: true, Timeout: 30 * time.Second})
	if err != nil {
		return repoLocation{}, err
	}
	if r.Code != 0 {
		if dubiousRe.MatchString(r.Stderr) {
			return repoLocation{}, notARepo(dir, fmt.Sprintf("Git refuses to open \"%s\" because it is owned by another user. Run: git config --global --add safe.directory \"%s\"", dir, dir), r.Stderr)
		}
		return repoLocation{}, notARepo(dir, "", r.Stderr)
	}
	lines := strings.Split(r.Stdout, "\n")
	printed := strings.TrimSpace(lines[0])
	if printed == "" {
		return repoLocation{}, notARepo(dir, "", r.Stderr)
	}
	gitDir := gitrun.NativePath(dir, printed)
	commonDir := gitDir
	if rel, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil && strings.TrimSpace(string(rel)) != "" {
		commonDir = gitrun.NativePath(gitDir, strings.TrimSpace(string(rel)))
	}
	if len(lines) > 1 && strings.TrimSpace(lines[1]) == "true" {
		return repoLocation{root: gitDir, gitDir: gitDir, commonDir: commonDir, isBare: true}, nil
	}
	top, err := b.git(dir, []string{"rev-parse", "--show-toplevel"}, gitrun.RunOptions{AllowFailure: true, Timeout: 30 * time.Second})
	if err != nil {
		return repoLocation{}, err
	}
	if s := strings.TrimSpace(top.Stdout); top.Code == 0 && s != "" {
		return repoLocation{root: gitrun.NativePath(dir, s), gitDir: gitDir, commonDir: commonDir}, nil
	}
	// Opened from inside the .git directory of a regular repository.
	if filepath.Base(gitDir) == ".git" {
		return repoLocation{root: filepath.Dir(gitDir), gitDir: gitDir, commonDir: commonDir}, nil
	}
	return repoLocation{}, notARepo(dir, "", top.Stderr)
}

// locate finds the repository of a folder or file the user picked.
func (b *Backend) locate(p, emptyMessage string) (repoLocation, error) {
	if strings.TrimSpace(p) == "" {
		return repoLocation{}, invalidArgument(emptyMessage)
	}
	dir, err := filepath.Abs(expandHome(strings.TrimSpace(p)))
	if err != nil {
		return repoLocation{}, invalidArgument(err.Error())
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return repoLocation{}, notFound("Folder not found: "+dir, "")
	}
	if !fi.IsDir() {
		dir = filepath.Dir(dir)
	}
	return b.locateRepo(dir)
}

// mainRootOf is the root of the main worktree (or the bare repository) owning a common git dir.
func mainRootOf(loc repoLocation) string {
	if filepath.Base(loc.commonDir) == ".git" {
		return filepath.Dir(loc.commonDir)
	}
	return loc.commonDir
}

var worktreeConfigOnRe = regexp.MustCompile(`(?i)^(true|yes|on|1)?$`)

// findCommandRunningConfig lists the repository's own config entries and hooks that make git run a command.
// Reading the config and the hooks folder runs nothing.
func (b *Backend) findCommandRunningConfig(loc repoLocation) ([]string, error) {
	list := func(scope string) ([]ConfigEntry, error) {
		args := []string{"config", scope, "--null", "--list"}
		r, err := b.git(loc.root, args, gitrun.RunOptions{AllowFailure: true, Timeout: 30 * time.Second})
		if err != nil {
			return nil, err
		}
		if r.Code != 0 {
			return nil, gitrun.GitError(gitrun.CommandDisplay(args), r)
		}
		return ParseConfigList(r.Stdout), nil
	}
	var entries []ConfigEntry
	if _, err := os.Stat(filepath.Join(loc.commonDir, "config")); err == nil {
		local, err := list("--local")
		if err != nil {
			return nil, err
		}
		entries = local
	}
	worktreeConfig := slices.ContainsFunc(entries, func(e ConfigEntry) bool {
		v := ""
		if e.Value != nil {
			v = *e.Value
		}
		return strings.EqualFold(e.Key, "extensions.worktreeconfig") && worktreeConfigOnRe.MatchString(v)
	})
	// git reads a missing config.worktree as empty, but git config --worktree --list fails on it.
	if _, err := os.Stat(filepath.Join(loc.gitDir, "config.worktree")); worktreeConfig && err == nil {
		more, err := list("--worktree")
		if err != nil {
			return nil, err
		}
		entries = append(entries, more...)
	}
	found := CommandRunningConfig(entries)
	// Hooks git would run: executable files that are not samples.
	hooks := filepath.Join(loc.commonDir, "hooks")
	names, _ := os.ReadDir(hooks)
	sort.Slice(names, func(i, j int) bool { return names[i].Name() < names[j].Name() })
	for _, e := range names {
		name := e.Name()
		if strings.HasSuffix(name, ".sample") || strings.HasPrefix(name, ".") {
			continue
		}
		fi, err := os.Stat(filepath.Join(hooks, name))
		if err != nil || !fi.Mode().IsRegular() || runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
			continue
		}
		rel, err := filepath.Rel(loc.root, filepath.Join(hooks, name))
		if err != nil || rel == "" {
			rel = name
		}
		found = append(found, "hook: "+filepath.ToSlash(rel))
	}
	return found, nil
}

// assertTrusted refuses (UNTRUSTED_REPO) a repository not trusted whose config makes git run commands.
func (b *Backend) assertTrusted(loc repoLocation) error {
	if ok, _ := b.store().IsTrustedRepo([]string{loc.root, mainRootOf(loc)}); ok {
		return nil
	}
	found, err := b.findCommandRunningConfig(loc)
	if err != nil || len(found) == 0 {
		return err
	}
	what := found[0]
	if len(found) > 1 {
		what = fmt.Sprintf("%d entries", len(found))
	}
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{
		Code:    shared.CodeUntrustedRepo,
		Message: fmt.Sprintf("\"%s\" is configured to make Git run commands (%s). Trust the repository to open it.", loc.root, what),
		Details: found,
	}}
}

// openRepoAt opens the repository at p; created is the real path of a repository Adar just cloned or initialised
// there, trusted when git reports exactly that root (never a parent found by discovery).
func (b *Backend) openRepoAt(p, created string) (shared.RepoInfo, error) {
	loc, err := b.locate(p, "Choose a folder to open")
	if err != nil {
		return shared.RepoInfo{}, err
	}
	if created != "" && loc.root == created {
		if err := b.store().TrustRepo(loc.root); err != nil {
			return shared.RepoInfo{}, err
		}
	}
	if err := b.assertTrusted(loc); err != nil {
		return shared.RepoInfo{}, err
	}
	info, err := b.RepoInfo(loc.root)
	if err != nil {
		return shared.RepoInfo{}, err
	}
	// Best effort: a recents list that cannot be written does not keep the repository closed.
	_ = b.store().AddRecentRepo(info.Path)
	b.watchers.Start(system.WatchTarget{RepoPath: info.Path, GitDir: info.GitDir, IsBare: info.IsBare})
	return info, nil
}

// OpenRepo opens the repository containing a folder or file, behind the trust gate.
func (b *Backend) OpenRepo(path string) (shared.RepoInfo, error) {
	return b.openRepoAt(path, "")
}

// TrustRepo trusts the repository containing path: opening it skips the config check.
func (b *Backend) TrustRepo(path string) error {
	loc, err := b.locate(path, "Choose a repository to trust")
	if err != nil {
		return err
	}
	return b.store().TrustRepo(loc.root)
}

// CloseRepo forgets what is kept for an open repository.
func (b *Backend) CloseRepo(repo string) error {
	b.watchers.Stop(repo)
	return nil
}

// assertNoDotGitComponent refuses a target folder that is, or is inside, a .git-equivalent folder.
func assertNoDotGitComponent(target string) error {
	for _, part := range strings.FieldsFunc(target, func(r rune) bool { return r == '/' || r == '\\' }) {
		if IsDotGitName(part) {
			return invalidArgument(fmt.Sprintf("Refusing to create a repository in or inside a \".git\" folder: \"%s\"", target))
		}
	}
	return nil
}

var unknownSwitchRe = regexp.MustCompile(`(?i)unknown switch|unknown option|usage:`)

// InitRepo creates a repository (and its folders) with an unborn branch, then opens it.
func (b *Backend) InitRepo(path string, opts shared.InitRepoOptions) (shared.RepoInfo, error) {
	if strings.TrimSpace(path) == "" {
		return shared.RepoInfo{}, invalidArgument("Choose a folder for the new repository")
	}
	branch := strings.TrimSpace(opts.InitialBranch)
	if branch == "" {
		branch = "main"
	}
	if strings.HasPrefix(branch, "-") {
		return shared.RepoInfo{}, invalidArgument(fmt.Sprintf("Invalid branch name: %q", branch))
	}
	if r, err := b.git("", []string{"check-ref-format", "--branch", branch}, gitrun.RunOptions{AllowFailure: true}); err != nil || r.Code != 0 {
		return shared.RepoInfo{}, invalidArgument(fmt.Sprintf("Invalid branch name: %q", branch))
	}
	dir, err := filepath.Abs(expandHome(strings.TrimSpace(path)))
	if err != nil {
		return shared.RepoInfo{}, invalidArgument(err.Error())
	}
	if err := assertNoDotGitComponent(dir); err != nil {
		return shared.RepoInfo{}, err
	}
	// Running init again in a repository keeps its config: only a new repository is trusted.
	_, statErr := os.Stat(filepath.Join(dir, ".git"))
	existed := statErr == nil
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return shared.RepoInfo{}, err
	}
	where, err := gitrun.PathArg(dir, dir)
	if err != nil {
		return shared.RepoInfo{}, err
	}
	r, err := b.git(dir, []string{"init", "-b", branch, where}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return shared.RepoInfo{}, err
	}
	if r.Code != 0 {
		if !unknownSwitchRe.MatchString(r.Stderr) {
			return shared.RepoInfo{}, gitrun.GitError(gitrun.CommandDisplay([]string{"init", "-b", branch, where}), r)
		}
		// git before 2.28 has no -b: init, then point HEAD at the branch.
		if _, err := b.git(dir, []string{"init", where}, gitrun.RunOptions{}); err != nil {
			return shared.RepoInfo{}, err
		}
		if _, err := b.git(dir, []string{"symbolic-ref", "HEAD", "refs/heads/" + branch}, gitrun.RunOptions{}); err != nil {
			return shared.RepoInfo{}, err
		}
	}
	created := ""
	if !existed {
		created, _ = filepath.EvalSymlinks(dir)
	}
	return b.openRepoAt(dir, created)
}

// FindRepositories lists the repositories directly inside a folder: real sub-folders (no links, no hidden ones)
// holding a .git folder or file, by name.
func (b *Backend) FindRepositories(path string) ([]shared.FoundRepo, error) {
	if !filepath.IsAbs(path) {
		return nil, invalidArgument("An absolute folder path is required")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, notFound("Folder not found: "+path, "")
		}
		if !isDir(path) {
			return nil, invalidArgument(path + " is not a folder")
		}
		return nil, err
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		root = path
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	slices.SortFunc(names, compareNames)
	found := []shared.FoundRepo{}
	for _, name := range names {
		child := filepath.Join(root, name)
		if fi, err := os.Lstat(filepath.Join(child, ".git")); err == nil && (fi.IsDir() || fi.Mode().IsRegular()) {
			found = append(found, shared.FoundRepo{Path: child, Name: name})
		}
		if len(found) >= maxFoundRepos {
			break
		}
	}
	return found, nil
}

// compareNames orders names as localeCompare with base sensitivity and numeric collation: case aside, numbers by
// value.
func compareNames(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	for la != "" && lb != "" {
		da, db := leadingDigits(la), leadingDigits(lb)
		if da != "" && db != "" {
			na, nb := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if len(na) != len(nb) {
				return len(na) - len(nb)
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			la, lb = la[len(da):], lb[len(db):]
			continue
		}
		if la[0] != lb[0] {
			return int(la[0]) - int(lb[0])
		}
		la, lb = la[1:], lb[1:]
	}
	return len(la) - len(lb)
}

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// PickDirectory asks the user for a folder; "" when they cancel.
func (b *Backend) PickDirectory(opts shared.PickDirectoryOptions) (string, error) {
	return b.opts.Platform.PickDirectory(opts)
}

// ShowInFolder shows a file or folder in the system's file manager.
// webURL is what OpenExternal hands to the browser: web pages and mail links, never files or app schemes.
var webURL = regexp.MustCompile(`(?i)^(https?|mailto):`)

// OpenExternal opens a web page or a mail link with the system's default app.
func (b *Backend) OpenExternal(url string) error {
	if !webURL.MatchString(url) {
		return invalidArgument("Refusing to open non-web URL: " + url)
	}
	return b.opts.Platform.OpenExternal(url)
}

func (b *Backend) ShowInFolder(path string) error {
	if !filepath.IsAbs(path) {
		return invalidArgument("An absolute path is required")
	}
	if _, err := os.Stat(path); err != nil {
		return notFound("Not found: "+path, "")
	}
	return b.opts.Platform.ShowInFolder(path)
}

// AppInfo reports the running Adar, the system and git's version.
func (b *Backend) AppInfo() (shared.AppInfo, error) {
	home, _ := os.UserHomeDir()
	return shared.AppInfo{
		Version:      b.opts.AppVersion,
		Platform:     nodePlatform(),
		GitVersion:   b.gitVersion(""),
		HomeDir:      home,
		PressAndHold: system.PressAndHold(),
	}, nil
}

// nodePlatform is the system as Node names it.
func nodePlatform() shared.NodeJSPlatform {
	if runtime.GOOS == "windows" {
		return shared.PlatformWin32
	}
	return shared.NodeJSPlatform(runtime.GOOS)
}

var gitVersionRe = regexp.MustCompile(`(\d+\.\d+[^\s]*)`)

// gitVersion is the version ("2.47.1") of the git that runs in repo, asked once: Adar's own ("" for no repository), or
// the one of the WSL distribution repo is in. It is "" when git cannot be run.
func (b *Backend) gitVersion(repo string) string {
	dir, key := "", ""
	if loc, ok := gitrun.WSLTarget(repo, runtime.GOOS); ok {
		dir, key = repo, strings.ToLower(loc.Distro)
	}
	b.core.versionMu.Lock()
	v := b.core.gitVersions[key]
	b.core.versionMu.Unlock()
	if v != "" {
		return v
	}
	r, err := b.git(dir, []string{"version"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return ""
	}
	v = gitVersionRe.FindString(r.Stdout)
	b.core.versionMu.Lock()
	defer b.core.versionMu.Unlock()
	if b.core.gitVersions == nil {
		b.core.gitVersions = map[string]string{}
	}
	b.core.gitVersions[key] = v
	return v
}

// Settings reads the settings.
func (b *Backend) Settings() (shared.AppSettings, error) { return b.store().Settings() }

// UpdateSettings applies a patch to the settings and writes them.
func (b *Backend) UpdateSettings(patch map[string]any) (shared.AppSettings, error) {
	return b.store().UpdateSettings(patch)
}

// RecentRepos lists the repositories opened lately, the latest first.
func (b *Backend) RecentRepos() ([]shared.RecentRepo, error) { return b.store().RecentRepos() }

// RemoveRecentRepo forgets a recent repository.
func (b *Backend) RemoveRecentRepo(path string) error { return b.store().RemoveRecentRepo(path) }

// AnswerCredentialRequest answers git's question for a credential; an unknown request is ignored.
func (b *Backend) AnswerCredentialRequest(id string, value *string) error {
	if b.askpass != nil {
		b.askpass.Answer(id, value)
	}
	return nil
}

// scoped is a config value and where it is set.
type scoped struct{ scope, value string }

// readConfig reads key with its scope, in repo or globally ("" repo); ok is false when unset.
func (b *Backend) readConfig(repo, key string) (scoped, bool) {
	args := []string{"config", "--show-scope", "--get", key}
	dir := repo
	if repo == "" {
		args = []string{"config", "--global", "--show-scope", "--get", key}
		dir, _ = os.UserHomeDir()
	}
	r, err := b.git(dir, args, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return scoped{}, false
	}
	if r.Code == 0 {
		line, _, _ := strings.Cut(strings.TrimLeft(r.Stdout, "\n"), "\n")
		if line == "" {
			return scoped{}, false
		}
		scope, value, ok := strings.Cut(line, "\t")
		if !ok {
			return scoped{value: strings.TrimSpace(line)}, true
		}
		return scoped{scope: scope, value: strings.TrimSpace(value)}, true
	}
	if r.Code == 129 || strings.Contains(strings.ToLower(r.Stderr), "unknown option") {
		// git before 2.26 has no --show-scope.
		plain := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--show-scope" })
		if r2, err := b.git(dir, plain, gitrun.RunOptions{AllowFailure: true}); err == nil && r2.Code == 0 && strings.TrimSpace(r2.Stdout) != "" {
			return scoped{value: strings.TrimSpace(r2.Stdout)}, true
		}
	}
	return scoped{}, false
}

func mapScope(scope string, fallback shared.IdentityScope) shared.IdentityScope {
	switch scope {
	case "local", "worktree":
		return shared.ScopeLocal
	case "global":
		return shared.ScopeGlobal
	case "system":
		return shared.ScopeSystem
	}
	// "" and "command" (-c, GIT_CONFIG_PARAMETERS).
	return fallback
}

// Identity reads the name and email commits get in repo ("" for the global identity), and where they are set.
func (b *Backend) Identity(repo string) (shared.Identity, error) {
	fallback := shared.ScopeGlobal
	if repo != "" {
		if _, err := b.assertRepo(repo); err != nil {
			return shared.Identity{}, err
		}
		fallback = shared.ScopeLocal
	}
	name, hasName := b.readConfig(repo, "user.name")
	email, hasEmail := b.readConfig(repo, "user.email")
	id := shared.Identity{Name: name.value, Email: email.value, Scope: shared.ScopeNone}
	switch {
	case hasName:
		id.Scope = mapScope(name.scope, fallback)
	case hasEmail:
		id.Scope = mapScope(email.scope, fallback)
	}
	return id, nil
}
