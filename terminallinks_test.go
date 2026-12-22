package main

import (
	"testing"
)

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
