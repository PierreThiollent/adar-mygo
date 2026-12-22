package shared

import (
	"strings"
	"testing"
)

func TestRemoteWebURL(t *testing.T) {
	// "" stands for the TS null: no web page.
	for _, c := range []struct{ in, want string }{
		// GitHub
		{"git@github.com:org/repo.git", "https://github.com/org/repo"},
		{"git@github.com:org/repo", "https://github.com/org/repo"},
		{"https://github.com/org/repo.git", "https://github.com/org/repo"},
		{"https://github.com/org/repo", "https://github.com/org/repo"},
		{"https://github.com/org/repo/", "https://github.com/org/repo"},
		{"https://user:ghp_secret@github.com/org/repo.git", "https://github.com/org/repo"},
		{"ssh://git@github.com/org/repo.git", "https://github.com/org/repo"},
		{"ssh://git@github.com:22/org/repo.git", "https://github.com/org/repo"},
		{"ssh://git@github.com:org/repo.git", "https://github.com/org/repo"},
		{"git://github.com/org/repo.git", "https://github.com/org/repo"},
		{"git+ssh://git@github.com/org/repo.git", "https://github.com/org/repo"},
		{"  git@github.com:org/repo.git\n", "https://github.com/org/repo"},
		// ssh config host aliases
		{"git@github.com-work:org/repo.git", "https://github.com/org/repo"},
		{"git@gitlab.com_personal:group/repo.git", "https://gitlab.com/group/repo"},
		// GitLab with subgroups and self-hosted ssh port
		{"git@gitlab.com:group/sub/repo.git", "https://gitlab.com/group/sub/repo"},
		{"ssh://git@gitlab.example.com:2222/group/sub/repo.git", "https://gitlab.example.com/group/sub/repo"},
		{"https://gitlab.example.com:8443/group/repo.git", "https://gitlab.example.com:8443/group/repo"},
		{"http://git.intranet.local/team/repo.git", "http://git.intranet.local/team/repo"},
		// Bitbucket Cloud
		{"git@bitbucket.org:team/repo.git", "https://bitbucket.org/team/repo"},
		{"https://someone@bitbucket.org/team/repo.git", "https://bitbucket.org/team/repo"},
		// Bitbucket Server / Data Center
		{"https://bitbucket.corp.com/scm/proj/repo.git", "https://bitbucket.corp.com/projects/PROJ/repos/repo"},
		{"ssh://git@bitbucket.corp.com:7999/proj/repo.git", "https://bitbucket.corp.com/projects/PROJ/repos/repo"},
		// Azure DevOps
		{"git@ssh.dev.azure.com:v3/myorg/My%20Project/my-repo", "https://dev.azure.com/myorg/My%20Project/_git/my-repo"},
		{"https://myorg@dev.azure.com/myorg/project/_git/repo", "https://dev.azure.com/myorg/project/_git/repo"},
		{"myorg@vs-ssh.visualstudio.com:v3/myorg/project/repo", "https://myorg.visualstudio.com/project/_git/repo"},
		{"https://myorg.visualstudio.com/project/_git/repo", "https://myorg.visualstudio.com/project/_git/repo"},
		// Generic scp-like / self-hosted
		{"deploy@git.example.org:srv/repos/tool.git", "https://git.example.org/srv/repos/tool"},
		{"git.example.org:tool.git", "https://git.example.org/tool"},
		{"git@host.example.com:/abs/path/repo.git", "https://host.example.com/abs/path/repo"},
		{"ssh://admin@[::1]:2222/repo.git", "https://[::1]/repo"},
		{"ssh://user@review.example.com:29418/project", "https://review.example.com/project"},
		// Local / unsupported
		{"/Users/me/repos/project.git", ""},
		{"../sibling", ""},
		{"./repo", ""},
		{"file:///Users/me/repo.git", ""},
		{"C:\\repos\\project", ""},
		{"C:/repos/project", ""},
		{"", ""},
		{"   ", ""},
		{"just-a-name", ""},
	} {
		t.Run(c.in+" → "+c.want, func(t *testing.T) {
			if got := RemoteWebURL(c.in); got != c.want {
				t.Errorf("RemoteWebURL(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}

	t.Run("only strips a trailing .git suffix", func(t *testing.T) {
		for in, want := range map[string]string{
			"git@github.com:org/repo.github.io.git": "https://github.com/org/repo.github.io",
			"git@github.com:org/.github.git":        "https://github.com/org/.github",
		} {
			if got := RemoteWebURL(in); got != want {
				t.Errorf("RemoteWebURL(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("never leaks credentials", func(t *testing.T) {
		out := RemoteWebURL("https://x-access-token:abc123@github.com/org/repo.git")
		if out != "https://github.com/org/repo" || strings.Contains(out, "abc123") {
			t.Errorf("got %q, want https://github.com/org/repo", out)
		}
	})
}

func TestParseRemoteURL(t *testing.T) {
	t.Run("marks ssh transports", func(t *testing.T) {
		if p, ok := ParseRemoteURL("git@github.com:a/b.git"); !ok || !p.SSHLike {
			t.Errorf("scp-like: %+v, %v; want SSHLike", p, ok)
		}
		if p, ok := ParseRemoteURL("https://github.com/a/b.git"); !ok || p.SSHLike {
			t.Errorf("https: %+v, %v; want not SSHLike", p, ok)
		}
	})
	t.Run("extracts ports", func(t *testing.T) {
		if p, ok := ParseRemoteURL("ssh://git@host:2222/a/b"); !ok || p.Port == nil || *p.Port != "2222" {
			t.Errorf("ssh with port: %+v, %v; want port 2222", p, ok)
		}
		if p, ok := ParseRemoteURL("https://host/a/b"); !ok || p.Port != nil {
			t.Errorf("https without port: %+v, %v; want no port", p, ok)
		}
	})
}

func TestRemoteProvider(t *testing.T) {
	t.Run("recognises hosted providers", func(t *testing.T) {
		for in, want := range map[string]string{
			"git@github.com:a/b.git":         "GitHub",
			"https://gitlab.com/a/b.git":     "GitLab",
			"git@bitbucket.org:a/b.git":      "Bitbucket",
			"git@ssh.dev.azure.com:v3/o/p/r": "Azure DevOps",
			"git@git.example.com:a/b.git":    "",
			"/local/path":                    "",
		} {
			if got := RemoteProvider(in); got != want {
				t.Errorf("RemoteProvider(%q) = %q, want %q", in, got, want)
			}
		}
	})
}

func TestHostingOfAzure(t *testing.T) {
	t.Run("finds the organization, project and repository of every kind of Azure DevOps remote", func(t *testing.T) {
		for _, c := range []struct {
			in   string
			want RemoteHosting
		}{
			{"https://dev.azure.com/contoso/Web/_git/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "Web", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			{"https://Contoso@dev.azure.com/Contoso/Web/_git/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "Web", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			{"https://dev.azure.com/contoso/My%20Project/_git/My%20Repo", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "My Project", Name: "My Repo", Server: "https://dev.azure.com/contoso"}},
			{"git@ssh.dev.azure.com:v3/contoso/Web/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "Web", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			{"git@ssh.dev.azure.com:v3/contoso/My%20Project/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "My Project", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			{"https://contoso.visualstudio.com/Web/_git/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "Web", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			{"https://contoso.visualstudio.com/DefaultCollection/Web/_git/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "Web", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			{"contoso@vs-ssh.visualstudio.com:v3/contoso/Web/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "Web", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
			// A repository with its project's name leaves the project out.
			{"https://dev.azure.com/contoso/_git/widgets", RemoteHosting{Provider: HostingProviderAzure, Host: "dev.azure.com", Owner: "widgets", Name: "widgets", Server: "https://dev.azure.com/contoso"}},
		} {
			if got, ok := HostingOf(c.in, KnownServers{}); !ok || got != c.want {
				t.Errorf("HostingOf(%q) = %+v, %v; want %+v", c.in, got, ok, c.want)
			}
		}
	})

	t.Run("refuses what is not a repository", func(t *testing.T) {
		for _, in := range []string{
			"https://dev.azure.com/contoso/Web",
			"https://dev.azure.com/contoso/Web/_git",
			"https://dev.azure.com/contoso/Web/_git/a/b",
			"git@ssh.dev.azure.com:v2/contoso/Web/widgets",
			"https://dev.azure.com/contoso/..%2F/_git/widgets",
			"https://dev.azure.com/contoso/Web/_git/%E0%A4%A",
		} {
			if got, ok := HostingOf(in, KnownServers{}); ok {
				t.Errorf("HostingOf(%q) = %+v, want refused", in, got)
			}
		}
	})
}

func TestHostingOfGithubEnterprise(t *testing.T) {
	t.Run("finds a known server, and guesses hosts named github.*", func(t *testing.T) {
		servers := KnownServers{Github: []HostingServer{{URL: "https://code.example.com", Hosts: []string{"code.example.com", "ssh.code.example.com"}}}}
		for _, c := range []struct {
			in      string
			servers KnownServers
			want    RemoteHosting
		}{
			{"git@ssh.code.example.com:acme/widgets.git", servers, RemoteHosting{Provider: HostingProviderGithub, Host: "ssh.code.example.com", Owner: "acme", Name: "widgets", Server: "https://code.example.com"}},
			{"https://github.example.com/acme/widgets.git", KnownServers{}, RemoteHosting{Provider: HostingProviderGithub, Host: "github.example.com", Owner: "acme", Name: "widgets", Server: "https://github.example.com"}},
			// github.com itself has no server.
			{"git@github.com:acme/widgets.git", KnownServers{}, RemoteHosting{Provider: HostingProviderGithub, Host: "github.com", Owner: "acme", Name: "widgets"}},
		} {
			if got, ok := HostingOf(c.in, c.servers); !ok || got != c.want {
				t.Errorf("HostingOf(%q) = %+v, %v; want %+v", c.in, got, ok, c.want)
			}
		}
		if got, ok := HostingOf("git@github.example.com:acme/team/widgets.git", KnownServers{}); ok {
			t.Errorf("a nested path on github.*: %+v, want refused", got)
		}
	})
}
