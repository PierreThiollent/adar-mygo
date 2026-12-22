package main

// A file's blame (src/renderer/src/components/diff/BlameView.tsx): its lines with, for each run of them a commit
// introduced, the commit's author, date, summary and sha, and a stripe whose colour says its age (warmer is
// newer). A click on a run shows its commit in the graph.

import (
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/syntax"
	"golang.org/x/text/width"
)

const (
	// blameRowH is the height of a line of a blame.
	blameRowH = 20
	// blameFontSize is the size of its code, and blameColumnW the width of a column of it: Geist Mono's 0.6 em.
	blameFontSize = 12.5
	blameColumnW  = blameFontSize * 0.6
	// blameStripeW is the width of the stripe that says a commit's age; blameCodeLeft and blameCodeRight the room
	// around the code.
	blameStripeW   = 3
	blameCodeLeft  = 8
	blameCodeRight = 16
)

// expandTabs is a line of code as a blame draws it: its tabs as four spaces.
func expandTabs(text string) string { return strings.ReplaceAll(text, "\t", "    ") }

// codeColumns is how many columns of a monospaced font a line of code takes, tabs expanded: East Asian characters and
// emoji take two.
func codeColumns(text string) int {
	n := 0
	for _, r := range expandTabs(text) {
		n++
		if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
			n++
		}
	}
	return n
}

// fileBlame is a file's blame as read, its lines' tokens for their colours.
type fileBlame struct {
	lines  []shared.BlameLine
	tokens [][]syntax.Token
	err    error
}

// readBlame blames a file at rev, then splits its lines into tokens of its language.
func (a *app) readBlame(repo, file, rev string) fileBlame {
	var b fileBlame
	if b.lines, b.err = a.b.Blame(repo, file, rev); b.err != nil {
		return b
	}
	lang := syntax.LanguageFor(file)
	if lang == nil || lang.Tokenizer == nil {
		return b
	}
	b.tokens = make([][]syntax.Token, len(b.lines))
	var state uint64
	for i, l := range b.lines {
		b.tokens[i], state = lang.Tokenizer.Tokenize(l.Content, state, nil)
	}
	return b
}

// blameLine is a row of a blame: the line, and the run of lines from one commit it is in.
type blameLine struct {
	index int
	line  shared.BlameLine
	group int
	run   blameGroup
}

// blameTitle is the run's tooltip: the commit's summary, author, date and sha.
func blameTitle(l shared.BlameLine) string {
	if isUncommittedSHA(l.SHA) {
		return "Not committed yet"
	}
	return l.Summary + "\n\n" + l.AuthorName + " <" + l.AuthorEmail + ">\n" + absoluteTime(l.AuthorDate) + "\n" + l.SHA
}

// heatColor is a commit's stripe: from the renamed files' blue for the oldest to the conflicts' red for the newest.
func heatColor(theme *ui.Theme, heat float64) s.Color {
	return theme.Resolve(tk.FileRenamed).Mix(theme.Resolve(tk.FileConflict), float32(heat))
}

// codeSpans are a line of code in the colours of its tokens, its tabs as four spaces.
func codeSpans(text string, tokens []syntax.Token, colors *editor.Theme) []ui.Span {
	if len(tokens) == 0 {
		return []ui.Span{{Text: expandTabs(text)}}
	}
	spans := make([]ui.Span, 0, len(tokens))
	start := 0
	for _, t := range tokens {
		end := min(t.End, len(text))
		if end <= start {
			continue
		}
		spans = append(spans, ui.Span{Text: expandTabs(text[start:end]), Style: s.TextColor(colors.TokenColor(t.Kind))})
		start = end
	}
	if start < len(text) {
		spans = append(spans, ui.Span{Text: expandTabs(text[start:])})
	}
	return spans
}

// blameView is a file's blame at rev ("" for the working tree) in place of the graph.
func (a *app) blameView(repo, file, rev string) {
	blame := ui.NewSignalFunc[*fileBlame](nil, func(x, y *fileBlame) bool { return x == y })
	read := func() {
		var b fileBlame
		a.run(func() { b = a.readBlame(repo, file, rev) }, func() { blame.Set(&b) })
	}
	read()
	if rev == "" {
		// The working tree's blame follows its edits.
		first := true
		ui.Effect(func() {
			_ = a.status.Get()[repo]
			if first {
				first = false
				return
			}
			ui.Untrack(func() struct{} { read(); return struct{}{} })
		})
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Row().Style(viewTitlebar).Children(func() {
			viewTitle("scan-text", "Blame", file)
			at := "Working tree"
			if rev != "" {
				at = "at " + shortRev(rev)
			}
			ui.Text(at).Style(viewPill)
			ui.Dynamic(func() {
				if b := blame.Get(); b != nil && b.err == nil {
					groups, _ := groupBlame(b.lines)
					ui.Text(pluralize(len(groups), "change", "changes")).Style(viewPill)
				}
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(4))
			ghostAction("history", "History", "Show the file's history", false, func() { a.openFileHistory(repo, file) })
			searchButton("external-link", "Open in editor", func() { a.openInEditor(absPath(repo, file)) })
			searchButton("x", "Close (Esc)", func() { a.closeFileView(repo) })
			ui.Shortcut(0, ui.KeyEscape, func() { a.closeFileView(repo) })
		})
		ui.Dynamic(func() {
			b := blame.Get()
			switch {
			case b == nil:
				ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case b.err != nil:
				viewMessage("triangle-alert", "Could not blame this file", shared.DescribeError(b.err), func() {
					ui.Button("Retry").OnClick(read)
					ui.Button("Back to graph").OnClick(func() { a.closeFileView(repo) })
				})
			case len(b.lines) == 0:
				viewMessage("scan-text", "Empty file", "", nil)
			default:
				a.blameLines(repo, file, b)
			}
		})
	})
}

// blameLines are the lines of a blame, a run's commit written on its first line.
func (a *app) blameLines(repo, file string, b *fileBlame) {
	groups, groupOf := groupBlame(b.lines)
	heat := heatScale(b.lines)
	rows := make([]blameLine, len(b.lines))
	for i, l := range b.lines {
		rows[i] = blameLine{index: i, line: l, group: groupOf[i], run: groups[groupOf[i]]}
	}
	theme := ui.Untrack(a.window.Theme)
	colors := editor.DefaultTheme(theme)
	format := a.settings.Peek().DateFormat
	digits := max(2, len(strconv.Itoa(len(b.lines))))
	numW := float64(digits)*7 + 14
	columns := 0
	for _, l := range b.lines {
		columns = max(columns, codeColumns(l.Content))
	}
	columns++ // for the border and what rounding takes: a line short of room would end in "…"
	// A long line scrolls sideways, beside its commit.
	rowW := func() float64 {
		return a.blameWidth.Get() + blameStripeW + numW + blameCodeLeft + float64(columns)*blameColumnW + blameCodeRight
	}
	hovered := ui.NewSignal(-1)
	// The commits stick to the scroll container around them, which a list with wide rows is not: this one, of its size, is.
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.ScrollX)).Children(func() {
		ui.List(rows, func(r blameLine) int { return r.index }, func(r blameLine, _ ui.ListRow) {
			info := r.run.line
			first, uncommitted := r.run.start == r.index, isUncommittedSHA(info.SHA)
			stripe := theme.Resolve(tk.Accent)
			if !uncommitted {
				stripe = heatColor(theme, heat(info.AuthorDate))
			}
			look := s.Of(s.Height(blameRowH), s.Width(s.Fill), s.Align(s.Center))
			if first {
				look = s.Of(look, s.BorderWidth(1, 0, 0, 0), s.BorderColor(tk.Border))
			}
			ui.Row().Style(look, s.Dynamic(func() s.Attr {
				if hovered.Get() == r.group {
					return s.Background(tk.Bg1)
				}
				return s.Of()
			})).OnHover(func(in bool) {
				switch {
				case in:
					hovered.Set(r.group)
				case hovered.Peek() == r.group:
					hovered.Set(-1)
				}
			}).Children(func() {
				// The commit, its stripe and the line's number stay put.
				ui.Row().Style(s.Position(s.Sticky), s.Left(0), s.NoShrink(true), s.Height(s.Fill), s.Align(s.Center), s.BorderWidth(0, 1, 0, 0), s.BorderColor(tk.Border), s.Dynamic(func() s.Attr {
					switch {
					case hovered.Get() == r.group:
						return s.Background(theme.Resolve(tk.AccentSoft).Over(theme.Resolve(tk.Bg2)))
					case r.group%2 == 1:
						return s.Background(tk.Bg1)
					}
					return s.Background(tk.DiffGutter)
				})).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Height(s.Fill), s.Padding(0, 8, 0, 10), s.FontSize(fsXS), s.TextColor(tk.Text2), s.Cursor(s.CursorPointer), s.Overflow(s.Clip), s.Dynamic(func() s.Attr { return s.Width(a.blameWidth.Get()) })).
						Tooltip(blameTitle(info)).
						OnClick(func() { a.openBlameRun(repo, info.SHA) }).
						ContextMenu(func(m *ui.Menu) { fillMenu(m, a.blameMenu(repo, file, info.SHA)) }).
						Children(func() {
							if !first {
								return
							}
							if uncommitted {
								ui.Text("Uncommitted changes").Style(s.TextColor(tk.Accent), s.Italic(true), s.MaxLines(1))
								return
							}
							avatar(info.AuthorName, info.AuthorEmail, 16)
							ui.Text(info.AuthorName).Style(s.TextColor(tk.Text1), s.FontWeight(s.Semibold), s.MaxWidth(130), s.MaxLines(1), s.Shrink(0))
							ui.Text(info.Summary).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxLines(1))
							ui.Text(commitDate(info.AuthorDate, format)).Style(s.TextColor(tk.Text3), s.NoShrink(true))
							ui.Text(info.SHA[:min(7, len(info.SHA))]).Style(s.Font(fontMono), s.FontSize(10.5), s.NoShrink(true), s.Dynamic(func() s.Attr {
								if hovered.Get() == r.group {
									return s.TextColor(tk.Link)
								}
								return s.TextColor(tk.Text3)
							}))
						})
					a.blameHandle()
					ui.Box().Style(s.Width(blameStripeW), s.Height(s.Fill), s.NoShrink(true), s.Background(stripe))
					ui.Text(strconv.Itoa(r.line.LineNo)).Style(s.Width(numW), s.Padding(0, 6, 0, 4), s.TextAlign(s.End), s.Font(fontMono), s.FontSize(11), s.TextColor(tk.Text3), s.Align(s.Center))
				})
				var tokens []syntax.Token
				if b.tokens != nil {
					tokens = b.tokens[r.index]
				}
				spans := codeSpans(r.line.Content, tokens, colors)
				ui.RichText(func() { ui.Spans(spans) }).Style(s.Grow(1), s.MinWidth(0), s.Padding(0, blameCodeRight, 0, blameCodeLeft), s.Font(fontMono), s.FontSize(blameFontSize), s.TextColor(tk.Text0), s.MaxLines(1))
			})
		}).RowHeight(blameRowH).RowWidth(rowW).Label("Blame").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill))
	})
}

// blameHandle drags the width of the blame's commits, from the edge of any line.
func (a *app) blameHandle() {
	ui.Box().Style(s.Width(4), s.Height(s.Fill), s.NoShrink(true), s.MarginStart(-4), s.Hover(s.Background(tk.Accent))).
		Scrub(a.blameWidth, 200, 720, 1, ui.ScrubOptions{Pixels: 1}).
		Tooltip("Drag to resize")
}

// openBlameRun shows a run's commit in the graph, or the working tree's changes for lines not committed yet.
func (a *app) openBlameRun(repo, sha string) {
	if isUncommittedSHA(sha) {
		a.showWorkingTree(repo)
		return
	}
	a.showCommit(repo, sha)
}

// blameMenu is the menu of a run of a blame.
func (a *app) blameMenu(repo, file, sha string) []menuItem {
	uncommitted := isUncommittedSHA(sha)
	show := "Show commit in graph"
	if uncommitted {
		show = "Show working tree changes"
	}
	return []menuItem{
		{Label: show, Icon: "git-commit-horizontal", OnClick: func() { a.openBlameRun(repo, sha) }},
		{Label: "Blame previous revision", Icon: "scan-text", Disabled: uncommitted, OnClick: func() { a.openBlame(repo, file, sha+"^") }},
		sep,
		{Label: "Copy commit SHA", Icon: "copy", Disabled: uncommitted, OnClick: func() { a.CopyText(sha, "Commit SHA copied") }},
	}
}
