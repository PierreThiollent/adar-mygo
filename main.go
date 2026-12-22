// Command adar is Adar's native app, a git client drawn by MyGo.
//
// The renderer's models (src/renderer) live here as flat files by subject, each beside its _test.go.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/backend"
	"github.com/PierreThiollent/adar-mygo/internal/hosting"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/PierreThiollent/adar-mygo/internal/system"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

// appIdentifier is the app's bundle identifier, as mygo.json has it.
const appIdentifier = "com.pierrethiollent.adar"

func main() {
	// git and ssh run Adar itself for credentials (internal/system's askpass helper).
	if os.Getenv(system.AskpassEnv) == "1" {
		os.Exit(system.AskpassClientMain(os.Args[1:]))
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.Use(updater.Plugin)
	if err := system.AddDesktopToolPath(); err != nil {
		log.Printf("could not initialize desktop tool paths: %v", err)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := system.AddLoginShellPath(ctx); err != nil {
			log.Print(err)
		}
	}()
	requests := listenForOpens()
	if err := registerFonts(); err != nil {
		log.Fatal(err)
	}
	dir, err := userDataDir()
	if err != nil {
		log.Fatal(err)
	}
	// The backend reports from its goroutines: events reach the window's thread through its Post.
	var post func(func())
	var postMu sync.Mutex
	var a *app
	emit := func(ev shared.AdarEvent) {
		postMu.Lock()
		p := post
		postMu.Unlock()
		if p != nil {
			p(func() { a.onEvent(ev) })
		}
	}
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	b := backend.New(backend.Options{UserDataDir: dir, AppVersion: mygo.App.Version(), Platform: &platform{}, Emit: emit, AskpassExe: exe, Keychain: keychain{}, NotifyPull: showPullNotice, NotifyTerminal: showTerminalNotice, NotifyAgent: showAgentNotice})
	defer b.Close()
	a = newApp(b)
	a.updates = pluginUpdates{}
	a.notifyCommits = showCommitsNotice
	mygo.App.OnBeforeQuit(a.guardQuit)
	a.store = &fileStorage{path: filepath.Join(dir, "palette.json")}
	// A click on a notification shows what it was about (main thread, so through Post).
	mygo.App.OnNotificationClick(func(id string) {
		postMu.Lock()
		p := post
		postMu.Unlock()
		if p != nil {
			p(func() { a.openNotice(id) })
		}
	})
	mygo.App.WhenReady(func() {
		// Opening the tabs again watches their folders, which MyGo allows once the app runs.
		a.load()
		a.recallWindow()
		a.recallReviews()
		a.installAppMenu(func(id string) {
			postMu.Lock()
			p := post
			postMu.Unlock()
			if p != nil {
				p(func() { a.runCommand(id) })
			}
		})
		dateLocale = userDateLocale()
		mygo.NewWindow(mygo.WindowOptions{
			Title:         "Adar",
			Width:         1440,
			Height:        900,
			MinWidth:      900,
			MinHeight:     560,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			Content: ui.View(func() {
				c := ui.Current()
				postMu.Lock()
				post = c.Post
				postMu.Unlock()
				a.run = func(work func(), done func()) {
					go func() {
						work()
						c.Post(done)
					}()
				}
				a.view()
				a.followUpdateChoice()
				a.takeOpens(requests, c.Post)
				a.installTray(c.Post)
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// userDateLocale is the locale Electron's Intl writes dates in: the user's first language, with their regional
// formats.
func userDateLocale() string {
	lang := "en"
	if langs := mygo.App.PreferredLanguages(); len(langs) > 0 {
		lang = langs[0]
	}
	return mygo.App.Region().FormatLocale(lang)
}

// userDataDir is where Adar keeps its settings: the Electron version's folder, so both read the same files.
func userDataDir() (string, error) {
	if d := os.Getenv("ADAR_USER_DATA"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Adar"), nil
}

// keychain keeps the hosting services' tokens in the system's credential store (MyGo's Secrets), under Adar's own
// service.
type keychain struct{}

func (keychain) Get(key string) ([]byte, error) {
	v, err := mygo.Secrets.Get(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, hosting.ErrNoSecret
	}
	return v, err
}

func (keychain) Set(key string, value []byte) error { return mygo.Secrets.Set(key, value) }

func (keychain) Delete(key string) error {
	if err := mygo.Secrets.Delete(key); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return err
	}
	return nil
}
