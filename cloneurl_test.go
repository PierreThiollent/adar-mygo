package main

import (
	"strconv"
	"strings"
	"testing"
)

// TestGitFolderNames covers .git folder names.
func TestGitFolderNames(t *testing.T) {
	t.Run("does not derive \".git\" (or a case / trailing-dot variant) from a clone URL", func(t *testing.T) {
		for _, url := range []string{"https://host/tools/.git.git", "https://host/tools/.GIT.git", "https://host/tools/.git..git", "https://host/x/.git%2Egit", "git@host:x/.git.git", "/srv/git/.git.git/"} {
			eq(t, url, repoNameFromURL(url), "")
		}
		eq(t, "git directory", repoNameFromURL("https://host/tools/repo/.git"), "repo")
		eq(t, "github", repoNameFromURL("https://host/tools/.github.git"), ".github")
	})
	t.Run("refuses \".git\"-equivalent folder names (Clone and Init dialogs)", func(t *testing.T) {
		for _, name := range []string{".git", ".GIT", ".git.", ".git ..", "GIT~1"} {
			eq(t, name, validateFolderName(name), `A folder cannot be named ".git"`)
		}
		eq(t, "github", validateFolderName(".github"), "")
		eq(t, "gitignore", validateFolderName(".gitignore"), "")
		eq(t, "suffix", isDotGitName("repo.git"), false)
	})
}

// TestRepoNameFromURL covers repoNameFromUrl.
func TestRepoNameFromURL(t *testing.T) {
	for _, tc := range []struct{ url, name string }{
		{"https://github.com/org/repo.git", "repo"},
		{"https://github.com/org/repo", "repo"},
		{"https://github.com/org/repo/", "repo"},
		{"https://github.com/org/repo.git/", "repo"},
		{"  https://gitlab.com/group/sub/my-project.git  ", "my-project"},
		{"git@github.com:org/repo.git", "repo"},
		{"git@github.com:repo.git", "repo"},
		{"github.com:org/repo", "repo"},
		{"ssh://git@host.example:2222/org/repo.git", "repo"},
		{"ssh://host/~user/repo.git", "repo"},
		{"git://host.xz/path/to/repo.git", "repo"},
		{"https://dev.azure.com/org/project/_git/repo", "repo"},
		{"https://user@bitbucket.org/team/repo.git", "repo"},
		{"https://user:token@github.com/org/private-repo.git", "private-repo"},
		{"https://host/org/repo.git?ref=main#readme", "repo"},
		{"https://host/org/my%20repo.git", "my repo"},
		{"/Users/me/src/repo.git", "repo"},
		{"/Users/me/src/repo/.git", "repo"},
		{"/Users/me/src/repo/", "repo"},
		{"file:///srv/git/project.git", "project"},
		{"C:\\code\\repo", "repo"},
		{"https://example.com", ""},
		{"", ""},
	} {
		t.Run(strconv.Quote(tc.url)+" → "+strconv.Quote(tc.name), func(t *testing.T) { eq(t, "name", repoNameFromURL(tc.url), tc.name) })
	}
}

// TestValidateCloneURL covers validateCloneUrl.
func TestValidateCloneURL(t *testing.T) {
	t.Run("accepts common URL forms", func(t *testing.T) {
		for _, url := range []string{"https://github.com/org/repo.git", "http://intranet/git/repo", "ssh://git@host:2222/org/repo.git", "git@github.com:org/repo.git", "git@gitlab.example.com:group/sub/repo", "git://host/repo.git", "file:///srv/repo.git", "/abs/path/repo", "~/code/repo", "C:\\code\\repo"} {
			eq(t, url, validateCloneURL(url), "")
		}
	})
	t.Run("rejects invalid input with a message", func(t *testing.T) {
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL(""), "required"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("   "), "required"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("https://github.com/org/my repo"), "spaces"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("ftp://host/repo"), "Unsupported protocol"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("https://github.com"), "path"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("https://github.com/"), "path"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("git@github.com:"), "path"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("just-some-words"), "HTTPS or SSH"), true)
		eq(t, "validateCloneURL", strings.Contains(validateCloneURL("ssh://git@host:org/repo"), "Invalid URL"), true)
	})
	t.Run("classifies URLs", func(t *testing.T) {
		eq(t, "cloneURLKind", string(cloneURLKind("https://h/o/r")), "https")
		eq(t, "cloneURLKind", string(cloneURLKind("git@h:o/r")), "ssh")
		eq(t, "cloneURLKind", string(cloneURLKind("ssh://h/o/r")), "ssh")
		eq(t, "cloneURLKind", string(cloneURLKind("/x/y")), "local")
		eq(t, "cloneURLKind", string(cloneURLKind("nonsense")), "")
	})
	t.Run("warns about embedded credentials and plain http", func(t *testing.T) {
		eq(t, "cloneURLWarning", strings.Contains(cloneURLWarning("https://me:ghp_x@github.com/o/r.git"), "token"), true)
		eq(t, "cloneURLWarning", strings.Contains(cloneURLWarning("http://host/o/r.git"), "HTTP"), true)
		eq(t, "cloneURLWarning", cloneURLWarning("https://me@github.com/o/r.git"), "")
		eq(t, "cloneURLWarning", cloneURLWarning("git@github.com:o/r.git"), "")
	})
}

// TestPaths covers paths.
func TestPaths(t *testing.T) {
	t.Run("joins with the parent separator style", func(t *testing.T) {
		eq(t, "joinPath", joinPath("/Users/me/Projects", "repo"), "/Users/me/Projects/repo")
		eq(t, "joinPath", joinPath("/Users/me/Projects/", "repo"), "/Users/me/Projects/repo")
		eq(t, "joinPath", joinPath("/", "repo"), "/repo")
		eq(t, "joinPath", joinPath("C:\\Users\\me", "repo"), "C:\\Users\\me\\repo")
		eq(t, "joinPath", joinPath("C:\\", "repo"), "C:\\repo")
		eq(t, "joinPath", joinPath("", "repo"), "repo")
		eq(t, "joinPath", joinPath("/a", ""), "/a")
	})
	t.Run("expands ~ and detects absolute paths", func(t *testing.T) {
		eq(t, "expandHome", expandHome("~/Projects", "/Users/me"), "/Users/me/Projects")
		eq(t, "expandHome", expandHome("~", "/Users/me"), "/Users/me")
		eq(t, "expandHome", expandHome("/x", "/Users/me"), "/x")
		eq(t, "isAbsolutePath", isAbsolutePath("/x"), true)
		eq(t, "isAbsolutePath", isAbsolutePath("~/x"), true)
		eq(t, "isAbsolutePath", isAbsolutePath("D:\\x"), true)
		eq(t, "isAbsolutePath", isAbsolutePath("x/y"), false)
	})
	t.Run("validates folder names", func(t *testing.T) {
		eq(t, "validateFolderName", validateFolderName("repo"), "")
		eq(t, "validateFolderName", validateFolderName("my repo"), "")
		eq(t, "validateFolderName", strings.Contains(validateFolderName(""), "required"), true)
		eq(t, "validateFolderName", strings.Contains(validateFolderName("a/b"), "single folder"), true)
		eq(t, "validateFolderName", strings.Contains(validateFolderName(".."), "Invalid"), true)
		eq(t, "validateFolderName", strings.Contains(validateFolderName("a:b"), "not allowed"), true)
	})
	t.Run("validates remote names", func(t *testing.T) {
		eq(t, "validateCloneRemoteName", validateCloneRemoteName("upstream", nil), "")
		eq(t, "validateCloneRemoteName", strings.Contains(validateCloneRemoteName("", nil), "required"), true)
		eq(t, "validateCloneRemoteName", strings.Contains(validateCloneRemoteName("my remote", nil), "Spaces"), true)
		eq(t, "validateCloneRemoteName", strings.Contains(validateCloneRemoteName("origin", []string{"origin"}), "already exists"), true)
		eq(t, "validateCloneRemoteName", strings.Contains(validateCloneRemoteName("-x", nil), "Invalid"), true)
	})
}

// TestURLHost covers urlHost.
func TestURLHost(t *testing.T) {
	t.Run("extracts hosts from remote URLs", func(t *testing.T) {
		eq(t, "urlHost", urlHost("https://github.com/o/r.git"), "github.com")
		eq(t, "urlHost", urlHost("https://user:tok@GitLab.example.com:8443/g/r"), "gitlab.example.com")
		eq(t, "urlHost", urlHost("ssh://git@bitbucket.org:22/t/r.git"), "bitbucket.org")
		eq(t, "urlHost", urlHost("git@ssh.dev.azure.com:v3/org/proj/repo"), "ssh.dev.azure.com")
		eq(t, "urlHost", urlHost("/srv/git/repo.git"), "")
		eq(t, "urlHost", urlHost("file:///srv/git/repo.git"), "")
	})
}

// TestNormalizePathInput covers normalizePathInput.
func TestNormalizePathInput(t *testing.T) {
	t.Run("trims and strips matching quotes", func(t *testing.T) {
		eq(t, "normalizePathInput", normalizePathInput("  /Users/me/repo  "), "/Users/me/repo")
		eq(t, "normalizePathInput", normalizePathInput("'/Users/me/My Repo'"), "/Users/me/My Repo")
		eq(t, "normalizePathInput", normalizePathInput("\"~/code/x\""), "~/code/x")
		eq(t, "normalizePathInput", normalizePathInput("\"/half"), "\"/half")
	})
	t.Run("unescapes shell escapes in POSIX paths only", func(t *testing.T) {
		eq(t, "normalizePathInput", normalizePathInput("/Users/me/My\\ Repo"), "/Users/me/My Repo")
		eq(t, "normalizePathInput", normalizePathInput("~/a\\(1\\)"), "~/a(1)")
		eq(t, "normalizePathInput", normalizePathInput("C:\\code\\repo"), "C:\\code\\repo")
	})
	t.Run("converts file:// URLs", func(t *testing.T) {
		eq(t, "normalizePathInput", normalizePathInput("file:///Users/me/My%20Repo"), "/Users/me/My Repo")
		eq(t, "normalizePathInput", normalizePathInput("file://localhost/srv/repo"), "/srv/repo")
		eq(t, "normalizePathInput", normalizePathInput("file:///C:/code/repo"), "C:/code/repo")
	})
	t.Run("keeps empty input empty", func(t *testing.T) {
		eq(t, "normalizePathInput", normalizePathInput("   "), "")
		eq(t, "normalizePathInput", normalizePathInput("\"\""), "")
	})
}
