package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// cli.test.ts. The script itself is the repository's resources/bin/adar.

func script(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../../resources/bin/adar")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Skip("no adar script:", err)
	}
	return p
}

func realDir(t *testing.T) string {
	t.Helper()
	d, _ := filepath.EvalSymlinks(t.TempDir())
	return d
}

func copyFile(t *testing.T, from, to string, mode os.FileMode) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, mode); err != nil {
		t.Fatal(err)
	}
}

func codeOf(err error) shared.AdarErrorCode {
	var e *shared.AdarError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestPlanInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the adar command exists only in the macOS app: its install directories are POSIX paths")
	}
	dir := func(d string, writable bool, existing Existing, exists bool) DirState {
		if existing.Kind == "" {
			existing.Kind = "none"
		}
		return DirState{Dir: d, Exists: exists, Writable: writable, Existing: existing}
	}
	none := Existing{}
	t.Run("prefers the first writable directory and reuses an existing install", func(t *testing.T) {
		for _, c := range []struct {
			dirs []DirState
			want InstallPlan
		}{
			{[]DirState{dir("/opt/homebrew/bin", true, none, true), dir("/usr/local/bin", true, none, true)}, InstallPlan{Dir: "/opt/homebrew/bin"}},
			{[]DirState{dir("/opt/homebrew/bin", false, none, false), dir("/usr/local/bin", true, none, true)}, InstallPlan{Dir: "/usr/local/bin"}},
			{[]DirState{dir("/opt/homebrew/bin", true, none, true), dir("/usr/local/bin", false, Existing{Kind: "ours"}, true)}, InstallPlan{Dir: "/usr/local/bin", NeedsAdmin: true}},
		} {
			if got := PlanInstall(c.dirs, false); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		}
	})
	t.Run("falls back to /usr/local/bin with administrator rights", func(t *testing.T) {
		if got := PlanInstall([]DirState{dir("/opt/homebrew/bin", false, none, false), dir("/usr/local/bin", false, none, true)}, false); got != (InstallPlan{Dir: "/usr/local/bin", NeedsAdmin: true}) {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("never replaces an unrelated adar without force", func(t *testing.T) {
		other := Existing{Kind: "other", Detail: "another program"}
		if got := PlanInstall([]DirState{dir("/opt/homebrew/bin", true, other, true), dir("/usr/local/bin", true, none, true)}, false); got != (InstallPlan{Conflict: "/opt/homebrew/bin/adar (another program)"}) {
			t.Errorf("got %+v", got)
		}
		if got := PlanInstall([]DirState{dir("/opt/homebrew/bin", true, other, true)}, true); got != (InstallPlan{Dir: "/opt/homebrew/bin"}) {
			t.Errorf("forced %+v", got)
		}
	})
}

func TestInstallUninstall(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only: elsewhere CliStatus reports the command unavailable and InstallCli refuses")
	}
	src := script(t)
	setup := func(t *testing.T) (source, bin string) {
		res := filepath.Join(realDir(t), "Adar.app", "Contents", "Resources", "bin")
		os.MkdirAll(res, 0o755)
		source = filepath.Join(res, "adar")
		copyFile(t, src, source, 0o644) // install makes it executable
		return source, realDir(t)
	}
	installed := func(st shared.CliStatus) string {
		if st.InstalledAt == nil {
			return ""
		}
		return *st.InstalledAt
	}
	conflict := func(st shared.CliStatus) string {
		if st.Conflict == nil {
			return ""
		}
		return *st.Conflict
	}

	t.Run("links the bundled script, reports it, and removes only its own link", func(t *testing.T) {
		source, bin := setup(t)
		if st, _ := CliStatus(source, []string{bin}, bin); installed(st) != "" {
			t.Errorf("already installed: %+v", st)
		}
		st, err := InstallCli(source, false, []string{bin}, bin)
		if err != nil || !st.Available || installed(st) != filepath.Join(bin, "adar") || !st.OnPath || st.Conflict != nil {
			t.Fatalf("install %+v, %v", st, err)
		}
		if target, _ := os.Readlink(filepath.Join(bin, "adar")); target != source {
			t.Errorf("link %s", target)
		}
		if fi, _ := os.Lstat(source); fi.Mode()&0o111 == 0 {
			t.Error("not executable")
		}
		// Installing again is a no-op that keeps the link.
		if st, _ := InstallCli(source, false, []string{bin}, bin); installed(st) != filepath.Join(bin, "adar") {
			t.Errorf("again %+v", st)
		}
		if st, _ := UninstallCli(source, []string{bin}, bin); installed(st) != "" {
			t.Errorf("uninstall %+v", st)
		}
		if _, err := os.Lstat(filepath.Join(bin, "adar")); err == nil {
			t.Error("still there")
		}
	})

	t.Run("refuses to replace another adar unless forced, and never uninstalls it", func(t *testing.T) {
		source, bin := setup(t)
		os.WriteFile(filepath.Join(bin, "adar"), []byte("#!/bin/sh\necho someone else\n"), 0o755)
		if st, _ := CliStatus(source, []string{bin}, bin); !strings.Contains(conflict(st), "another program") {
			t.Errorf("status %+v", st)
		}
		if _, err := InstallCli(source, false, []string{bin}, bin); codeOf(err) != shared.CodeInvalidArgument {
			t.Errorf("install: %v", err)
		}
		UninstallCli(source, []string{bin}, bin)
		if _, err := os.Stat(filepath.Join(bin, "adar")); err != nil {
			t.Error("the other adar was removed")
		}
		if st, _ := InstallCli(source, true, []string{bin}, bin); installed(st) != filepath.Join(bin, "adar") {
			t.Errorf("forced %+v", st)
		}
	})

	t.Run("treats a dangling link into an old Adar.app as its own (app moved or DMG ejected)", func(t *testing.T) {
		source, bin := setup(t)
		os.Symlink(filepath.Join(realDir(t), "Old", "Adar.app", "Contents", "Resources", "bin", "adar"), filepath.Join(bin, "adar"))
		if st, _ := CliStatus(source, []string{bin}, bin); installed(st) != filepath.Join(bin, "adar") {
			t.Errorf("status %+v", st)
		}
		InstallCli(source, false, []string{bin}, bin)
		if target, _ := os.Readlink(filepath.Join(bin, "adar")); target != source {
			t.Errorf("link %s", target)
		}
		if st, _ := UninstallCli(source, []string{bin}, bin); installed(st) != "" {
			t.Errorf("uninstall %+v", st)
		}
	})

	t.Run("never treats a regular file as its own, even if it contains the marker", func(t *testing.T) {
		source, bin := setup(t)
		copyFile(t, src, filepath.Join(bin, "adar"), 0o755)
		if st, _ := CliStatus(source, []string{bin}, bin); !strings.Contains(conflict(st), "another program") {
			t.Errorf("status %+v", st)
		}
		UninstallCli(source, []string{bin}, bin)
		if _, err := os.Stat(filepath.Join(bin, "adar")); err != nil {
			t.Error("removed")
		}
	})

	t.Run("asks for an administrator where only one may write", func(t *testing.T) {
		source, bin := setup(t)
		real := runAsAdmin
		t.Cleanup(func() { runAsAdmin = real })
		var asked []string
		runAsAdmin = func(_ string, args ...string) error {
			asked = args
			return nil
		}
		if err := os.Chmod(bin, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(bin, 0o755) })
		if _, err := InstallCli(source, false, []string{bin}, bin); err != nil {
			t.Fatal(err)
		}
		if want := []string{bin, source, filepath.Join(bin, "adar")}; !slices.Equal(asked, want) {
			t.Errorf("asked for %q, want %q", asked, want)
		}
	})

	t.Run("reports when the install folder is not on the user PATH, and refuses temporary app locations", func(t *testing.T) {
		source, bin := setup(t)
		if st, _ := InstallCli(source, false, []string{bin}, "/usr/bin:/bin"); st.OnPath {
			t.Error("on PATH")
		}
		UninstallCli(source, []string{bin}, bin)
		translocated := filepath.Join(realDir(t), "AppTranslocation", "X", "d", "Adar.app", "Contents", "Resources", "bin")
		os.MkdirAll(translocated, 0o755)
		copyFile(t, src, filepath.Join(translocated, "adar"), 0o755)
		if _, err := InstallCli(filepath.Join(translocated, "adar"), false, []string{bin}, bin); codeOf(err) != shared.CodeInvalidArgument {
			t.Errorf("translocated: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(bin, "adar")); err == nil {
			t.Error("installed from a translocated app")
		}
	})

	t.Run("recognises a link to another copy of Adar.app as its own (moved app)", func(t *testing.T) {
		source, bin := setup(t)
		oldRes := filepath.Join(realDir(t), "Adar.app", "Contents", "Resources", "bin")
		os.MkdirAll(oldRes, 0o755)
		copyFile(t, src, filepath.Join(oldRes, "adar"), 0o755)
		os.Symlink(filepath.Join(oldRes, "adar"), filepath.Join(bin, "adar"))
		if st, _ := CliStatus(source, []string{bin}, bin); installed(st) != filepath.Join(bin, "adar") {
			t.Errorf("status %+v", st)
		}
		// Re-installing points the link at this build.
		InstallCli(source, false, []string{bin}, bin)
		if target, _ := os.Readlink(filepath.Join(bin, "adar")); target != source {
			t.Errorf("link %s", target)
		}
	})
}

// The adar script: a POSIX sh script, run here as a dry run (no macOS tools needed).
func TestAdarScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX sh")
	}
	src := script(t)
	tmp := os.TempDir()
	type out struct {
		stdout, stderr string
		status         int
	}
	run := func(args []string, env map[string]string, cwd string) out {
		cmd := exec.Command("/bin/sh", append([]string{src}, args...)...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + tmp, "ADAR_CLI_DRY_RUN=1"}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		cmd.Dir = cwd
		var o, e strings.Builder
		cmd.Stdout, cmd.Stderr = &o, &e
		err := cmd.Run()
		status := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			status = ee.ExitCode()
		}
		return out{o.String(), e.String(), status}
	}
	physical := func(d string) string {
		p, _ := filepath.EvalSymlinks(d)
		return p
	}
	fakeApp := func(t *testing.T) string {
		app := filepath.Join(realDir(t), "Adar.app")
		os.MkdirAll(app, 0o755)
		return app
	}
	opens := func(app, p string) string { return "open -a " + app + " " + p + " --args --open-repo=" + p }
	spaced := func(t *testing.T, name string) string {
		// As in mkdtemp(prefix), the space precedes the random suffix.
		d, err := os.MkdirTemp(realDir(t), name)
		if err != nil {
			t.Fatal(err)
		}
		return physical(d)
	}

	t.Run("opens the current directory or a given folder", func(t *testing.T) {
		app := fakeApp(t)
		repo := spaced(t, "adar repo ")
		if got := strings.TrimSpace(run(nil, map[string]string{"ADAR_APP": app}, repo).stdout); got != opens(app, repo) {
			t.Errorf("here: %q", got)
		}
		if got := strings.TrimSpace(run([]string{repo}, map[string]string{"ADAR_APP": app}, "").stdout); got != opens(app, repo) {
			t.Errorf("given: %q", got)
		}
	})

	t.Run("opens a file as itself, for Adar to preview or edit", func(t *testing.T) {
		app := fakeApp(t)
		repo := spaced(t, "adar docs ")
		os.WriteFile(filepath.Join(repo, "my plan.md"), []byte("# Plan"), 0o644)
		os.WriteFile(filepath.Join(repo, ".env"), []byte("A=1"), 0o644)
		os.MkdirAll(filepath.Join(repo, "src"), 0o755)
		os.WriteFile(filepath.Join(repo, "src", "main.ts"), []byte("x"), 0o644)
		os.MkdirAll(filepath.Join(repo, "notes.md"), 0o755)
		file := filepath.Join(repo, "my plan.md")
		env := map[string]string{"ADAR_APP": app}
		for _, c := range []struct {
			args      []string
			cwd, want string
		}{
			{[]string{file}, "", opens(app, file)},
			{[]string{"my plan.md"}, repo, opens(app, file)},
			// Any file, by its real path, wherever it is asked from.
			{[]string{".env"}, repo, opens(app, repo+"/.env")},
			{[]string{"../src/main.ts"}, filepath.Join(repo, "src"), opens(app, repo+"/src/main.ts")},
			// A folder named like one is a folder.
			{[]string{"notes.md"}, repo, opens(app, repo+"/notes.md")},
		} {
			if got := strings.TrimSpace(run(c.args, env, c.cwd).stdout); got != c.want {
				t.Errorf("%q from %s: %q", c.args, c.cwd, got)
			}
		}
	})

	t.Run("finds the app bundle it lives in through a PATH symlink", func(t *testing.T) {
		base := realDir(t)
		res := filepath.Join(base, "Adar.app", "Contents", "Resources", "bin")
		os.MkdirAll(res, 0o755)
		copyFile(t, src, filepath.Join(res, "adar"), 0o755)
		bin := realDir(t)
		os.Symlink(filepath.Join(res, "adar"), filepath.Join(bin, "adar"))
		cmd := exec.Command(filepath.Join(bin, "adar"), base)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + tmp, "ADAR_CLI_DRY_RUN=1"}
		o, _ := cmd.Output()
		if got := strings.TrimSpace(string(o)); got != opens(filepath.Join(base, "Adar.app"), physical(base)) {
			t.Errorf("got %q", got)
		}
	})

	t.Run("ignores an exported CDPATH and treats - as a folder name", func(t *testing.T) {
		app := fakeApp(t)
		work := physical(realDir(t))
		elsewhere := realDir(t)
		os.MkdirAll(filepath.Join(work, "repo"), 0o755)
		os.MkdirAll(filepath.Join(elsewhere, "repo"), 0o755)
		os.MkdirAll(filepath.Join(work, "-"), 0o755)
		if got := strings.TrimSpace(run([]string{"repo"}, map[string]string{"ADAR_APP": app, "CDPATH": elsewhere}, work).stdout); got != opens(app, work+"/repo") {
			t.Errorf("CDPATH: %q", got)
		}
		if got := strings.TrimSpace(run([]string{"-"}, map[string]string{"ADAR_APP": app, "OLDPWD": elsewhere}, work).stdout); got != opens(app, work+"/-") {
			t.Errorf("-: %q", got)
		}
	})

	t.Run("reports missing paths and usage errors", func(t *testing.T) {
		app := fakeApp(t)
		missing := run([]string{"/no/such/dir"}, map[string]string{"ADAR_APP": app}, "")
		if missing.status != 1 || !strings.Contains(missing.stderr, "no such file or directory") {
			t.Errorf("missing %+v", missing)
		}
		if r := run([]string{"a", "b"}, map[string]string{"ADAR_APP": app}, ""); r.status != 2 {
			t.Errorf("two arguments %+v", r)
		}
		if r := run([]string{"--help"}, nil, ""); !regexp.MustCompile(`usage: adar`).MatchString(r.stdout) {
			t.Errorf("help %+v", r)
		}
	})
}
