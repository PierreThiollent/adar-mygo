package shared

// Converts git remote URLs into browsable web URLs (for "Open in browser") and finds where a remote's pull requests
// live.
//
//	git@github.com:org/repo.git                 → https://github.com/org/repo
//	ssh://git@gitlab.example.com:2222/g/s/r.git → https://gitlab.example.com/g/s/r
//	https://user:token@bitbucket.org/t/r.git    → https://bitbucket.org/t/r
//	git@ssh.dev.azure.com:v3/org/proj/repo      → https://dev.azure.com/org/proj/_git/repo
//	/local/path, file:///x, C:\repo             → nil

import "regexp"

// ParsedRemote is a remote URL taken apart (private in TS, exported here because ParseRemoteURL returns it).
type ParsedRemote struct {
	// Scheme is "http" or "https" for web URLs; everything else is browsed over https.
	Scheme string `json:"scheme"`
	Host   string `json:"host"`
	// Port is nil when the URL names none.
	Port *string `json:"port"`
	Path string  `json:"path"`
	// SSHLike is true for ssh / git / scp-like transports (their port is not the web port).
	SSHLike bool `json:"sshLike"`
}

// remoteURLAliasableHosts are known hosted services that people alias in ~/.ssh/config ("github.com-work").
var remoteURLAliasableHosts = []string{"github.com", "gitlab.com", "bitbucket.org", "codeberg.org"}

// remoteURLAuthority is a URL's authority taken apart (the TS inline result of splitAuthority): host, port (nil for
// none) and, for "ssh://git@host:org/repo" (scp syntax mistakenly prefixed with ssh://), the path after the colon.
type remoteURLAuthority struct {
	host      string
	port      *string
	extraPath string
}

// RemoteHosting is where a remote's pull requests live: its provider, host and owner/name (GitLab: group
// path/project; Data Center: project key/repo).
type RemoteHosting struct {
	Provider HostingProvider `json:"provider"`
	Host     string          `json:"host"`
	Owner    string          `json:"owner"`
	Name     string          `json:"name"`
	// Server is, for GitLab and Bitbucket Data Center, the server's web address (a known server's, else a guess from
	// the remote); for GitHub Enterprise Server its web address (empty for github.com); for Azure DevOps the
	// organization's, https://dev.azure.com/<organization> (Owner is then the project).
	Server string `json:"server,omitempty"`
}

// HostingRemote is a RemoteHosting and the name of its remote (the TS RemoteHosting & { remote }, returned by
// pickHostingRemote).
type HostingRemote struct {
	RemoteHosting
	Remote string `json:"remote"`
}

// GithubRepo is the owner/name of a github.com remote (the TS inline result of githubRepoOf).
type GithubRepo struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

// remoteURLServer is a server pull requests are on for (TS private Server { url; hosts }, which HostingServer
// satisfies).
type remoteURLServer = HostingServer

// remoteURLServers are the servers pull requests are on for, by provider (TS private Servers, the shape of
// KnownServers in hosting.ts).
type remoteURLServers = KnownServers

// remoteURLSlug matches an owner or repository name.
var remoteURLSlug = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// remoteURLAzureName matches an Azure DevOps name (organization, project, repository), decoded: no slashes,
// controls or URL punctuation. JS counts the {1,128} in UTF-16 code units, Go in runes.
var remoteURLAzureName = regexp.MustCompile(`^[^\x00-\x1f/\\?#%:@]{1,128}$`)

// RemoteURL is a remote's name and fetch URL, as PickHostingRemote reads them.
type RemoteURL struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// ParseRemoteURL takes a remote URL apart; ok is false for local paths and what is not a remote.
func ParseRemoteURL(raw string) (ParsedRemote, bool) {
	// not ported
	return ParsedRemote{}, false
}

// RemoteWebURL returns the web page of a remote, without credentials or .git; "" for local or unsupported remotes.
func RemoteWebURL(raw string) string {
	// not ported
	return ""
}

// HostingOf says where a remote's pull requests live, with the servers the user signed in to; ok is false when no
// supported provider hosts it.
func HostingOf(raw string, servers KnownServers) (RemoteHosting, bool) {
	// not ported
	return RemoteHosting{}, false
}

// PickHostingRemote returns the remote pull requests are read from: preferred (the one gh was told to use), else
// origin, else the first remote with a supported hosting.
func PickHostingRemote(remotes []RemoteURL, servers KnownServers, preferred string) (HostingRemote, bool) {
	// not ported
	return HostingRemote{}, false
}

// GithubRepoOf returns owner/name of a github.com remote (aliases such as "github.com-work" included).
func GithubRepoOf(raw string) (GithubRepo, bool) {
	// not ported
	return GithubRepo{}, false
}

// RemoteProvider returns a short provider label for menus ("GitHub", "GitLab"…), "" for unknown hosts.
func RemoteProvider(raw string) string {
	// not ported
	return ""
}
