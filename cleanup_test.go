package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// cleanupFixture provides the local and remote comparison refs.
func cleanupFixture() shared.BranchCleanupInfo {
	return shared.BranchCleanupInfo{Base: "main", BaseRefs: []string{"refs/heads/main", "refs/remotes/origin/main"}, RemoteName: new("origin")}
}

// cleanupLocal makes a branch tracking its namesake.
func cleanupLocal(name string, merged bool) shared.LocalCleanupBranch {
	return shared.LocalCleanupBranch{CleanupBranch: shared.CleanupBranch{Name: name, SHA: strings.Repeat("a", 40), Merged: merged, Subject: "Work on " + name, Date: 1_700_000_000}, Upstream: new("origin/" + name)}
}

// cleanupRemote builds a remote candidate.
func cleanupRemote(name, c string, merged bool) shared.CleanupBranch {
	return shared.CleanupBranch{Name: name, SHA: strings.Repeat(c, 40), Merged: merged, Subject: "x", Date: 1}
}

// cleanupPulls describes the hosting repository.
func cleanupPulls(pulls ...shared.PullRequest) *shared.RepoPullRequests {
	return &shared.RepoPullRequests{Remote: "origin", DefaultBranch: "main", Pulls: pulls}
}

// checkKept considers nil and empty rule lists equivalent.
func checkKept(t *testing.T, got, want keptSummary) {
	t.Helper()
	if got.base != want.base || !slices.Equal(got.everywhere, want.everywhere) || !slices.Equal(got.mine, want.mine) || !slices.Equal(got.protected, want.protected) {
		t.Errorf("kept = %+v, want %+v", got, want)
	}
}

// TestBranchCleanup covers branch cleanup.
func TestBranchCleanup(t *testing.T) {
	t.Run("groups merged, squash-merged and gone branches, and ticks only what loses nothing", func(t *testing.T) {
		info := cleanupFixture()
		fix := cleanupLocal("fix/rounding", true)
		fix.Date += 100
		cards := cleanupLocal("feat/cards", false)
		cards.SHA = strings.Repeat("c", 40)
		cards.UpstreamGone = true
		cards.Unique = 2
		search := cleanupLocal("feat/search", true)
		search.IsHead = true
		search.Date += 200
		gone := cleanupLocal("try/one-page", false)
		gone.UpstreamGone = true
		gone.Unique = 1
		wip := cleanupLocal("wip", false)
		wip.Upstream = nil
		review := cleanupLocal("review", true)
		review.Worktree = new("/p/widgets-review")
		ahead := cleanupLocal("ahead", false)
		ahead.SHA = strings.Repeat("e", 40)
		info.Local = []shared.LocalCleanupBranch{cleanupLocal("main", true), cleanupLocal("develop", true), fix, cards, search, cleanupLocal("release/1.0", true), gone, wip, review, ahead}
		info.Remote = []shared.CleanupBranch{cleanupRemote("main", "m", true), cleanupRemote("fix/rounding", "a", true), cleanupRemote("ahead", "a", true), cleanupRemote("release/1.0", "a", true), cleanupRemote("open", "o", false)}
		plan := cleanupPlan(info, cleanupPulls(shared.PullRequest{Provider: "github", Number: 41, State: "merged", HeadRef: "feat/cards", HeadSha: cards.SHA}, shared.PullRequest{Provider: "github", Number: 9, State: "merged", HeadRef: "try/one-page", HeadSha: strings.Repeat("9", 40)}), keepRules{})
		// localRow captures the visible columns of a merged branch.
		type localRow struct {
			name, reason string
			ticked, head bool
		}
		var rows []localRow
		for _, i := range plan.inBase {
			rows = append(rows, localRow{i.name, string(i.reason.kind), i.ticked, i.isHead})
			if i.name == "feat/cards" {
				checkModel(t, i.reason, cleanupReason{kind: "pull", ref: "#41"})
			}
			if i.name == "review" {
				t.Error("offered a branch checked out elsewhere")
			}
		}
		checkModel(t, rows, []localRow{{"feat/search", "merged", true, true}, {"fix/rounding", "merged", true, false}, {"feat/cards", "pull", true, false}, {"release/1.0", "merged", false, false}})
		if len(plan.gone) != 1 {
			t.Errorf("gone = %+v", plan.gone)
		} else {
			g := plan.gone[0]
			checkModel(t, g.name, "try/one-page")
			checkModel(t, g.loses, 1)
			checkModel(t, g.ticked, false)
		}
		var labels []string
		var ticks []bool
		for _, i := range plan.remote {
			labels = append(labels, i.label)
			ticks = append(ticks, i.ticked)
		}
		checkModel(t, labels, []string{"origin/fix/rounding", "origin/release/1.0"})
		checkModel(t, ticks, []bool{true, false})
		checkKept(t, plan.kept, keptSummary{base: "main", everywhere: []string{"develop"}})
		checkModel(t, plan.inWorktrees, []string{"review"})
		checkModel(t, slices.Sorted(maps.Keys(defaultSelection(plan))), []string{"local:feat/cards", "local:feat/search", "local:fix/rounding"})
	})
	t.Run("lists environment branches without ticking them, and leaves out what the repository and its service keep", func(t *testing.T) {
		data := cleanupFixture()
		for _, name := range []string{"pre", "qa", "int", "env/eu", "prod", "fix/rounding"} {
			data.Local = append(data.Local, cleanupLocal(name, true))
		}
		for _, name := range []string{"pre", "int", "env/us", "release/4.2", "fix/rounding"} {
			data.Remote = append(data.Remote, cleanupRemote(name, "a", true))
		}
		before := cleanupPlan(data, nil, keepRules{})
		// envRow records selection and environment detection together.
		type envRow struct {
			name                string
			ticked, environment bool
		}
		var rows []envRow
		for _, i := range before.inBase {
			rows = append(rows, envRow{i.name, i.ticked, i.environment})
		}
		checkModel(t, rows, []envRow{{"env/eu", true, false}, {"fix/rounding", true, false}, {"int", false, true}, {"pre", false, true}, {"prod", false, true}, {"qa", false, true}})
		idx := slices.IndexFunc(before.remote, func(i cleanupItem) bool { return i.name == "pre" })
		if idx < 0 || before.remote[idx].ticked {
			t.Error("expected unticked remote pre")
		}
		rules := keepRules{mine: []string{"pre", "int", "env/*", "prod"}, protected: []string{"prod", "release/*"}}
		plan := cleanupPlan(data, nil, rules)
		var names, labels []string
		for _, i := range plan.inBase {
			names = append(names, i.name)
		}
		for _, i := range plan.remote {
			labels = append(labels, i.label)
		}
		checkModel(t, names, []string{"fix/rounding", "qa"})
		checkModel(t, labels, []string{"origin/fix/rounding"})
		checkKept(t, plan.kept, keptSummary{base: "main", protected: rules.protected, mine: []string{"pre", "int", "env/*"}})
		checkKept(t, cleanupPlan(data, nil, keepRules{mine: []string{"main"}, protected: []string{"main"}}).kept, keptSummary{base: "main"})
	})
	t.Run("matches kept names and patterns, and says why a branch is kept", func(t *testing.T) {
		for _, tc := range []struct {
			pattern, name string
			want          bool
		}{
			{"pre", "pre", true},
			{"pre", "pre/x", false},
			{"env/*", "env/eu", true},
			{"env/*", "env/eu/west", true},
			{"env/*", "envy", false},
			{"*-stable", "4.2-stable", true},
			{"v1.*", "v1x2", false},
			{"(a)+*", "(a)+b", true},
		} {
			if got := keepMatches(tc.pattern, tc.name); got != tc.want {
				t.Errorf("keepMatches(%q,%q) = %v", tc.pattern, tc.name, got)
			}
		}
		checkModel(t, keptMatches("env/*", []string{"env/eu", "main", "env/us"}, "origin", []string{"env/us", "env/latam", "main"}), []string{"env/eu", "env/us", "origin/env/latam"})
		checkModel(t, keptMatches("env/*", []string{"env/eu"}, "", []string{"env/latam"}), []string{"env/eu"})
		rules := keepRules{mine: []string{"pre", "env/*"}, protected: []string{"release/*", "env/eu"}}
		checkModel(t, keptBy("main", "main", rules), &keptReason{kind: "base", rule: ""})
		checkModel(t, keptBy("develop", "main", rules), &keptReason{kind: "everywhere", rule: ""})
		checkModel(t, keptBy("pre", "main", rules), &keptReason{kind: "mine", rule: "pre"})
		checkModel(t, keptBy("release/4.2", "main", rules), &keptReason{kind: "protected", rule: "release/*"})
		checkModel(t, keptBy("env/eu", "main", rules), &keptReason{kind: "protected", rule: "env/eu"})
		checkModel(t, keptBy("env/us", "main", rules), &keptReason{kind: "mine", rule: "env/*"})
		checkModel(t, keptBy("feat/x", "main", rules), nil)
	})
	t.Run("treats a fork’s merged pull request branch as merged, and works without a remote", func(t *testing.T) {
		info := cleanupFixture()
		info.RemoteName = nil
		mr := cleanupLocal("mr/13", false)
		mr.Upstream = nil
		mr.SHA = strings.Repeat("f", 40)
		info.Local = []shared.LocalCleanupBranch{mr}
		plan := cleanupPlan(info, cleanupPulls(shared.PullRequest{Provider: "gitlab", Number: 13, State: "merged", HeadRef: "feat/cards", HeadFork: new("jon/widgets"), HeadSha: mr.SHA}), keepRules{})
		checkModel(t, len(plan.remote), 0)
		if len(plan.inBase) != 1 {
			t.Fatalf("inBase = %+v", plan.inBase)
		}
		checkModel(t, plan.inBase[0].name, "mr/13")
		checkModel(t, plan.inBase[0].reason, cleanupReason{kind: "pull", ref: "!13"})
	})
	t.Run("finds the base branch and words the result", func(t *testing.T) {
		refs := &shared.RefsResult{Remotes: []shared.Ref{remoteHead("origin", "origin/trunk")}}
		checkModel(t, cleanupBase(refs, nil, nil), "trunk")
		checkModel(t, cleanupBase(refs, &shared.RepoPullRequests{DefaultBranch: "main"}, nil), "main")
		checkModel(t, cleanupBase(nil, nil, nil), "main")
		checkModel(t, cleanupSummary(4, 0, "origin"), "Deleted 4 branches")
		checkModel(t, cleanupSummary(1, 0, "origin"), "Deleted 1 branch")
		checkModel(t, cleanupSummary(4, 3, "origin"), "Deleted 4 branches here and 3 on origin")
		checkModel(t, cleanupSummary(0, 2, "origin"), "Deleted 2 branches on origin")
	})
}

func TestBranchCleanupDialog(t *testing.T) {
	t.Run("lists what can go after a fetch, deletes what is ticked, and keeps what the user pins", func(t *testing.T) {
		parent := realTempDir(t)
		mustGit := func(dir string, args ...string) {
			t.Helper()
			if out, err := runTestGit(dir, args...); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		commit := func(dir, file, message string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(dir, file), []byte(message+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			mustGit(dir, "add", file)
			mustGit(dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", message)
		}
		mustGit(parent, "init", "-q", "--bare", "-b", "main", "origin.git")
		mustGit(parent, "clone", "-q", "origin.git", "work")
		work := filepath.Join(parent, "work")
		commit(work, "a.txt", "first")
		// feat/done is merged into main; try/gone has a commit of its own and was deleted on origin; old is merged
		// on origin only.
		mustGit(work, "checkout", "-q", "-b", "feat/done")
		commit(work, "b.txt", "Add b")
		mustGit(work, "checkout", "-q", "main")
		mustGit(work, "merge", "-q", "--ff-only", "feat/done")
		mustGit(work, "push", "-q", "-u", "origin", "main")
		mustGit(work, "push", "-q", "origin", "main:old")
		mustGit(work, "checkout", "-q", "-b", "try/gone")
		commit(work, "c.txt", "Try c")
		mustGit(work, "push", "-q", "-u", "origin", "try/gone")
		mustGit(work, "push", "-q", "origin", "--delete", "try/gone")
		mustGit(work, "checkout", "-q", "main")
		mustGit(work, "branch", "qa")

		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(work) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(work) + `],"activeTab":` + quoted(work) + `,"autoFetchMinutes":0}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		for range 5 {
			tt.Frame()
		}
		a.CleanUpBranches(work)
		for range 6 {
			tt.Frame()
		}
		shot(t, tt, "cleanup")
		for _, want := range []string{"Already in main", "Gone from origin", "On origin", "feat/done", "try/gone", "merged into main", "origin/try/gone deleted"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
		if !tt.HasText("Checked against origin just now") || !tt.HasText("Always kept: main (default branch)") {
			t.Errorf("texts %q", tt.Texts())
		}
		// qa looks like an environment's branch: listed, not ticked; feat/done is ticked.
		if !tt.HasExactText("Delete 1 branch") {
			t.Errorf("button: %q", tt.Texts())
		}
		if err := tt.Click("Never clean up qa"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		if _, offered := tt.Find("Never clean up qa"); offered || !slices.Contains(a.tabInfo(work).KeptBranches, "qa") {
			t.Errorf("qa still offered: %q, kept %q", tt.Texts(), a.tabInfo(work).KeptBranches)
		}
		if err := tt.Click("Delete 1 branch"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		if out, _ := runTestGit(work, "branch", "--format=%(refname:short)"); strings.Join(strings.Fields(out), " ") != "main qa try/gone" {
			t.Errorf("branches %q", out)
		}
		if a.cleanupFor.Peek() != "" {
			t.Error("the dialog stays open")
		}

		a.KeptBranches(work)
		for range 3 {
			tt.Frame()
		}
		shot(t, tt, "kept-branches")
		if !tt.HasExactText("kept by you") || !tt.HasExactText("default branch") {
			t.Errorf("kept: %q", tt.Texts())
		}
		if err := tt.Click("Keep another branch"); err != nil {
			t.Fatal(err)
		}
		tt.Type("develop")
		tt.Frame()
		if !tt.HasText("develop is kept in every repository already") {
			t.Errorf("no problem shown: %q", tt.Texts())
		}
	})
}
