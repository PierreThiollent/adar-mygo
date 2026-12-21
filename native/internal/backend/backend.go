// Package backend is Adar's backend: everything the window asks of git, the file system and the hosting services,
// as the methods of shared.API. It mirrors src/main/backend.ts of the Electron app.
package backend

import (
	"errors"
	"github.com/PierreThiollent/adar-mygo/native/internal/terminal"
	"log"
	"path/filepath"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/hosting"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

// errNotPorted is what a method returns until it is ported.
var errNotPorted = errors.New("not ported")

// Platform is what the backend asks of the system it runs on.
type Platform interface {
	// PickDirectory asks the user for a folder; "" when they cancel.
	PickDirectory(opts shared.PickDirectoryOptions) (string, error)
	OpenExternal(url string) error
	ShowInFolder(path string) error
	// PickFile asks the user for a file; "" when they cancel.
	PickFile(opts PickFileDialog) (string, error)
	// PickSaveFile asks where to save a file (the system's dialog asks before replacing one); "" when cancelled.
	PickSaveFile(defaultPath string) (string, error)
}

// FileFilter names a kind of file a dialog offers, by its extensions.
type FileFilter struct {
	Name       string
	Extensions []string
}

// PickFileDialog is what a file dialog shows.
type PickFileDialog struct {
	DefaultPath string
	Filters     []FileFilter
}

// Options are what a Backend is made with.
type Options struct {
	// UserDataDir is where settings, recent repositories and drafts are kept.
	UserDataDir string
	// AppVersion is the running version of Adar.
	AppVersion string
	Platform   Platform
	// Emit sends an event to the window.
	Emit func(shared.AdarEvent)
	// FixShellPath reads PATH from the user's login shell (off in tests).
	FixShellPath bool
	// AskpassExe is the binary git and ssh run for credentials: Adar itself, which plays the askpass helper when
	// started with system.AskpassEnv set. Empty leaves network commands without prompts.
	AskpassExe string
	// Keychain keeps the hosting services' tokens; nil where the system has none.
	Keychain hosting.Keychain
	// NotifyPull shows a notification about a pull request of repo.
	NotifyPull     func(repo string, notice shared.PullNotice)
	NotifyTerminal func(shared.TerminalNotice)
	NotifyAgent    func(shared.AgentNotice)
}

// Backend serves shared.API.
type Backend struct {
	watchers  *system.WatcherManager
	terminals *terminal.Manager
	activity  *ActivityTracker
	// Service serves the pull requests and the hosting services' sign-ins.
	*hosting.Service
	opts Options
	core core
	// askpass asks the window for the credentials of network commands, which run with askpassEnv.
	askpass    *system.AskpassService
	askpassEnv map[string]string
	// gitOverride, set by tests only, answers a git run in place of git when handled is true.
	gitOverride func(repo string, args []string) (stdout, stderr string, code int, handled bool)
}

var _ shared.API = (*Backend)(nil)

// New makes a backend.
func New(opts Options) *Backend {
	b := &Backend{opts: opts}
	settings := func() shared.AppSettings {
		s, e := b.Settings()
		if e != nil {
			return shared.AppSettings{}
		}
		return s
	}
	b.terminals = terminal.NewManager(terminal.Deps{UserDataDir: opts.UserDataDir, AppVersion: opts.AppVersion, Emit: b.emit, Settings: settings})
	b.activity = NewActivityTracker(ActivityOptions{Emit: b.emit, Notify: func() bool { return settings().NotifyAgentCommits }, OwnGrace: 2 * time.Second})
	b.watchers = system.NewWatcherManager(b.emit, system.WatcherOptions{FSWatch: true, Poll: 2 * time.Second, Grace: time.Second, Debounce: 100 * time.Millisecond, MaxWait: time.Second, SignatureEvery: 4 * time.Second})
	b.Service = hosting.NewService(hosting.Deps{UserDataDir: opts.UserDataDir, Settings: b.store(), Keychain: opts.Keychain, Notify: opts.NotifyPull, AppVersion: opts.AppVersion})
	if opts.AskpassExe != "" {
		b.startAskpass()
	}
	return b
}

// startAskpass starts the askpass server; without it, network commands that need credentials fail.
func (b *Backend) startAskpass() {
	s := system.NewAskpassService(filepath.Join(b.opts.UserDataDir, "askpass"), b.opts.AskpassExe, b.emit)
	env, err := s.Start()
	if err != nil {
		log.Printf("askpass: %v", err)
		s.Close()
		return
	}
	b.askpass, b.askpassEnv = s, env
}

// emit sends ev to the window, when there is one.
func (b *Backend) emit(ev shared.AdarEvent) {
	if ev.Type == shared.EventRepoChanged {
		b.activity.RepoChanged(ev)
	}
	if b.opts.Emit != nil {
		b.opts.Emit(ev)
	}
}

// Close stops what the backend runs (watchers, terminals) and waits for it.
func (b *Backend) Close() error {
	b.watchers.StopAll()
	b.activity.Close()
	b.terminals.Shutdown()
	if b.askpass != nil {
		return b.askpass.Close()
	}
	return nil
}

func (b *Backend) WSLHomeFolder() (string, error) {
	var r0 string
	return r0, errNotPorted
}

func (b *Backend) OpenExternal(url string) error {
	return errNotPorted
}

func (b *Backend) OpenInTerminal(path string) error {
	return errNotPorted
}

func (b *Backend) OpenInEditor(path string) error {
	return errNotPorted
}

func (b *Backend) WatchAgents(repos []string) error {
	if len(repos) > 200 {
		return invalidArgument("Invalid repository list")
	}
	for _, repo := range repos {
		if !b.watchers.IsWatching(repo) {
			return invalidArgument("Expected an open repository")
		}
	}
	return b.activity.Watch(repos)
}

func (b *Backend) NotifyAgent(notice shared.AgentNotice) error {
	if b.opts.NotifyAgent != nil {
		b.opts.NotifyAgent(notice)
	}
	return nil
}

func (b *Backend) TerminalOpen(opts shared.TerminalOpen) (shared.TerminalInfo, error) {
	return b.terminals.Open(opts)
}

func (b *Backend) TerminalAttach(id string) (shared.TerminalAttach, error) {
	return b.terminals.Attach(id)
}

func (b *Backend) TerminalWrite(id, data string) error {
	return b.terminals.Write(id, data)
}

func (b *Backend) TerminalResize(id string, cols, rows int) error {
	return b.terminals.Resize(id, cols, rows)
}

func (b *Backend) TerminalAck(id string, chars int) error {
	b.terminals.Ack(id, chars)
	return nil
}

func (b *Backend) TerminalSeen(id string) error {
	b.terminals.Seen(id)
	return nil
}

func (b *Backend) TerminalClose(id string) error {
	b.terminals.Close(id)
	return nil
}

func (b *Backend) TerminalList() ([]shared.TerminalInfo, error) {
	return b.terminals.List(), nil
}

func (b *Backend) NotifyTerminal(notice shared.TerminalNotice) error {
	if b.opts.NotifyTerminal != nil {
		b.opts.NotifyTerminal(notice)
	}
	return nil
}

func (b *Backend) TerminalImage(path string) (*shared.TerminalImage, error) {
	img, ok := terminal.ReadTerminalImage(path)
	if !ok {
		return nil, nil
	}
	return &img, nil
}

func (b *Backend) TerminalOpenFile(path string) error {
	real, e := terminal.OpenableFile(path)
	if e != nil {
		return e
	}
	if p, ok := b.opts.Platform.(interface{ OpenPath(string) error }); ok {
		return p.OpenPath(real)
	}
	return b.ShowInFolder(real)
}
