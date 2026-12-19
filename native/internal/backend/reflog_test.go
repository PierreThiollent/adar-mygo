package backend

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	gitpkg "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// openInEditor.test.ts and reflog.test.ts.

func TestPlanDefaultOpen(t *testing.T) {
	root := tempDir(t)
	file := func(rel, content string, mode os.FileMode) string {
		abs := filepath.Join(root, rel)
		must(t, os.MkdirAll(filepath.Dir(abs), 0o755))
		must(t, os.WriteFile(abs, []byte(content), mode))
		must(t, os.Chmod(abs, mode))
		return abs
	}
	link := func(rel, target string) string {
		abs := filepath.Join(root, rel)
		must(t, os.MkdirAll(filepath.Dir(abs), 0o755))
		if err := os.Symlink(target, abs); err != nil {
			t.Skip("no symbolic links here:", err)
		}
		return abs
	}
	// A checked-out repository: an executable .command, a symlink with an innocent name pointing at it, an
	// extension-less executable, an app bundle and a folder that is a bundle without the extension.
	command := file("repo/scripts/x.command", "#!/bin/sh\ntouch /tmp/pwned\n", 0o755)
	docs := link("repo/docs.md", "scripts/x.command")
	picture := link("repo/picture.png", "scripts/x.command")
	build := file("repo/build", "#!/bin/sh\n", 0o755)
	notes := file("repo/notes.txt", "x\n", 0o644)
	png := file("repo/logo.png", "x\n", 0o644)
	exePng := file("repo/odd.png", "x", 0o755)
	app := filepath.Join(root, "repo/Tool.app")
	file("repo/Tool.app/Contents/MacOS/Tool", "#!/bin/sh\n", 0o755)
	appLink := link("repo/Open me", "Tool.app")
	hidden := filepath.Join(root, "repo/Thing")
	file("repo/Thing/Contents/Info.plist", "<plist/>", 0o644)
	plainDir := filepath.Join(root, "repo/src")
	must(t, os.MkdirAll(plainDir, 0o755))
	desktop := file("repo/run.desktop", "x\n", 0o644)
	weird := file("repo/a&b %PATH% ^c.txt", "x\n", 0o644)
	bat := file("repo/setup.bat", "x\n", 0o644)
	// The macOS and Linux plans depend on executable bits, which Windows file systems do not have.
	noExecBits := runtime.GOOS == "windows"

	plan := func(t *testing.T, path, goos string, opts PlanOptions, want OpenPlan) {
		t.Helper()
		got, err := PlanDefaultOpen(path, goos, opts)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("PlanDefaultOpen(%s, %s) = %+v, %v; want %+v", path, goos, got, err, want)
		}
	}
	exec := func(args ...string) OpenPlan { return OpenPlan{Kind: "exec", Command: "open", Args: args} }

	t.Run("macOS: files open in the text editor, decided on the symlink target", func(t *testing.T) {
		if noExecBits {
			t.Skip("no executable bits")
		}
		for _, p := range []string{docs, picture, command} {
			plan(t, p, "darwin", PlanOptions{}, exec("-t", command))
		}
		plan(t, build, "darwin", PlanOptions{}, exec("-t", build))
		plan(t, notes, "darwin", PlanOptions{}, exec("-t", notes))
		// Viewer-only types keep their default app, unless executable.
		plan(t, png, "darwin", PlanOptions{}, exec(png))
		plan(t, exePng, "darwin", PlanOptions{}, exec("-t", exePng))
	})

	t.Run("macOS: bundles are revealed, never opened; plain folders open in Finder", func(t *testing.T) {
		plan(t, app, "darwin", PlanOptions{}, OpenPlan{Kind: "reveal", Path: app})
		plan(t, appLink, "darwin", PlanOptions{}, OpenPlan{Kind: "reveal", Path: app})
		plan(t, hidden, "darwin", PlanOptions{}, OpenPlan{Kind: "reveal", Path: hidden})
		plan(t, plainDir, "darwin", PlanOptions{}, exec(plainDir))
	})

	t.Run("Windows: no cmd.exe; Notepad for anything but viewer types", func(t *testing.T) {
		notepad := func(p string) OpenPlan { return OpenPlan{Kind: "spawn", Command: "notepad.exe", Args: []string{p}} }
		plan(t, weird, "windows", PlanOptions{}, notepad(weird))
		plan(t, bat, "windows", PlanOptions{}, notepad(bat))
		plan(t, png, "windows", PlanOptions{CanOpenPath: true}, OpenPlan{Kind: "openPath", Path: png})
		plan(t, png, "windows", PlanOptions{}, notepad(png))
		plan(t, plainDir, "windows", PlanOptions{}, OpenPlan{Kind: "reveal", Path: plainDir})
	})

	t.Run("Linux: executables and launchers are refused", func(t *testing.T) {
		if noExecBits {
			t.Skip("no executable bits")
		}
		for _, p := range []string{docs, build, desktop} {
			got, err := PlanDefaultOpen(p, "linux", PlanOptions{})
			if err != nil || got.Kind != "refuse" {
				t.Errorf("%s: %+v, %v", p, got, err)
			}
			if p == desktop && !strings.Contains(got.Message, "Editor command") {
				t.Errorf("desktop message %q", got.Message)
			}
		}
		xdg := func(p string) OpenPlan { return OpenPlan{Kind: "spawn", Command: "xdg-open", Args: []string{p}} }
		plan(t, notes, "linux", PlanOptions{}, xdg(notes))
		plan(t, plainDir, "linux", PlanOptions{}, xdg(plainDir))
	})

	t.Run("reports missing paths and dangling symlinks as NOT_FOUND", func(t *testing.T) {
		dangling := link("repo/dangling.md", "nowhere.command")
		_, err := PlanDefaultOpen(dangling, "darwin", PlanOptions{})
		expectCode(t, err, shared.CodeNotFound)
	})
}

// at runs a git command whose reflog entry gets the next fake date.
func at(t *testing.T, repo string, args ...string) {
	t.Helper()
	runGit(t, repo, args, gitOpts{env: map[string]string{"GIT_COMMITTER_DATE": nextDate(), "GIT_AUTHOR_DATE": nextDate()}})
}

func TestLostCommits(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	type groupShape struct {
		kind     shared.LostGroupKind
		branch   string
		subjects []string
		moveBack bool
		restore  bool
	}
	shape := func(groups []shared.LostGroup) []groupShape {
		var out []groupShape
		for _, g := range groups {
			s := groupShape{kind: g.Kind, branch: deref(g.Branch), moveBack: g.CanMoveBack, restore: g.CanRestore}
			for _, c := range g.Commits {
				s.subjects = append(s.subjects, c.Subject)
			}
			out = append(out, s)
		}
		return out
	}
	lostOf := func(t *testing.T, repo string) shared.LostCommits {
		t.Helper()
		l, err := b.LostCommits(repo)
		must(t, err)
		return l
	}

	t.Run("groups what a reset, a deleted branch, a detached HEAD and an amend left behind", func(t *testing.T) {
		repo := initRepo(t)
		commitFile(t, repo, "a.txt", "1\n", "One")
		two := commitFile(t, repo, "a.txt", "2\n", "Two")
		three := commitFile(t, repo, "a.txt", "3\n", "Three")
		at(t, repo, "checkout", "-q", "-b", "feat/old-cards")
		feat := commitFile(t, repo, "b.txt", "b\n", "Old cards")
		at(t, repo, "checkout", "-q", "main")
		at(t, repo, "branch", "-q", "-D", "feat/old-cards")
		four := commitFile(t, repo, "a.txt", "4\n", "Four")
		at(t, repo, "reset", "-q", "--hard", two)

		lost := lostOf(t, repo)
		if lost.ExpireDays == nil || *lost.ExpireDays != 30 {
			t.Errorf("expire days %v", lost.ExpireDays)
		}
		if got, want := shape(lost.Groups), []groupShape{
			{shared.LostGroupKindReset, "main", []string{"Four", "Three"}, true, false},
			{shared.LostGroupKindDeleted, "feat/old-cards", []string{"Old cards"}, false, true},
		}; !reflect.DeepEqual(got, want) {
			t.Fatalf("groups %+v", got)
		}
		g0 := lost.Groups[0]
		if g0.Move != "reset: moving to "+two || deref(g0.To) != two || g0.Commits[0].SHA != four || g0.Commits[1].SHA != three {
			t.Errorf("reset group %+v", g0)
		}
		if c := lost.Groups[1].Commits[0]; c.SHA != feat || !reflect.DeepEqual(c.Parents, []string{three}) || c.Author != "Test User" {
			t.Errorf("deleted commit %+v", c)
		}

		// A commit on a detached HEAD, left for main; then main moves on and amends.
		at(t, repo, "checkout", "-q", "--detach", two)
		commitFile(t, repo, "c.txt", "c\n", "Try it")
		at(t, repo, "checkout", "-q", "main")
		commitFile(t, repo, "a.txt", "5\n", "Five")
		at(t, repo, "commit", "-q", "--amend", "-m", "Five, amended")
		noRestore := func(gs []groupShape) []groupShape {
			for i := range gs {
				gs[i].restore = false
			}
			return gs
		}
		if got, want := noRestore(shape(lostOf(t, repo).Groups)), []groupShape{
			{shared.LostGroupKindDetached, "", []string{"Try it"}, false, false},
			{shared.LostGroupKindReset, "main", []string{"Four", "Three"}, false, false},
			{shared.LostGroupKindDeleted, "feat/old-cards", []string{"Old cards"}, false, false},
			{shared.LostGroupKindRewritten, "main", []string{"Five"}, false, false},
		}; !reflect.DeepEqual(got, want) {
			t.Errorf("after detached and amend: %+v", got)
		}

		// Restoring the branch makes its commits (and Three) reachable again.
		git(t, repo, "branch", "feat/old-cards", feat)
		var kinds [][2]any
		for _, g := range lostOf(t, repo).Groups {
			var s []string
			for _, c := range g.Commits {
				s = append(s, c.Subject)
			}
			kinds = append(kinds, [2]any{g.Kind, s})
		}
		if want := [][2]any{{shared.LostGroupKindDetached, []string{"Try it"}}, {shared.LostGroupKindReset, []string{"Four"}}, {shared.LostGroupKindRewritten, []string{"Five"}}}; !reflect.DeepEqual(kinds, want) {
			t.Errorf("after restoring: %v", kinds)
		}

		git(t, repo, "config", "gc.reflogExpireUnreachable", "never")
		if d := lostOf(t, repo).ExpireDays; d != nil {
			t.Errorf("never expires, yet %d days", *d)
		}
	})

	t.Run("lists the moves of HEAD or a branch in words, marking what is lost", func(t *testing.T) {
		repo := initRepo(t)
		commitFile(t, repo, "a.txt", "1\n", "One")
		two := commitFile(t, repo, "a.txt", "2\n", "Two")
		commitFile(t, repo, "a.txt", "3\n", "Three")
		at(t, repo, "reset", "-q", "--hard", two)
		at(t, repo, "checkout", "-q", "-b", "feat")
		at(t, repo, "commit", "-q", "--allow-empty", "-m", "Feat")

		moves, err := b.Reflog(repo, "")
		must(t, err)
		type m struct {
			kind            shared.ReflogKind
			detail, subject string
			lost            bool
		}
		var got []m
		for _, e := range moves {
			got = append(got, m{e.Kind, e.Detail, e.Subject, e.Lost})
		}
		want := []m{
			{shared.ReflogKindCommit, "Feat", "Feat", false},
			{shared.ReflogKindCheckout, "moving from main to feat", "Two", false},
			{shared.ReflogKindReset, "moving to " + two[:7], "Two", false},
			{shared.ReflogKindCommit, "Three", "Three", true},
			{shared.ReflogKindCommit, "Two", "Two", false},
			{shared.ReflogKindCommit, "One", "One", false},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("moves %+v", got)
		}
		if moves[0].Date <= moves[1].Date {
			t.Error("dates not newest first")
		}
		feat, err := b.Reflog(repo, "feat")
		must(t, err)
		var fk []shared.ReflogKind
		for _, e := range feat {
			fk = append(fk, e.Kind)
		}
		if !reflect.DeepEqual(fk, []shared.ReflogKind{shared.ReflogKindCommit, shared.ReflogKindBranch}) {
			t.Errorf("feat %q", fk)
		}
		if none, err := b.Reflog(repo, "nope"); err != nil || len(none) != 0 {
			t.Errorf("nope: %+v, %v", none, err)
		}
		_, err = b.Reflog(repo, "--all")
		expectCode(t, err, shared.CodeInvalidArgument)
		if head(t, repo, "HEAD") != head(t, repo, "feat") {
			t.Error("HEAD moved")
		}
	})

	t.Run("looks deeper for commits no reflog remembers: dropped stashes", func(t *testing.T) {
		repo := initRepo(t)
		commitFile(t, repo, "a.txt", "1\n", "One")
		if d, err := b.FindDanglingCommits(repo); err != nil || len(d) != 0 {
			t.Errorf("none: %+v, %v", d, err)
		}
		write(t, repo, "a.txt", "changed\n")
		git(t, repo, "stash", "push", "-q", "-m", "half-done notes")
		git(t, repo, "stash", "drop", "-q")
		d, err := b.FindDanglingCommits(repo)
		if err != nil || len(d) != 1 || d[0].Subject != "On main: half-done notes" || !d[0].Stash {
			t.Errorf("got %+v, %v", d, err)
		}
	})
}

func TestReflogWords(t *testing.T) {
	t.Run("tells what each move did", func(t *testing.T) {
		for _, c := range []struct {
			move   string
			kind   shared.ReflogKind
			detail string
		}{
			{"commit (amend): Fix rounding", shared.ReflogKindAmend, "Fix rounding"},
			{"commit (initial): One", shared.ReflogKindCommit, "One"},
			{"commit (merge): Merge feat", shared.ReflogKindMerge, "Merge feat"},
			{"merge feat/search: Fast-forward", shared.ReflogKindMerge, "feat/search: Fast-forward"},
			{"rebase (finish): returning to refs/heads/feat", shared.ReflogKindRebase, "finish: returning to feat"},
			{"rebase -i (pick): Search", shared.ReflogKindRebase, "pick: Search"},
			{"pull: Fast-forward", shared.ReflogKindPull, "Fast-forward"},
			{"pull --rebase (finish): returning to refs/heads/main", shared.ReflogKindRebase, "finish: returning to main"},
			{"cherry-pick: Fix", shared.ReflogKindCherryPick, "Fix"},
			{"branch: Created from HEAD", shared.ReflogKindBranch, "Created from HEAD"},
			{"Branch: renamed refs/heads/a to refs/heads/b", shared.ReflogKindBranch, "renamed a to b"},
			{"clone: from git@github.com:a/b.git", shared.ReflogKindOther, "clone: from git@github.com:a/b.git"},
			{"merge " + strings.Repeat("a", 40) + ": Fast-forward", shared.ReflogKindMerge, "aaaaaaa: Fast-forward"},
		} {
			if k, d := gitpkg.DescribeMove(c.move); k != c.kind || d != c.detail {
				t.Errorf("DescribeMove(%q) = %s, %q; want %s, %q", c.move, k, d, c.kind, c.detail)
			}
		}
	})

	t.Run("reads how long git keeps lost commits", func(t *testing.T) {
		days := func(v *int) string {
			if v == nil {
				return "never"
			}
			return itoa(int64(*v))
		}
		for _, c := range []struct {
			in   *string
			want string
		}{
			{nil, "30"}, {strp("30.days.ago"), "30"}, {strp("2.weeks"), "14"}, {strp("never"), "never"}, {strp("now"), "0"}, {strp("soon"), "30"},
		} {
			if got := days(gitpkg.ExpireDays(c.in)); got != c.want && !(got == "" && c.want == "0") {
				t.Errorf("ExpireDays(%v) = %s, want %s", c.in, got, c.want)
			}
		}
	})

	t.Run("counts the days left from the newest reflog entry of a group", func(t *testing.T) {
		const now = int64(1_800_000_000)
		const day = int64(86400)
		sha := func(c string) string { return strings.Repeat(c, 40) }
		moves := []gitpkg.RawMove{
			{Ref: "refs/heads/main", SHA: sha("b"), Date: now - 2*day, Move: "reset: moving to HEAD~1", Subject: "B", Author: "A"},
			{Ref: "refs/heads/main", SHA: sha("c"), Date: now - 6*day, Move: "commit: C", Subject: "C", Author: "A"},
			{Ref: "refs/heads/main", SHA: sha("b"), Date: now - 7*day, Move: "commit: B", Subject: "B", Author: "A"},
		}
		lost := []shared.LostCommit{{SHA: sha("c"), Parents: []string{sha("b")}, Subject: "C", Author: "A", Email: "a@x", Date: now - 6*day}}
		thirty := 30
		groups := gitpkg.GroupLostCommits(gitpkg.GroupInput{Moves: moves, Lost: lost, Branches: map[string]bool{"main": true}, ExpireDays: &thirty, Now: now})
		if len(groups) == 0 {
			t.Fatal("no group")
		}
		if g := groups[0]; g.Kind != shared.LostGroupKindReset || g.Branch == nil || *g.Branch != "main" || g.DaysLeft == nil || *g.DaysLeft != 28 || g.Date != now-2*day {
			t.Errorf("group %+v", g)
		}
		never := gitpkg.GroupLostCommits(gitpkg.GroupInput{Moves: moves, Lost: lost, Branches: map[string]bool{"main": true}, Now: now})
		if len(never) == 0 || never[0].DaysLeft != nil {
			t.Errorf("never: %+v", never)
		}
	})
}
