package main

import (
	"slices"
	"testing"
)

// checkPaths compares the text of the links in display order.
func checkPaths(t *testing.T, line string, want []string) {
	t.Helper()
	var got []string
	for _, p := range findPaths(line) {
		got = append(got, p.text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q: got %q, want %q", line, got, want)
	}
}

// TestPathsInALineOfOutput covers paths in a line of output.
func TestPathsInALineOfOutput(t *testing.T) {
	t.Run("finds them as agents and shells print them", func(t *testing.T) {
		checkPaths(t, "Read the guide (/tmp/adar-link-test/guide.html), see the screenshot (site/src/assets/review.png).", []string{"/tmp/adar-link-test/guide.html", "site/src/assets/review.png"})
		checkPaths(t, "Viewed image final-proof.jpg", []string{"final-proof.jpg"})
		checkPaths(t, "Abrir la guía: ~/Projects/alpi/guía-de-subida.HTML y ./out/informe.pdf", []string{"~/Projects/alpi/guía-de-subida.HTML", "./out/informe.pdf"})
		checkPaths(t, "/Users/ana/My\\ Shots/a\\ b.png and file:///tmp/x.webp.", []string{"/Users/ana/My\\ Shots/a\\ b.png", "file:///tmp/x.webp"})
		eq(t, "range", findPaths("see (shot.png)"), []terminalPath{{start: 5, end: 13, text: "shot.png"}})
	})
	t.Run("finds Markdown documents, which Adar previews", func(t *testing.T) {
		checkPaths(t, "Plan written to ~/.claude/plans/quiet-fox.md. See also docs/GUIDE.markdown and README.md", []string{"~/.claude/plans/quiet-fox.md", "docs/GUIDE.markdown", "README.md"})
		checkPaths(t, "notes.mdx, notes.mdb, a.md/b", []string{"notes.mdx"})
	})
	t.Run("finds files of text and code, with the line a program writes after them", func(t *testing.T) {
		checkPaths(t, "Edited src/main/index.ts:120 and src/renderer/App.tsx:41:7, see package.json.", []string{"src/main/index.ts:120", "src/renderer/App.tsx:41:7", "package.json"})
		checkPaths(t, "error in ./lib/util.py:8: unexpected indent", []string{"./lib/util.py:8"})
		checkPaths(t, "Update .env and config/.env.local, then the Dockerfile (docker/Dockerfile) and the Makefile", []string{".env", "config/.env.local", "Dockerfile", "docker/Dockerfile", "Makefile"})
		checkPaths(t, "a.c b.h c.cpp d.rs e.go f.yml g.yaml h.toml i.sql notes.txt", []string{"a.c", "b.h", "c.cpp", "d.rs", "e.go", "f.yml", "g.yaml", "h.toml", "i.sql", "notes.txt"})
		eq(t, "range", findPaths("at (src/a.ts:12)"), []terminalPath{{start: 4, end: 15, text: "src/a.ts:12"}})
	})
	t.Run("leaves out what Adar opens nothing for, or what only looks like a file", func(t *testing.T) {
		checkPaths(t, "archive.zip, movie.mp4 and a font.woff2", []string{})
		checkPaths(t, "archive.png.bak, logo.pngx, a.html/b, .png, main.tsz, a.ts/b", []string{})
		checkPaths(t, "myDockerfile, the.environment, x.envy, Makefiles", []string{})
		checkPaths(t, "v1.2.3 e.g. this. node:18 example.com 10.0.0.1:8080", []string{})
		checkPaths(t, "https://adargit.com/og.png http://x.test/a/b.html https://x.test/src/app.js:12", []string{})
	})
}

// TestWhereALinkGoes covers where a link goes.
func TestWhereALinkGoes(t *testing.T) {
	t.Run("reads a path against the terminal’s folder and the home", func(t *testing.T) {
		const cwd = "/Users/ana/Projects/landing"
		const home = "/Users/ana"
		eq(t, "target", linkTarget("site/review.png", cwd, home), &terminalTarget{kind: "image", path: "/Users/ana/Projects/landing/site/review.png"})
		eq(t, "target", linkTarget("../alpi/./ABRIR.html", cwd, home), &terminalTarget{kind: "page", path: "/Users/ana/Projects/alpi/ABRIR.html"})
		eq(t, "target", linkTarget("~/Desktop/informe.pdf", cwd, home), &terminalTarget{kind: "page", path: "/Users/ana/Desktop/informe.pdf"})
		eq(t, "target", linkTarget("/Users/ana/My\\ Shots/a\\ b.JPG", cwd, home), &terminalTarget{kind: "image", path: "/Users/ana/My Shots/a b.JPG"})
		eq(t, "target", linkTarget("file:///tmp/vista%20previa.jpg", cwd, home), &terminalTarget{kind: "image", path: "/tmp/vista previa.jpg"})
		eq(t, "target", linkTarget("file:///Users/ana/notes.md", cwd, home), &terminalTarget{kind: "markdown", path: "/Users/ana/notes.md"})
		eq(t, "target", linkTarget("docs/PLAN.MD", cwd, home), &terminalTarget{kind: "markdown", path: "/Users/ana/Projects/landing/docs/PLAN.MD"})
		eq(t, "target", linkTarget("file:///Users/ana/movie.mp4", cwd, home), &terminalTarget{kind: "file", path: "/Users/ana/movie.mp4"})
		eq(t, "name", terminalFileName("/tmp/vista previa.jpg"), "vista previa.jpg")
	})
	t.Run("opens a file of text or code to edit, at the line written after it", func(t *testing.T) {
		const cwd = "/Users/ana/Projects/landing"
		const home = "/Users/ana"
		eq(t, "target", linkTarget("src/main.ts", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/Projects/landing/src/main.ts"})
		eq(t, "target", linkTarget("src/main.ts:120", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/Projects/landing/src/main.ts", line: 120})
		eq(t, "target", linkTarget("./src/App.tsx:41:7", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/Projects/landing/src/App.tsx", line: 41, column: 7})
		eq(t, "target", linkTarget("~/.zshrc.sh", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/.zshrc.sh"})
		eq(t, "target", linkTarget(".env", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/Projects/landing/.env"})
		eq(t, "target", linkTarget("config/.env.local", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/Projects/landing/config/.env.local"})
		eq(t, "target", linkTarget("docker/Dockerfile", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/Projects/landing/docker/Dockerfile"})
		eq(t, "target", linkTarget("file:///Users/ana/notes.txt", cwd, home), &terminalTarget{kind: "code", path: "/Users/ana/notes.txt"})
		eq(t, "target", linkTarget("docs/PLAN.md:12", cwd, home), &terminalTarget{kind: "markdown", path: "/Users/ana/Projects/landing/docs/PLAN.md"})
		eq(t, "target", linkTarget("/tmp/out:12", cwd, home), &terminalTarget{kind: "file", path: "/tmp/out:12"})
	})
	t.Run("sends the web to the browser, and leaves what Adar does not open", func(t *testing.T) {
		const cwd = "/Users/ana/Projects/landing"
		const home = "/Users/ana"
		eq(t, "target", linkTarget("https://adargit.com/roadmap", cwd, home), &terminalTarget{kind: "web", url: "https://adargit.com/roadmap"})
		eq(t, "target", linkTarget("mailto:ana@example.com", cwd, home), (*terminalTarget)(nil))
		eq(t, "target", linkTarget("vscode://file/tmp/a.png", cwd, home), (*terminalTarget)(nil))
		eq(t, "target", linkTarget("file://server/share/a.png", cwd, home), (*terminalTarget)(nil))
		eq(t, "target", linkTarget("a.png", "", home), (*terminalTarget)(nil))
		eq(t, "target", linkTarget("~/a.png", cwd, ""), (*terminalTarget)(nil))
	})
}
