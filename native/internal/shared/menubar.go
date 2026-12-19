package shared

// MenuBarMethod is the name of a method of MenuBarAPI on the invoke channel.
type MenuBarMethod string

// The menu bar panel's methods on the invoke channel.
const (
	MenuBarMethodState      MenuBarMethod = "menuBarState"
	MenuBarMethodUseRepo    MenuBarMethod = "menuBarUseRepo"
	MenuBarMethodOpenInAdar MenuBarMethod = "menuBarOpenInAdar"
	MenuBarMethodHide       MenuBarMethod = "menuBarHide"
	MenuBarMethodShowMenu   MenuBarMethod = "menuBarShowMenu"
	MenuBarMethodSetHeight  MenuBarMethod = "menuBarSetHeight"
)

// MenuBarMethods lists MenuBarAPI's methods.
var MenuBarMethods = []MenuBarMethod{MenuBarMethodState, MenuBarMethodUseRepo, MenuBarMethodOpenInAdar, MenuBarMethodHide, MenuBarMethodShowMenu, MenuBarMethodSetHeight}

// PanelAPIMethods are the backend methods the panel window may call: reading a repository, plus fetch, pull and push.
var PanelAPIMethods = []APIMethod{"getSettings", "getRecentRepos", "getRefs", "getStatus", "getLog", "fetch", "pull", "push"}

// MenuBarState is what the menu bar panel shows besides the repository.
type MenuBarState struct {
	// LastFetch maps a repository path to when Adar last fetched it (ms since epoch), for fetches since the app
	// started.
	LastFetch map[string]int64 `json:"lastFetch"`
}

// MenuBarAPI is what the menu bar panel calls besides PanelAPIMethods.
type MenuBarAPI interface {
	MenuBarState() (MenuBarState, error)
	// MenuBarUseRepo opens repo for the panel as Adar opens a tab (refusing untrusted repositories with
	// UNTRUSTED_REPO).
	MenuBarUseRepo(repo string) (RepoInfo, error)
	// MenuBarOpenInAdar brings Adar's window to the front (opening it if needed) and switches to repo unless it is
	// empty.
	MenuBarOpenInAdar(repo string) error
	MenuBarHide() error
	// MenuBarShowMenu shows the panel's "…" menu: notifications, Settings…, Quit.
	MenuBarShowMenu() error
	// MenuBarSetHeight fits the panel window to its content.
	MenuBarSetHeight(height float64) error
}

// The menu bar panel's size.
const (
	PanelWidth     = 380
	PanelMinHeight = 180
	PanelMaxHeight = 640
)
