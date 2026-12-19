package git

import (
	"reflect"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var (
	shaA = strings.Repeat("a", 40)
	shaB = strings.Repeat("b", 40)
	shaC = strings.Repeat("c", 40)
)

func intp(n int) *int       { return &n }
func strp(s string) *string { return &s }

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\ngot  %+v\nwant %+v", what, got, want)
	}
}

// ── util ────────────────────────────────────────────────────────────────────

func TestUtil(t *testing.T) {
	t.Run("unquotes C-quoted git paths (escapes + octal UTF-8 bytes)", func(t *testing.T) {
		for in, want := range map[string]string{
			"plain.txt":         "plain.txt",
			`"tab\there.txt"`:   "tab\there.txt",
			`"quote\"d\\x"`:     `quote"d\x`,
			`"t\303\251st.txt"`: "tést.txt",
		} {
			if got := UnquoteGitPath(in); got != want {
				t.Errorf("UnquoteGitPath(%s) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("reads quoted and unquoted path tokens", func(t *testing.T) {
		if v, end, ok := ReadPathToken(`"a/x y" "b/z"`, 0); !ok || v != "a/x y" || end != 7 {
			t.Errorf("quoted: %q, %d, %v", v, end, ok)
		}
		if v, end, ok := ReadPathToken("a/x b/y", 0); !ok || v != "a/x" || end != 3 {
			t.Errorf("unquoted: %q, %d, %v", v, end, ok)
		}
	})

	t.Run("detects images and binary buffers", func(t *testing.T) {
		for p, want := range map[string]bool{"assets/logo.PNG": true, "icon.svg": true, "a.avif": true, "readme.md": false, ".png": false, "png": false} {
			if got := IsImagePath(p); got != want {
				t.Errorf("IsImagePath(%q) = %v", p, got)
			}
		}
		if LooksBinary([]byte("hello"), 8000) || !LooksBinary([]byte{1, 2, 0, 3}, 8000) {
			t.Error("a NUL makes a buffer binary")
		}
		late := []byte(strings.Repeat("A", 9000))
		late[8500] = 0
		if LooksBinary(late, 8000) {
			t.Error("a NUL past the limit does not count")
		}
	})
}

// ── log ─────────────────────────────────────────────────────────────────────

func logRecord(f ...string) string { return strings.Join(f, "\x00") + "\x1e\n" }

func TestParseLog(t *testing.T) {
	t.Run("uses NUL separators and RS terminators", func(t *testing.T) {
		if LogFormat != "%H%x00%h%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%b%x1e" {
			t.Errorf("LogFormat = %q", LogFormat)
		}
	})

	t.Run("parses commits with multiline bodies, merges and root commits", func(t *testing.T) {
		out := logRecord(shaA, "aaaaaaa", shaB+" "+shaC, "Ann", "ann@x.io", "1700000000", "Cid", "cid@x.io", "1700000100", "Merge branch x", "Line one\n\nLine three\n") +
			logRecord(shaB, "bbbbbbb", shaC, "Bob", "bob@x.io", "1690000000", "Bob", "bob@x.io", "1690000000", "Fix: thing", "") +
			logRecord(shaC, "ccccccc", "", "Cid", "cid@x.io", "1680000000", "Cid", "cid@x.io", "1680000000", "Initial", "Body with\ttab\n\n")
		commits := ParseLog(out)
		if len(commits) != 3 {
			t.Fatalf("%d commits, want 3", len(commits))
		}
		same(t, "first", commits[0], shared.Commit{
			SHA: shaA, ShortSHA: "aaaaaaa", Parents: []string{shaB, shaC},
			AuthorName: "Ann", AuthorEmail: "ann@x.io", AuthorDate: 1700000000,
			CommitterName: "Cid", CommitterEmail: "cid@x.io", CommitterDate: 1700000100,
			Subject: "Merge branch x", Body: "Line one\n\nLine three",
		})
		same(t, "second body", commits[1].Body, "")
		same(t, "second parents", commits[1].Parents, []string{shaC})
		if len(commits[2].Parents) != 0 {
			t.Errorf("a root commit has parents %q", commits[2].Parents)
		}
		same(t, "third body", commits[2].Body, "Body with\ttab")
	})

	t.Run("ignores empty and malformed output", func(t *testing.T) {
		if got := ParseLog(""); len(got) != 0 {
			t.Errorf("empty: %+v", got)
		}
		if got := ParseLog("garbage\x1e\n"); len(got) != 0 {
			t.Errorf("garbage: %+v", got)
		}
	})
}

// ── numstat / name-status ──────────────────────────────────────────────────

func TestFileListings(t *testing.T) {
	numstat := "3\t1\tsrc/a.ts\x00-\t-\timg.png\x00" + "2\t0\t\x00old name.txt\x00new name.txt\x00"

	t.Run("parses -z numstat with renames and binaries", func(t *testing.T) {
		same(t, "numstat", ParseNumstatZ(numstat), []NumstatEntry{
			{Path: "src/a.ts", Additions: 3, Deletions: 1},
			{Path: "img.png", Binary: true},
			{Path: "new name.txt", OldPath: "old name.txt", Additions: 2},
		})
	})

	t.Run("parses -z name-status and merges with numstat", func(t *testing.T) {
		parsed := ParseNameStatusZ("M\x00src/a.ts\x00A\x00img.png\x00R087\x00old name.txt\x00new name.txt\x00D\x00gone.txt\x00T\x00link\x00C100\x00x\x00y\x00")
		var statuses []shared.FileStatusCode
		for _, e := range parsed {
			statuses = append(statuses, e.Status)
		}
		same(t, "statuses", statuses, []shared.FileStatusCode{shared.FileStatusModified, shared.FileStatusAdded, shared.FileStatusRenamed, shared.FileStatusDeleted, shared.FileStatusTypechange, shared.FileStatusCopied})
		files := MergeFileChanges(parsed, ParseNumstatZ(numstat+"0\t4\tgone.txt\x00"))
		if len(files) < 4 {
			t.Fatalf("%d files", len(files))
		}
		same(t, "modified", files[0], shared.FileChange{Path: "src/a.ts", Status: shared.FileStatusModified, Additions: intp(3), Deletions: intp(1)})
		same(t, "binary", files[1], shared.FileChange{Path: "img.png", Status: shared.FileStatusAdded, Additions: intp(0), Deletions: intp(0), Binary: true})
		same(t, "renamed", files[2], shared.FileChange{Path: "new name.txt", OldPath: "old name.txt", Status: shared.FileStatusRenamed, Additions: intp(2), Deletions: intp(0)})
		if f := files[3]; f.Path != "gone.txt" || f.Status != shared.FileStatusDeleted || f.Deletions == nil || *f.Deletions != 4 {
			t.Errorf("deleted: %+v", f)
		}
		if a, d := Totals(files); a != 5 || d != 5 {
			t.Errorf("totals %d, %d; want 5, 5", a, d)
		}
	})
}

// ── status v2 ──────────────────────────────────────────────────────────────

func TestParseStatusV2(t *testing.T) {
	entries := []string{
		"# branch.oid " + shaA,
		"# branch.head feature/x",
		"# branch.upstream origin/feature/x",
		"# branch.ab +2 -1",
		"1 M. N... 100644 100644 100644 h1 h2 staged.txt",
		"1 .M N... 100644 100644 100644 h1 h1 unstaged file.txt",
		"1 MM N... 100644 100644 100644 h1 h2 both.txt",
		"1 A. N... 000000 100644 100644 0000000 h2 added.txt",
		"1 .D N... 100644 100644 000000 h1 h1 removed.txt",
		"1 .A N... 000000 000000 100644 0000000 0000000 intent.txt",
		"1 .T N... 100644 100644 120000 h1 h1 link",
		"2 R. N... 100644 100644 100644 h1 h1 R100 new name.txt",
		"old name.txt",
		"2 RM N... 100644 100644 100644 h1 h1 R90 moved.txt",
		"orig.txt",
		"u UU N... 100644 100644 100644 100644 h1 h2 h3 conflict.txt",
		"u AA N... 000000 100644 100644 100644 0 h2 h3 both added.txt",
		"u DU N... 100644 000000 100644 100644 h1 0 h3 du.txt",
		"u UD N... 100644 100644 000000 100644 h1 h2 0 ud.txt",
		"u DD N... 100644 000000 000000 000000 h1 0 0 dd.txt",
		"u AU N... 000000 100644 000000 100644 0 h2 0 au.txt",
		"u UA N... 000000 000000 100644 100644 0 0 h3 ua.txt",
		"? untracked dir/new file.txt",
	}
	status := ParseStatusV2(strings.Join(entries, "\x00") + "\x00")
	fc := func(path string, st shared.FileStatusCode) shared.FileChange {
		return shared.FileChange{Path: path, Status: st}
	}

	t.Run("parses branch headers", func(t *testing.T) {
		if status.Branch == nil || *status.Branch != "feature/x" || status.Upstream == nil || *status.Upstream != "origin/feature/x" || status.Ahead != 2 || status.Behind != 1 {
			t.Errorf("got %+v", status)
		}
	})

	t.Run("splits staged and unstaged entries (a file may be in both)", func(t *testing.T) {
		renamed := func(path, old string) shared.FileChange {
			return shared.FileChange{Path: path, OldPath: old, Status: shared.FileStatusRenamed}
		}
		same(t, "staged", status.Staged, []shared.FileChange{
			fc("staged.txt", shared.FileStatusModified),
			fc("both.txt", shared.FileStatusModified),
			fc("added.txt", shared.FileStatusAdded),
			renamed("new name.txt", "old name.txt"),
			renamed("moved.txt", "orig.txt"),
		})
		same(t, "unstaged", status.Unstaged, []shared.FileChange{
			fc("unstaged file.txt", shared.FileStatusModified),
			fc("both.txt", shared.FileStatusModified),
			fc("removed.txt", shared.FileStatusDeleted),
			fc("intent.txt", shared.FileStatusAdded),
			fc("link", shared.FileStatusTypechange),
			fc("moved.txt", shared.FileStatusModified),
			fc("untracked dir/new file.txt", shared.FileStatusUntracked),
		})
	})

	t.Run("puts unmerged paths only in conflicted[] with the right kind", func(t *testing.T) {
		same(t, "conflicted", status.Conflicted, []shared.ConflictFile{
			{Path: "conflict.txt", Kind: shared.ConflictBothModified},
			{Path: "both added.txt", Kind: shared.ConflictBothAdded},
			{Path: "du.txt", Kind: shared.ConflictDeletedByUs},
			{Path: "ud.txt", Kind: shared.ConflictDeletedByThem},
			{Path: "dd.txt", Kind: shared.ConflictBothDeleted},
			{Path: "au.txt", Kind: shared.ConflictAddedByUs},
			{Path: "ua.txt", Kind: shared.ConflictAddedByThem},
		})
		for _, f := range append(append([]shared.FileChange{}, status.Staged...), status.Unstaged...) {
			if f.Path == "conflict.txt" {
				t.Error("conflict.txt is also staged or unstaged")
			}
		}
	})

	t.Run("handles detached HEAD and unborn branches", func(t *testing.T) {
		if b := ParseStatusV2("# branch.oid " + shaA + "\x00# branch.head (detached)\x00").Branch; b != nil {
			t.Errorf("detached: branch %q", *b)
		}
		unborn := ParseStatusV2("# branch.oid (initial)\x00# branch.head main\x00? a.txt\x00")
		if unborn.Branch == nil || *unborn.Branch != "main" || unborn.Upstream != nil {
			t.Errorf("unborn: %+v", unborn)
		}
		same(t, "unborn unstaged", unborn.Unstaged, []shared.FileChange{fc("a.txt", shared.FileStatusUntracked)})
	})
}

// ── refs ───────────────────────────────────────────────────────────────────

func refRecord(f ...string) string { return strings.Join(f, "\x00") + "\x1e\n" }

func TestRefsParsers(t *testing.T) {
	t.Run("builds the for-each-ref format with NUL fields and RS terminator", func(t *testing.T) {
		if n := len(strings.Split(ForEachRefFormat, "%00")); n != 11 || !strings.HasSuffix(ForEachRefFormat, "%1e") {
			t.Errorf("ForEachRefFormat = %q", ForEachRefFormat)
		}
	})

	t.Run("parses upstream tracking info", func(t *testing.T) {
		for in, want := range map[string]TrackInfo{
			"[ahead 2, behind 1]": {Ahead: 2, Behind: 1},
			"[ahead 3]":           {Ahead: 3},
			"[behind 7]":          {Behind: 7},
			"[gone]":              {Gone: true},
			"":                    {},
		} {
			if got := ParseTrack(in); got != want {
				t.Errorf("ParseTrack(%q) = %+v, want %+v", in, got, want)
			}
		}
	})

	t.Run("resolves remote names containing slashes", func(t *testing.T) {
		for _, c := range []struct {
			name    string
			remotes []string
			want    string
		}{
			{"origin/main", []string{"origin"}, "origin"},
			{"team/a/feature/x", []string{"team", "team/a"}, "team/a"},
			{"unknown/x", nil, "unknown"},
		} {
			if got := RemoteOf(c.name, c.remotes); got != c.want {
				t.Errorf("RemoteOf(%q) = %q, want %q", c.name, got, c.want)
			}
		}
	})

	t.Run("parses branches, remotes (incl. symbolic HEAD) and tags (annotated peeled)", func(t *testing.T) {
		out := refRecord("refs/heads/main", "main", shaA, "", "commit", "refs/remotes/origin/main", "[ahead 2, behind 1]", "*", "", "subj", "") +
			refRecord("refs/heads/feature/old", "feature/old", shaB, "", "commit", "refs/remotes/origin/feature/old", "[gone]", " ", "", "s", "") +
			refRecord("refs/heads/local-only", "local-only", shaC, "", "commit", "", "", " ", "", "s", "") +
			refRecord("refs/heads/tracks-local", "tracks-local", shaC, "", "commit", "refs/heads/main", "[behind 3]", " ", "", "s", "") +
			refRecord("refs/remotes/origin/HEAD", "origin", shaA, "", "commit", "", "", " ", "refs/remotes/origin/main", "s", "") +
			refRecord("refs/remotes/origin/main", "origin/main", shaA, "", "commit", "", "", " ", "", "s", "") +
			refRecord("refs/remotes/team/a/dev", "team/a/dev", shaB, "", "commit", "", "", " ", "", "s", "") +
			refRecord("refs/tags/v1.0.0", "v1.0.0", strings.Repeat("d", 40), shaB, "tag", "", "", " ", "", "Release 1.0", "Notes line 1\nNotes line 2\n") +
			refRecord("refs/tags/light", "light", shaC, "", "commit", "", "", " ", "", "commit subject", "commit body")
		refs := ParseForEachRef(out, []string{"origin", "team/a"})
		branch := shared.RefTypeBranch
		same(t, "branches", refs.Branches, []shared.Ref{
			{Name: "main", FullName: "refs/heads/main", Type: branch, SHA: shaA, IsHead: true, Upstream: "origin/main", Ahead: intp(2), Behind: intp(1)},
			{Name: "feature/old", FullName: "refs/heads/feature/old", Type: branch, SHA: shaB, Upstream: "origin/feature/old", Ahead: intp(0), Behind: intp(0), UpstreamGone: true},
			{Name: "local-only", FullName: "refs/heads/local-only", Type: branch, SHA: shaC},
			{Name: "tracks-local", FullName: "refs/heads/tracks-local", Type: branch, SHA: shaC, Upstream: "main", Ahead: intp(0), Behind: intp(3)},
		})
		remote := shared.RefTypeRemote
		same(t, "remotes", refs.Remotes, []shared.Ref{
			{Name: "origin/HEAD", FullName: "refs/remotes/origin/HEAD", Type: remote, SHA: shaA, Remote: "origin", IsSymbolic: true, Target: "origin/main"},
			{Name: "origin/main", FullName: "refs/remotes/origin/main", Type: remote, SHA: shaA, Remote: "origin"},
			{Name: "team/a/dev", FullName: "refs/remotes/team/a/dev", Type: remote, SHA: shaB, Remote: "team/a"},
		})
		same(t, "tags", refs.Tags, []shared.Ref{
			{Name: "v1.0.0", FullName: "refs/tags/v1.0.0", Type: shared.RefTypeTag, SHA: shaB, Annotated: true, TagMessage: "Release 1.0\n\nNotes line 1\nNotes line 2"},
			{Name: "light", FullName: "refs/tags/light", Type: shared.RefTypeTag, SHA: shaC},
		})
	})

	t.Run("sorts branches HEAD first then naturally by name", func(t *testing.T) {
		mk := func(name string, head bool) shared.Ref {
			return shared.Ref{Name: name, FullName: "refs/heads/" + name, Type: shared.RefTypeBranch, SHA: shaA, IsHead: head}
		}
		var names []string
		for _, b := range SortBranches([]shared.Ref{mk("b", false), mk("feature-10", false), mk("zeta", true), mk("feature-9", false), mk("A", false)}) {
			names = append(names, b.Name)
		}
		same(t, "order", names, []string{"zeta", "A", "b", "feature-9", "feature-10"})
	})

	t.Run("parses stash list", func(t *testing.T) {
		d := strings.Repeat("d", 40)
		out := strings.Join([]string{shaA, "stash@{0}", shaB + " " + shaC + " " + d, "1700000000", "WIP on main: 1234567 Something"}, "\x00") + "\n" +
			strings.Join([]string{shaB, "stash@{1}", shaC + " " + shaA, "1690000000", "On feature/x: my message"}, "\x00") + "\n" +
			strings.Join([]string{shaC, "stash@{2}", shaA + " " + shaB, "1680000000", "WIP on (no branch): abc detached"}, "\x00") + "\n"
		same(t, "stashes", ParseStashList(out), []shared.Stash{
			{Index: 0, Ref: "stash@{0}", SHA: shaA, BaseSHA: shaB, Message: "WIP on main: 1234567 Something", Branch: "main", Date: 1700000000},
			{Index: 1, Ref: "stash@{1}", SHA: shaB, BaseSHA: shaC, Message: "On feature/x: my message", Branch: "feature/x", Date: 1690000000},
			{Index: 2, Ref: "stash@{2}", SHA: shaC, BaseSHA: shaA, Message: "WIP on (no branch): abc detached", Date: 1680000000},
		})
		if b, ok := ParseStashBranch("custom message"); ok {
			t.Errorf("a custom message names branch %q", b)
		}
	})

	t.Run("parses remotes, submodule status and .gitmodules", func(t *testing.T) {
		same(t, "remotes", ParseRemotesVerbose("origin\tgit@github.com:me/repo.git (fetch)\norigin\tgit@github.com:me/repo.git (push)\nup\thttps://x/y.git (fetch)\nup\tno_push (push)\n"), []shared.RemoteInfo{
			{Name: "origin", FetchURL: "git@github.com:me/repo.git", PushURL: "git@github.com:me/repo.git"},
			{Name: "up", FetchURL: "https://x/y.git", PushURL: "no_push"},
		})
		st := ParseSubmoduleStatus(" " + shaA + " libs/one (v1.0)\n-" + shaB + " libs/two\n+" + shaC + " libs/with space (heads/main)\nU" + strings.Repeat("0", 40) + " libs/conf\n")
		same(t, "submodule status", st, []SubmoduleStatusEntry{
			{Path: "libs/one", SHA: shaA, Status: shared.SubmoduleStatusInitialized},
			{Path: "libs/two", SHA: shaB, Status: shared.SubmoduleStatusUninitialized},
			{Path: "libs/with space", SHA: shaC, Status: shared.SubmoduleStatusModified},
			{Path: "libs/conf", Status: shared.SubmoduleStatusConflict},
		})
		urls := ParseGitmodulesConfig("submodule.one.path\nlibs/one\x00submodule.one.url\nhttps://h/one.git\x00submodule.weird.name.path\nlibs/two\x00submodule.weird.name.url\n../two\x00")
		same(t, ".gitmodules", urls, []GitmodulesEntry{{Path: "libs/one", URL: "https://h/one.git"}, {Path: "libs/two", URL: "../two"}})
		if len(st) >= 2 {
			same(t, "submodules", BuildSubmodules(st[:2], urls, false), []shared.Submodule{
				{Path: "libs/one", URL: "https://h/one.git", SHA: strp(shaA), Status: shared.SubmoduleStatusInitialized},
				{Path: "libs/two", URL: "../two", SHA: strp(shaB), Status: shared.SubmoduleStatusUninitialized},
			})
		}
		if got := BuildSubmodules(nil, urls, true); len(got) != 2 {
			t.Errorf("unlisted submodules: %+v", got)
		}
	})
}

// ── blame ──────────────────────────────────────────────────────────────────

func TestParseBlamePorcelain(t *testing.T) {
	t.Run("parses headers, repeated commits and content", func(t *testing.T) {
		out := strings.Join([]string{
			shaA + " 1 1 2",
			"author Ann Author",
			"author-mail <ann@x.io>",
			"author-time 1700000000",
			"author-tz +0100",
			"committer Ann Author",
			"committer-mail <ann@x.io>",
			"committer-time 1700000000",
			"committer-tz +0100",
			"summary First commit",
			"boundary",
			"filename file.txt",
			"\tline one",
			shaA + " 2 2",
			"\tline two\r",
			shaB + " 5 3 1",
			"author Bob",
			"author-mail <bob@x.io>",
			"author-time 1710000000",
			"author-tz +0000",
			"committer Bob",
			"committer-mail <bob@x.io>",
			"committer-time 1710000000",
			"committer-tz +0000",
			"summary Second",
			"previous " + shaA + " file.txt",
			"filename file.txt",
			"\t\tindented with tab",
			shaA + " 3 4 1",
			"filename file.txt",
			"\t",
			"",
		}, "\n")
		lines := ParseBlamePorcelain(out)
		if len(lines) != 4 {
			t.Fatalf("%d lines, want 4", len(lines))
		}
		same(t, "line 1", lines[0], shared.BlameLine{LineNo: 1, Content: "line one", SHA: shaA, AuthorName: "Ann Author", AuthorEmail: "ann@x.io", AuthorDate: 1700000000, Summary: "First commit", OrigLineNo: 1})
		if l := lines[1]; l.LineNo != 2 || l.Content != "line two" || l.SHA != shaA || l.AuthorName != "Ann Author" || l.OrigLineNo != 2 {
			t.Errorf("line 2: %+v", l)
		}
		if l := lines[2]; l.LineNo != 3 || l.Content != "\tindented with tab" || l.SHA != shaB || l.AuthorEmail != "bob@x.io" || l.Summary != "Second" || l.OrigLineNo != 5 {
			t.Errorf("line 3: %+v", l)
		}
		if l := lines[3]; l.LineNo != 4 || l.Content != "" || l.SHA != shaA || l.Summary != "First commit" || l.OrigLineNo != 3 {
			t.Errorf("line 4: %+v", l)
		}
	})
}
