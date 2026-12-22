package main

// The app's state: what the window shows lives in signals, loaded from the backend and changed by the user's
// actions (src/renderer/src/store/appStore.ts).

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/backend"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// openTab is an open repository's tab.
type openTab struct {
	Path string
	Info shared.RepoInfo
}

// app is Adar's window state.
type app struct {
	b *backend.Backend
	// updates checks for new versions of Adar; nil in tests.
	updates updateChecker
	// notifyCommits tells of the commits a fetch brought to repo; nil in tests.
	notifyCommits func(title, body, repo string)
	// changed are the repositories to read again soon: all of them (true), or their status.
	changed map[string]bool
	// picture is the one a terminal's link shows large.
	picture *ui.Signal[*terminalPicture]
	// groupColorFor is the group whose custom colour is being chosen; suggested the folders whose repositories Adar
	// already offered to group.
	groupColorFor *ui.Signal[*shared.TabGroup]
	suggested     map[string]bool
	// tipColors are the lanes of the branches' commits in the graph, which the left panel draws them in.
	tipColors *ui.Signal[map[string]int]
	// revealed counts the branches chosen in the left panel, for the graph to show each one's commit.
	revealed *ui.Signal[int]
	// refDrop is the menu of a ref dropped on another.
	refDrop *ui.Signal[*refDropMenu]
	// graphScope is which branches each repository's graph was last read with.
	graphScope map[string]string
	// quitting: the user agreed to lose what is open.
	quitting bool

	settings         *ui.Signal[shared.AppSettings]
	commitAvatars    commitAvatarQueue
	avatarCandidates *ui.Memo[map[string]string]
	recent           *ui.Signal[[]shared.RecentRepo]
	info             *ui.Signal[shared.AppInfo]
	identity         *ui.Signal[*shared.Identity]
	// tabs are the open repositories, in the tab bar's order; active is the path of the one shown ("" for the
	// welcome screen).
	tabs   *ui.Signal[[]openTab]
	active *ui.Signal[string]
	// refs and logs are each open repository's refs and first page of commits, once read.
	refs *ui.Signal[map[string]shared.RefsResult]
	logs *ui.Signal[map[string][]shared.Commit]
	// more says, for each open repository, whether its log has more pages, and loadingMore whether one is read.
	more        map[string]bool
	loadingMore map[string]bool
	// collapsedSections and folders are what the user closed or opened in the left panel.
	collapsedSections *ui.Signal[map[sectionID]bool]
	folders           *ui.Signal[map[string]folderChoices]
	// details are the commits' details read, by detailsKey.
	details *ui.Signal[map[string]shared.CommitDetails]
	// selected is each open repository's selection in the graph.
	selected *ui.Signal[map[string]selection]
	// drafts are the commit messages being written, by repository.
	drafts *ui.Signal[map[string]commitDraft]
	// center is the diff shown in each repository's tab in place of the graph, nil for the graph.
	center *ui.Signal[map[string]*shared.DiffTarget]
	// reflogOpen is the reflog view each repository's tab shows in place of the graph, and what it shows.
	reflogOpen *ui.Signal[map[string]reflogMode]
	// lostCommits are the commits no branch reaches any more, and dangling those no reflog remembers either.
	lostCommits *ui.Signal[map[string]loadable[shared.LostCommits]]
	dangling    *ui.Signal[map[string]loadable[[]shared.DanglingCommit]]
	// worktreeLists are each repository tab's worktrees, the main one first; newWorktreeFor asks for a new one.
	worktreeLists  *ui.Signal[map[string][]shared.Worktree]
	newWorktreeFor *ui.Signal[*newWorktreeRequest]
	// paletteOpen shows the command palette, consoleOpen the Git console.
	paletteOpen, consoleOpen *ui.Signal[bool]
	paletteFiles             map[string]*shared.FileListing
	paletteLoad              uint64
	// leftHidden and rightHidden hide the left and right panels.
	leftHidden, rightHidden *ui.Signal[bool]
	// terms are the terminals' tabs and panes, by owner; termRev changes with them; termObjs the terminals drawn.
	terms    *terminalSplits
	termRev  *ui.Signal[int]
	termObjs map[string]*termEntry
	// accents are those offered for a letter held in a terminal, accentAt where that letter is drawn.
	accents  *ui.Signal[*accentMenu]
	accentAt *ui.Signal[ui.Rect]
	// termFind are the owners whose terminal find bar is open; termHasFocus tells whether their terminals hold the keyboard.
	termFind     *ui.Set[string]
	termHasFocus map[string]func() bool
	// console is the Git console's lines, made on first use.
	console *gitConsole
	// store keeps the palette's recent commands and the console's history.
	store paletteStorage
	// nativeMenu says the app's menu bar holds the commands, and takes their shortcuts.
	nativeMenu bool
	// docs are the files open to edit, by full path; docsRev changes with them.
	fileDrafts editorDrafts
	draftAfter func(time.Duration, func()) func()
	docs       map[string]*editorDoc
	docsRev    *ui.Signal[int]
	// filesOpen is the file each repository's Files view shows ("" for none yet), while it shows; lastFile the one
	// it was on when it closed.
	filesOpen *ui.Signal[map[string]string]
	lastFile  map[string]string
	// mdDoc is the Markdown document read over the window; sheet the file edited over it ("" for none).
	mdDoc *ui.Signal[*openMarkdownDoc]
	sheet *ui.Signal[string]
	// treeWidth is the width of the Files view's tree, treeHidden hides it.
	treeWidth  *ui.Signal[float32]
	treeHidden *ui.Signal[bool]
	// fileViews are the file histories and blames shown in place of the graph, by repository.
	fileViews *ui.Signal[map[string]*fileView]
	// historyWidth is the width of a file history's list of commits, blameWidth that of a blame's gutter.
	historyWidth *ui.Signal[float32]
	blameWidth   *ui.Signal[float64]
	// columns are the widths of the graph's columns.
	columns *ui.Signal[columnWidths]
	// fetchedAt is when each repository was fetched last, and fetching whether a fetch runs.
	fetchedAt *ui.Signal[map[string]time.Time]
	fetching  map[string]bool
	// now is the time, a minute at most behind.
	now *ui.Signal[time.Time]
	// question is the question the window asks, nil for none.
	question *ui.Signal[*question]
	// credentials are git's and ssh's prompts waiting for an answer; credential is the one the window shows.
	// cleanupFor and keptFor name the repository whose "Clean up branches" or branches never cleaned up show.
	cleanupFor, keptFor *ui.Signal[string]
	// remotesFor and addRemoteFor name the repository whose remotes, or the remote to add, show.
	remotesFor, addRemoteFor *ui.Signal[string]
	// rewordFor is the commit whose message the message dialog edits.
	rewordFor *ui.Signal[*rewordTarget]
	// conflictOpen is the conflicted file the conflict tool shows, by repository.
	continueOffers map[string]*continueOffer
	conflictOpen   *ui.Signal[map[string]string]
	// rebaseOpen is the base of the interactive rebase the editor shows, by repository.
	rebaseOpen *ui.Signal[map[string]string]
	// histories are the repositories' undo histories; historyRev changes with each of them.
	histories map[string]*repoHistory
	// mergePrefills are the merge messages prefilled in the composer, by repository.
	mergePrefills map[string]messageParts
	historyRev    *ui.Signal[int]
	credentials   *ui.Signal[[]shared.AdarEvent]
	credential    *ui.Signal[*shared.AdarEvent]
	// fileView shows the right panel's files as paths or as a tree.
	fileView *ui.Signal[detailsViewMode]
	// identityOpen shows the identity dialog for a repository ("" for the global identity).
	identityOpen *ui.Signal[*string]
	// searchOpen shows the graph's search bar.
	searchOpen *ui.Signal[bool]
	// window is the window the app shows in, nil until its view is made.
	window *ui.Context
	// status is each repository's working tree status.
	status *ui.Signal[map[string]shared.WorkingStatus]
	// hidden are the refs hidden from each repository's graph (full names), and solo the one ref it shows
	// alone, "" for all.
	hidden *ui.Signal[map[string]map[string]bool]
	solo   *ui.Signal[map[string]string]
	// initOpen and cloneOpen show the dialogs that start and clone a repository; lastParent is the folder they
	// last put one in.
	initOpen, cloneOpen *ui.Signal[bool]
	lastParent          *ui.Signal[string]
	// progress is git's latest progress line of the operation shown.
	progress *ui.Signal[string]
	// ops is the progress of the network operations running, as git reports it; opSeq numbers their ids.
	ops   *ui.Signal[opsProgress]
	opSeq atomic.Int64
	// conns are the hosting services' sign-ins, pulls each repository's pull requests, and pullsLoading the
	// repositories whose pull requests are being read.
	conns        *ui.Signal[pullConnections]
	pulls        *ui.Signal[map[string]repoPulls]
	pullsLoading map[string]bool
	// createPullFor is what the create dialog starts from, nil when it is closed.
	createPullFor *ui.Signal[*createPullTarget]
	// reviewFor is the pull request review each repository tab shows in place of the graph; reviews what was read
	// of each (by reviewKey); reviewDrafts the comments kept for each pull request's review (by pullKey); viewedMarks
	// the files marked Viewed in Adar where the service keeps no marks (pullKey → path → head).
	reviewFor    *ui.Signal[map[string]*reviewTarget]
	reviews      *ui.Signal[map[string]reviewEntry]
	reviewDrafts *ui.Signal[map[string][]shared.DraftComment]
	viewedMarks  *ui.Signal[map[string]viewedFiles]
	// workReviewed is the version of each agent's work last reviewed (by workKey); workChanged when a worktree under
	// review last changed.
	workReviewed *ui.Signal[map[string]shared.WorkReviewMark]
	workChanged  *ui.Signal[map[string]time.Time]
	// inboxFor are the repository tabs showing the inbox in place of the graph.
	inboxFor *ui.Signal[map[string]bool]
	// notices are the pull requests as the last reading of this run saw them, for notifications.
	notices pullNoticeTracker
	// connectFor is the service the dialog turning pull requests on is open for, nil when it is closed.
	connectFor *ui.Signal[*connectTarget]
	// pullCommitCache are pull requests' commits, by repository, number and head.
	pullCommitCache *ui.Signal[map[string]pullCommitList]
	// busy are the operations running, by "kind:repo", with what the status bar says of them.
	busy *ui.Signal[busyOps]
	// settingsOpen shows the settings.
	settingsOpen *ui.Signal[bool]
	// opening is the path being opened, "" when none.
	opening *ui.Signal[string]
	// untrusted is the repository waiting for the user to trust it, with what its config runs.
	untrusted *ui.Signal[*untrustedRepo]
	// run runs work off the window's thread and done back on it (a goroutine and Context.Post; synchronous in
	// tests).
	run func(work func(), done func())
}

// untrustedRepo is a repository the trust gate held back.
type untrustedRepo struct {
	Path    string
	Message string
	Details []string
}

func deepEqual[T any](a, b T) bool { return reflect.DeepEqual(a, b) }

// newApp is the state of a window over b, empty until load.
func newApp(b *backend.Backend) *app {
	a := &app{
		b:                 b,
		changed:           map[string]bool{},
		graphScope:        map[string]string{},
		picture:           ui.NewSignal[*terminalPicture](nil),
		refDrop:           ui.NewSignal[*refDropMenu](nil),
		revealed:          ui.NewSignal(0),
		tipColors:         ui.NewSignalFunc(map[string]int{}, maps.Equal[map[string]int]),
		groupColorFor:     ui.NewSignal[*shared.TabGroup](nil),
		suggested:         map[string]bool{},
		settings:          ui.NewSignalFunc(shared.DefaultSettings, deepEqual[shared.AppSettings]),
		recent:            ui.NewSignalFunc([]shared.RecentRepo(nil), deepEqual[[]shared.RecentRepo]),
		info:              ui.NewSignalFunc(shared.AppInfo{}, deepEqual[shared.AppInfo]),
		identity:          ui.NewSignal[*shared.Identity](nil),
		tabs:              ui.NewSignalFunc([]openTab(nil), deepEqual[[]openTab]),
		active:            ui.NewSignal(""),
		opening:           ui.NewSignal(""),
		settingsOpen:      ui.NewSignal(false),
		initOpen:          ui.NewSignal(false),
		cloneOpen:         ui.NewSignal(false),
		lastParent:        ui.NewSignal(""),
		progress:          ui.NewSignal(""),
		ops:               ui.NewSignalFunc(opsProgress{}, deepEqual[opsProgress]),
		busy:              ui.NewSignalFunc(busyOps{}, deepEqual[busyOps]),
		conns:             ui.NewSignalFunc(pullConnections{}, deepEqual[pullConnections]),
		pulls:             ui.NewSignalFunc(map[string]repoPulls{}, deepEqual[map[string]repoPulls]),
		pullsLoading:      map[string]bool{},
		connectFor:        ui.NewSignal[*connectTarget](nil),
		createPullFor:     ui.NewSignal[*createPullTarget](nil),
		inboxFor:          ui.NewSignalFunc(map[string]bool{}, deepEqual[map[string]bool]),
		reviewFor:         ui.NewSignalFunc(map[string]*reviewTarget{}, deepEqual[map[string]*reviewTarget]),
		reviews:           ui.NewSignalFunc(map[string]reviewEntry{}, func(x, y map[string]reviewEntry) bool { return false }),
		reviewDrafts:      ui.NewSignalFunc(map[string][]shared.DraftComment{}, deepEqual[map[string][]shared.DraftComment]),
		viewedMarks:       ui.NewSignalFunc(map[string]viewedFiles{}, deepEqual[map[string]viewedFiles]),
		workReviewed:      ui.NewSignalFunc(map[string]shared.WorkReviewMark{}, maps.Equal[map[string]shared.WorkReviewMark]),
		workChanged:       ui.NewSignalFunc(map[string]time.Time{}, maps.Equal[map[string]time.Time]),
		pullCommitCache:   ui.NewSignalFunc(map[string]pullCommitList{}, func(x, y map[string]pullCommitList) bool { return false }),
		refs:              ui.NewSignalFunc(map[string]shared.RefsResult{}, deepEqual[map[string]shared.RefsResult]),
		logs:              ui.NewSignalFunc(map[string][]shared.Commit{}, deepEqual[map[string][]shared.Commit]),
		selected:          ui.NewSignalFunc(map[string]selection{}, deepEqual[map[string]selection]),
		status:            ui.NewSignalFunc(map[string]shared.WorkingStatus{}, deepEqual[map[string]shared.WorkingStatus]),
		searchOpen:        ui.NewSignal(false),
		identityOpen:      ui.NewSignal[*string](nil),
		fileView:          ui.NewSignal(detailsPath),
		accents:           ui.NewSignal[*accentMenu](nil),
		accentAt:          ui.NewSignal(ui.Rect{}),
		question:          ui.NewSignal[*question](nil),
		cleanupFor:        ui.NewSignal(""),
		keptFor:           ui.NewSignal(""),
		remotesFor:        ui.NewSignal(""),
		addRemoteFor:      ui.NewSignal(""),
		rewordFor:         ui.NewSignal[*rewordTarget](nil),
		conflictOpen:      ui.NewSignalFunc(map[string]string{}, maps.Equal[map[string]string]),
		rebaseOpen:        ui.NewSignalFunc(map[string]string{}, maps.Equal[map[string]string]),
		histories:         map[string]*repoHistory{},
		mergePrefills:     map[string]messageParts{},
		historyRev:        ui.NewSignal(0),
		credentials:       ui.NewSignalFunc[[]shared.AdarEvent](nil, deepEqual[[]shared.AdarEvent]),
		credential:        ui.NewSignal[*shared.AdarEvent](nil),
		fetchedAt:         ui.NewSignalFunc(map[string]time.Time{}, deepEqual[map[string]time.Time]),
		fetching:          map[string]bool{},
		now:               ui.NewSignal(time.Now()),
		columns:           ui.NewSignalFunc(defaultWidths, deepEqual[columnWidths]),
		center:            ui.NewSignalFunc(map[string]*shared.DiffTarget{}, deepEqual[map[string]*shared.DiffTarget]),
		fileViews:         ui.NewSignalFunc(map[string]*fileView{}, deepEqual[map[string]*fileView]),
		store:             &fileStorage{},
		paletteOpen:       ui.NewSignal(false),
		termRev:           ui.NewSignal(0),
		termObjs:          map[string]*termEntry{},
		termFind:          ui.NewSet[string](),
		termHasFocus:      map[string]func() bool{},
		fileDrafts:        editorDrafts{backend: b, repos: map[string][]shared.DraftInfo{}, pending: map[string]*draftLoad{}, tidied: map[string]bool{}},
		docs:              map[string]*editorDoc{},
		docsRev:           ui.NewSignal(0),
		filesOpen:         ui.NewSignalFunc(map[string]string{}, maps.Equal[map[string]string]),
		lastFile:          map[string]string{},
		treeWidth:         ui.NewSignal[float32](250),
		mdDoc:             ui.NewSignal[*openMarkdownDoc](nil),
		sheet:             ui.NewSignal(""),
		treeHidden:        ui.NewSignal(false),
		consoleOpen:       ui.NewSignal(false),
		leftHidden:        ui.NewSignal(false),
		rightHidden:       ui.NewSignal(false),
		worktreeLists:     ui.NewSignalFunc(map[string][]shared.Worktree{}, deepEqual[map[string][]shared.Worktree]),
		newWorktreeFor:    ui.NewSignal[*newWorktreeRequest](nil),
		reflogOpen:        ui.NewSignalFunc(map[string]reflogMode{}, maps.Equal[map[string]reflogMode]),
		lostCommits:       ui.NewSignalFunc(map[string]loadable[shared.LostCommits]{}, func(x, y map[string]loadable[shared.LostCommits]) bool { return false }),
		dangling:          ui.NewSignalFunc(map[string]loadable[[]shared.DanglingCommit]{}, func(x, y map[string]loadable[[]shared.DanglingCommit]) bool { return false }),
		historyWidth:      ui.NewSignal[float32](340),
		blameWidth:        ui.NewSignal(340.0),
		drafts:            ui.NewSignalFunc(map[string]commitDraft{}, deepEqual[map[string]commitDraft]),
		hidden:            ui.NewSignalFunc(map[string]map[string]bool{}, deepEqual[map[string]map[string]bool]),
		solo:              ui.NewSignalFunc(map[string]string{}, deepEqual[map[string]string]),
		details:           ui.NewSignalFunc(map[string]shared.CommitDetails{}, deepEqual[map[string]shared.CommitDetails]),
		more:              map[string]bool{},
		collapsedSections: ui.NewSignalFunc(map[sectionID]bool{}, deepEqual[map[sectionID]bool]),
		folders:           ui.NewSignalFunc(map[string]folderChoices{}, deepEqual[map[string]folderChoices]),
		loadingMore:       map[string]bool{},
		untrusted:         ui.NewSignal[*untrustedRepo](nil),
		run:               func(work func(), done func()) { work(); done() },
		terms:             &terminalSplits{backend: b, infos: map[string]shared.TerminalInfo{}, workspaces: map[string]terminalWorkspace{}, choices: map[string]terminalChoice{}},
	}
	a.avatarCandidates = ui.NewMemoFunc(func() map[string]string {
		repo := a.active.Get()
		pulls := a.pulls.Get()[repo].Data
		if pulls == nil || pulls.Provider != shared.HostingProviderGithub || pulls.Remote == "" {
			return nil
		}
		return publishedAvatarCommits(a.logs.Get()[repo], a.refs.Get()[repo].Remotes, pulls.Remote)
	}, deepEqual[map[string]string])
	return a
}

// load reads the settings, the recent repositories, the app's info and the identity, and reopens the tabs
// open when Adar last quit. It blocks: call it off the window's thread, or before the window opens.
func (a *app) load() {
	if s, err := a.b.Settings(); err == nil {
		a.settings.Set(s)
	}
	a.refreshRecent()
	if info, err := a.b.AppInfo(); err == nil {
		a.info.Set(info)
	}
	if id, err := a.b.Identity(""); err == nil {
		a.identity.Set(&id)
	}
	s := a.settings.Peek()
	var tabs []openTab
	for _, p := range s.OpenTabs {
		// A repository gone or no longer trusted stays closed.
		if info, err := a.b.OpenRepo(p); err == nil && !slices.ContainsFunc(tabs, func(t openTab) bool { return t.Path == info.Path }) {
			tabs = append(tabs, openTab{Path: info.Path, Info: info})
		}
	}
	a.tabs.Set(tabs)
	if s.ActiveTab != nil && slices.ContainsFunc(tabs, func(t openTab) bool { return t.Path == *s.ActiveTab }) {
		a.active.Set(*s.ActiveTab)
	} else if len(tabs) > 0 {
		a.active.Set(tabs[0].Path)
	}
}

func (a *app) refreshRecent() {
	if r, err := a.b.RecentRepos(); err == nil {
		a.recent.Set(r)
	}
}

// saveTabs keeps the open tabs and the active one in the settings.
func (a *app) saveTabs() {
	var paths []string
	for _, t := range a.tabs.Peek() {
		paths = append(paths, t.Path)
	}
	active := a.active.Peek()
	patch := map[string]any{"openTabs": append([]string{}, paths...), "activeTab": nil}
	if shared.IsGroupOwner(active) {
		// A group's view is not a tab to come back to.
		delete(patch, "activeTab")
	} else if active != "" {
		patch["activeTab"] = active
	}
	if s, err := a.b.UpdateSettings(patch); err == nil {
		a.settings.Set(s)
	}
}

// openRepo opens the repository at path in a tab, or shows its tab when it is open; an untrusted one asks the
// user first.
func (a *app) openRepo(path string) { a.openRepoThen(path, nil) }

// openRepoThen opens the repository at path, then calls then with what it read once its tab shows.
func (a *app) openRepoThen(path string, then func(shared.RepoInfo)) {
	if a.opening.Peek() != "" {
		return
	}
	a.opening.Set(path)
	var (
		info shared.RepoInfo
		err  error
	)
	var found []shared.FoundRepo
	a.run(func() {
		info, err = a.b.OpenRepo(path)
		if then == nil && codeOfErr(err) == shared.CodeNotARepo {
			var scanErr error
			found, scanErr = a.b.FindRepositories(path)
			if scanErr != nil {
				err = scanErr
			}
		}
	}, func() {
		a.opening.Set("")
		if len(found) > 0 {
			a.openFolderOfRepos(path, found)
			return
		}
		var e *shared.AdarError
		if errors.As(err, &e) && e.Code == shared.CodeUntrustedRepo {
			a.untrusted.Set(&untrustedRepo{Path: path, Message: e.Message, Details: e.Details})
			return
		}
		if err != nil {
			a.toastError(err)
			return
		}
		a.showTab(info)
		a.refreshRecent()
		if then != nil {
			then(info)
			return
		}
		a.suggestGroup(info.Path)
	})
}

// trustAndOpen trusts the repository the gate held back, then opens it.
func (a *app) trustAndOpen() {
	u := a.untrusted.Peek()
	a.untrusted.Set(nil)
	if u == nil {
		return
	}
	var err error
	a.run(func() { err = a.b.TrustRepo(u.Path) }, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.openRepo(u.Path)
	})
}

// showTab adds a tab for info (or keeps its tab) and shows it.
func (a *app) showTab(info shared.RepoInfo) {
	tabs := slices.Clone(a.tabs.Peek())
	if i := slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == info.Path }); i >= 0 {
		tabs[i].Info = info
	} else {
		tabs = append(tabs, openTab{Path: info.Path, Info: info})
	}
	a.tabs.Set(tabs)
	a.active.Set(info.Path)
	a.saveTabs()
}

// removeTab closes the tab of path without asking; the one beside it shows when it was active.
func (a *app) removeTab(path string) {
	a.dismissContinue(path)
	tabs := slices.Clone(a.tabs.Peek())
	i := slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == path })
	if i < 0 {
		return
	}
	tabs = slices.Delete(tabs, i, i+1)
	a.tabs.Set(tabs)
	if a.active.Peek() == path {
		next := ""
		if len(tabs) > 0 {
			next = tabs[min(i, len(tabs)-1)].Path
		}
		a.active.Set(next)
	}
	a.b.CloseRepo(path)
	a.saveTabs()
}

// removeRecent forgets a recent repository.
func (a *app) removeRecent(path string) {
	if err := a.b.RemoveRecentRepo(path); err != nil {
		a.toastError(err)
	}
	a.refreshRecent()
}

// activeTab is the tab shown, following the choice; ok is false on the welcome screen.
func (a *app) activeTab() (openTab, bool) {
	p := a.active.Get()
	for _, t := range a.tabs.Get() {
		if t.Path == p {
			return t, true
		}
	}
	return openTab{}, false
}

// repoName is the name a repository shows under.
func repoName(path string) string { return filepath.Base(path) }

// loadRefs reads the refs and the graph's first page of an open repository.
func (a *app) loadRefs(path string) {
	var (
		refs                       shared.RefsResult
		page                       shared.CommitPage
		status                     shared.WorkingStatus
		refsErr, logErr, statusErr error
	)
	st := a.settings.Peek()
	hidden, solo := a.hidden.Peek()[path], a.solo.Peek()[path]
	// As many commits as the graph shows already, so that reading it again does not cut it short.
	loaded := max(st.GraphPageSize, len(a.logs.Peek()[path]))
	a.run(func() {
		if refs, refsErr = a.b.Refs(path); refsErr != nil {
			return
		}
		page, logErr = a.b.Log(path, shared.LogOptions{MaxCount: loaded, Revisions: graphRevisions(&refs, hidden, solo, st.GraphShowRemotes)})
		status, statusErr = a.b.Status(path)
	}, func() {
		before := a.shownIn(path)
		if statusErr == nil {
			m := maps.Clone(a.status.Peek())
			m[path] = status
			a.status.Set(m)
			a.checkContinue(path)
		}
		if refsErr == nil {
			m := maps.Clone(a.refs.Peek())
			m[path] = refs
			a.refs.Set(m)
		}
		if refsErr == nil && logErr == nil {
			a.graphScope[path] = fmt.Sprint(hidden, solo, st.GraphShowRemotes)
			m := maps.Clone(a.logs.Peek())
			m[path] = page.Commits
			a.logs.Set(m)
			a.more[path] = page.HasMore
		}
		a.settle(path, before)
	})
}

// selectRow selects a row of the active repository's graph.
func (a *app) selectRow(path string, sel selection) {
	m := maps.Clone(a.selected.Peek())
	m[path] = sel
	a.selected.Set(m)
}

// refresh reads an open repository again: its info (HEAD, operation) and its refs.
func (a *app) refresh(path string) {
	var (
		info shared.RepoInfo
		err  error
	)
	a.run(func() { info, err = a.b.RepoInfo(path) }, func() {
		if err != nil {
			return
		}
		tabs := slices.Clone(a.tabs.Peek())
		if i := slices.IndexFunc(tabs, func(t openTab) bool { return t.Path == path }); i >= 0 {
			tabs[i].Info = info
			a.tabs.Set(tabs)
			a.checkContinue(path)
		}
		a.loadRefs(path)
	})
}

// checkout checks out a branch (local or remote) or a commit in an open repository.
func (a *app) checkout(path, ref string) {
	var err error
	a.run(func() { err = a.b.Checkout(path, ref, shared.ForceOptions{}) }, func() {
		if err != nil {
			a.toastError(err)
			return
		}
		a.refresh(path)
	})
}

// onEvent hears what the backend reports (on the window's thread).
func (a *app) onEvent(ev shared.AdarEvent) {
	switch ev.Type {
	case shared.EventProgress:
		if !ev.Done {
			a.progress.Set(ev.Message)
		}
		a.ops.Set(a.ops.Peek().with(ev))
	case shared.EventCredentialRequest:
		a.onCredentialRequest(ev)
	case shared.EventRepoChanged:
		a.onRepoChanged(ev.RepoPath, ev.Scopes)
	case shared.EventAgents:
		a.onAgentEvents(ev.Events)
	default:
		a.onTerminalEvent(ev)
	}
}

// loadMore reads the next page of a repository's log, when it has one and none is being read.
func (a *app) loadMore(path string) {
	if !a.more[path] || a.loadingMore[path] {
		return
	}
	a.loadingMore[path] = true
	skip := len(a.logs.Peek()[path])
	var (
		page shared.CommitPage
		err  error
	)
	st := a.settings.Peek()
	refs := a.refs.Peek()[path]
	revs := graphRevisions(&refs, a.hidden.Peek()[path], a.solo.Peek()[path], st.GraphShowRemotes)
	a.run(func() {
		page, err = a.b.Log(path, shared.LogOptions{MaxCount: st.GraphPageSize, Skip: skip, Revisions: revs})
	}, func() {
		a.loadingMore[path] = false
		if err != nil {
			a.more[path] = false
			return
		}
		m := maps.Clone(a.logs.Peek())
		m[path] = append(slices.Clone(m[path]), page.Commits...)
		a.logs.Set(m)
		a.more[path] = page.HasMore
	})
}

// loadStatus reads a repository's working tree status again, then runs then (if any).
func (a *app) loadStatus(path string, then ...func()) {
	var (
		status shared.WorkingStatus
		err    error
	)
	a.run(func() { status, err = a.b.Status(path) }, func() {
		if err != nil {
			return
		}
		before := a.shownIn(path)
		m := maps.Clone(a.status.Peek())
		m[path] = status
		a.status.Set(m)
		a.checkContinue(path)
		a.settle(path, before)
		for _, f := range then {
			f()
		}
	})
}
