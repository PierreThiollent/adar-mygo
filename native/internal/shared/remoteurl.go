package shared

// Converts git remote URLs into browsable web URLs (for "Open in browser") and finds where a remote's pull requests
// live.
//
//	git@github.com:org/repo.git                 → https://github.com/org/repo
//	ssh://git@gitlab.example.com:2222/g/s/r.git → https://gitlab.example.com/g/s/r
//	https://user:token@bitbucket.org/t/r.git    → https://bitbucket.org/t/r
//	git@ssh.dev.azure.com:v3/org/proj/repo      → https://dev.azure.com/org/proj/_git/repo
//	/local/path, file:///x, C:\repo             → nil

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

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
	raw = strings.TrimSpace(raw)
	if m := remoteScheme.FindStringSubmatch(raw); m != nil {
		proto := strings.ToLower(m[1])
		if proto == "file" {
			return ParsedRemote{}, false
		}
		authority, path, _ := strings.Cut(m[2], "/")
		a := splitAuthority(authority)
		if a.host == "" {
			return ParsedRemote{}, false
		}
		if a.extraPath != "" {
			if path != "" {
				path = "/" + path
			}
			path = a.extraPath + path
		}
		ssh := proto != "http" && proto != "https"
		if ssh {
			proto = "https"
		}
		return ParsedRemote{Scheme: proto, Host: a.host, Port: a.port, Path: path, SSHLike: ssh}, true
	}
	m := remoteSCP.FindStringSubmatch(raw)
	if m == nil || driveHost.MatchString(m[1]) {
		return ParsedRemote{}, false
	}
	return ParsedRemote{Scheme: "https", Host: m[1], Path: m[2], SSHLike: true}, true
}

var (
	remoteScheme  = regexp.MustCompile(`(?i)^([a-z][a-z0-9+.-]*)://(.*)$`)
	remoteSCP     = regexp.MustCompile(`^(?:[^@/\s]+@)?([^:/\s]+):(.*)$`)
	driveHost     = regexp.MustCompile(`^[a-zA-Z]$`)
	remotePort    = regexp.MustCompile(`^\d+$`)
	remoteSCM     = regexp.MustCompile(`^(?:(.+)/)?scm/([^/]+)/([^/]+)$`)
	remoteContext = regexp.MustCompile(`^[a-zA-Z0-9/._-]*$`)
	githubOwner   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	azureLegacy   = regexp.MustCompile(`^[a-z0-9-]+\.visualstudio\.com$`)
)

// splitAuthority strips credentials before inspecting the host or port.
func splitAuthority(s string) remoteURLAuthority {
	s = s[strings.LastIndexByte(s, '@')+1:]
	var a remoteURLAuthority
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return remoteURLAuthority{host: s}
		}
		a.host = s[:end+1]
		if port, ok := strings.CutPrefix(s[end+1:], ":"); ok && remotePort.MatchString(port) {
			a.port = &port
		}
		return a
	}
	host, after, _ := strings.Cut(s, ":")
	a.host = host
	if remotePort.MatchString(after) {
		a.port = &after
	} else {
		a.extraPath = after
	}
	return a
}

// remoteParts resolves SSH aliases and removes Git's repository suffix.
func remoteParts(p ParsedRemote) (string, string) {
	host := strings.ToLower(p.Host)
	for _, known := range remoteURLAliasableHosts {
		if strings.HasPrefix(host, known+"-") || strings.HasPrefix(host, known+"_") {
			host = known
			break
		}
	}
	path := strings.Trim(p.Path, "/")
	if len(path) >= 4 && strings.EqualFold(path[len(path)-4:], ".git") {
		path = strings.TrimRight(path[:len(path)-4], "/")
	}
	return host, path
}

// webHost keeps only web ports, never SSH ports.
func webHost(p ParsedRemote, host string) string {
	if !p.SSHLike && p.Port != nil {
		return host + ":" + *p.Port
	}
	return host
}

// remoteSlug excludes path traversal even when the characters form a valid slug.
func remoteSlug(s string) bool { return s != "." && s != ".." && remoteURLSlug.MatchString(s) }

// githubRemote restricts public GitHub requests to valid owner and repository names.
func githubRemote(p ParsedRemote, host, path string) (GithubRepo, bool) {
	owner, name, _ := strings.Cut(path, "/")
	if host != "github.com" || !p.SSHLike && p.Port != nil && *p.Port != "443" || !githubOwner.MatchString(owner) || !remoteSlug(name) {
		return GithubRepo{}, false
	}
	return GithubRepo{Owner: owner, Name: name}, true
}

// azureName decodes a single Azure path component and rejects separators.
func azureName(raw string) string {
	name, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(name) || !remoteURLAzureName.MatchString(name) || shortText(name, 128) != name || strings.HasPrefix(name, ".") || strings.TrimSpace(name) != name {
		return ""
	}
	return name
}

// encodeComponent follows encodeURIComponent, including spaces and literal plus signs.
func encodeComponent(s string) string {
	return strings.NewReplacer("+", "%20", "%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*").Replace(url.QueryEscape(s))
}

// azureRemote maps SSH and legacy collection URLs to a single organization address.
func azureRemote(host, path string) (RemoteHosting, bool) {
	parts := strings.Split(path, "/")
	var org string
	switch {
	case host == "ssh.dev.azure.com" || host == "vs-ssh.visualstudio.com" || strings.HasSuffix(host, ".vs-ssh.visualstudio.com"):
		if len(parts) != 4 || parts[0] != "v3" {
			return RemoteHosting{}, false
		}
		org = azureName(parts[1])
		parts = []string{parts[2], "_git", parts[3]}
	case host == "dev.azure.com":
		org = azureName(parts[0])
		parts = parts[1:]
	case azureLegacy.MatchString(host):
		org = strings.TrimSuffix(host, ".visualstudio.com")
		if strings.EqualFold(parts[0], "defaultcollection") {
			parts = parts[1:]
		}
	default:
		return RemoteHosting{}, false
	}
	i := slices.Index(parts, "_git")
	if org == "" || i < 0 || i > 1 || len(parts) != i+2 {
		return RemoteHosting{}, false
	}
	name := azureName(parts[i+1])
	project := name
	if i == 1 {
		project = azureName(parts[0])
	}
	if project == "" || name == "" {
		return RemoteHosting{}, false
	}
	return RemoteHosting{Provider: "azure", Host: "dev.azure.com", Owner: project, Name: name, Server: AzureDevops + "/" + encodeComponent(strings.ToLower(org))}, true
}

// RemoteWebURL returns the web page of a remote, without credentials or .git; "" for local or unsupported remotes.
func RemoteWebURL(raw string) string {
	p, ok := ParseRemoteURL(raw)
	if !ok {
		return ""
	}
	host, path := remoteParts(p)
	parts := strings.Split(path, "/")
	if len(parts) >= 4 && parts[0] == "v3" {
		if host == "ssh.dev.azure.com" {
			return AzureDevops + "/" + parts[1] + "/" + parts[2] + "/_git/" + strings.Join(parts[3:], "/")
		}
		if strings.HasSuffix(host, "vs-ssh.visualstudio.com") {
			return "https://" + parts[1] + ".visualstudio.com/" + parts[2] + "/_git/" + strings.Join(parts[3:], "/")
		}
	}
	base := p.Scheme + "://" + webHost(p, host)
	if !p.SSHLike && len(parts) == 3 && strings.EqualFold(parts[0], "scm") {
		parts = parts[1:]
	} else if !p.SSHLike || p.Port == nil || *p.Port != "7999" {
		parts = nil
	}
	if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
		return base + "/projects/" + strings.ToUpper(parts[0]) + "/repos/" + parts[1]
	}
	if path != "" {
		base += "/" + path
	}
	return base
}

// HostingOf says where a remote's pull requests live, with the servers the user signed in to; ok is false when no
// supported provider hosts it.
func HostingOf(raw string, servers KnownServers) (RemoteHosting, bool) {
	p, ok := ParseRemoteURL(raw)
	if !ok {
		return RemoteHosting{}, false
	}
	host, path := remoteParts(p)
	if gh, ok := githubRemote(p, host, path); ok {
		return RemoteHosting{Provider: "github", Host: host, Owner: gh.Owner, Name: gh.Name}, true
	}
	if az, ok := azureRemote(host, path); ok {
		return az, true
	}
	hp := webHost(p, host)
	on := func(list []HostingServer) string {
		for _, s := range list {
			u, err := url.Parse(s.URL)
			if slices.Contains(s.Hosts, host) || slices.Contains(s.Hosts, hp) || err == nil && strings.EqualFold(u.Host, hp) {
				return s.URL
			}
		}
		return ""
	}
	bb, hub, lab := on(servers.Bitbucket), on(servers.Github), on(servers.Gitlab)
	scm := remoteSCM.FindStringSubmatch(path)
	port7999 := p.Port != nil && *p.Port == "7999"
	guess := bb == "" && scm == nil && !port7999
	h := RemoteHosting{Host: host, Server: p.Scheme + "://" + hp}
	switch {
	case host == "bitbucket.org":
		h.Provider = "bitbucket-cloud"
		h.Server = ""
	case bb == "" && hub != "" || guess && strings.HasPrefix(host, "github.") && lab == "":
		h.Provider = "github"
		if hub != "" {
			h.Server = hub
		}
	case bb == "" && lab != "" || host == "gitlab.com" || guess && strings.HasPrefix(host, "gitlab."):
		h.Provider = "gitlab"
		if lab != "" && bb == "" {
			h.Server = lab
		} else if host == "gitlab.com" {
			h.Server = GitlabCom
		}
		if u, err := url.Parse(h.Server); err == nil && !p.SSHLike {
			if prefix := strings.Trim(u.EscapedPath(), "/"); prefix != "" {
				path, ok = strings.CutPrefix(path, prefix+"/")
				if !ok {
					return RemoteHosting{}, false
				}
			}
		}
		parts := strings.Split(path, "/")
		if len(parts) < 2 || len(parts) > 20 {
			return RemoteHosting{}, false
		}
		for _, part := range parts {
			if !remoteSlug(part) || part == "-" {
				return RemoteHosting{}, false
			}
		}
		h.Owner, h.Name = strings.Join(parts[:len(parts)-1], "/"), parts[len(parts)-1]
		return h, true
	default:
		h.Provider = "bitbucket-server"
		if bb != "" {
			h.Server = bb
		}
		if scm != nil {
			if !remoteContext.MatchString(scm[1]) {
				return RemoteHosting{}, false
			}
			if bb == "" && !p.SSHLike && scm[1] != "" {
				h.Server += "/" + scm[1]
			}
			path = scm[2] + "/" + scm[3]
		} else if !p.SSHLike || bb == "" && !port7999 {
			return RemoteHosting{}, false
		}
	}
	h.Owner, h.Name, _ = strings.Cut(path, "/")
	owner := h.Owner
	if h.Provider == "bitbucket-server" {
		owner = strings.TrimPrefix(owner, "~")
	}
	if !remoteSlug(owner) || !remoteSlug(h.Name) {
		return RemoteHosting{}, false
	}
	return h, true
}

// PickHostingRemote returns the remote pull requests are read from: preferred (the one gh was told to use), else
// origin, else the first remote with a supported hosting.
func PickHostingRemote(remotes []RemoteURL, servers KnownServers, preferred string) (HostingRemote, bool) {
	var best HostingRemote
	seen := map[string]bool{}
	for _, r := range remotes {
		if r.Name == "" || strings.HasPrefix(r.Name, "-") || seen[r.Name] {
			continue
		}
		h, ok := HostingOf(r.URL, servers)
		if !ok {
			continue
		}
		seen[r.Name] = true
		if best.Remote == "" || r.Name == "origin" || r.Name == preferred {
			best = HostingRemote{RemoteHosting: h, Remote: r.Name}
		}
		if r.Name == preferred {
			break
		}
	}
	return best, best.Remote != ""
}

// GithubRepoOf returns owner/name of a github.com remote (aliases such as "github.com-work" included).
func GithubRepoOf(raw string) (GithubRepo, bool) {
	p, ok := ParseRemoteURL(raw)
	if !ok {
		return GithubRepo{}, false
	}
	host, path := remoteParts(p)
	return githubRemote(p, host, path)
}

// RemoteProvider returns a short provider label for menus ("GitHub", "GitLab"…), "" for unknown hosts.
func RemoteProvider(raw string) string {
	p, ok := ParseRemoteURL(raw)
	if !ok {
		return ""
	}
	host, _ := remoteParts(p)
	switch {
	case strings.HasPrefix(host, "github."):
		return "GitHub"
	case strings.HasPrefix(host, "gitlab."):
		return "GitLab"
	case strings.HasPrefix(host, "bitbucket."):
		return "Bitbucket"
	case strings.HasSuffix(host, "dev.azure.com"), strings.HasSuffix(host, "visualstudio.com"):
		return "Azure DevOps"
	case host == "codeberg.org":
		return "Codeberg"
	}
	return ""
}
