package main

// A Markdown file read over the window (src/renderer/src/components/markdown/MarkdownReader.tsx): the document as
// it will look, its outline, and its source a click away. It follows the file while it is open (an agent writing its
// plan is read as it grows), goes from one document to another through their links, and leaves with Escape, a click
// beside it or the close button.

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// markdownFollowEvery is how often an open document's file is looked at again.
const markdownFollowEvery = time.Second

// openMarkdownDoc is the Markdown document shown over the window.
type openMarkdownDoc struct {
	path, anchor string
	// back are the documents whose links led here, the first one first: Back returns to the last.
	back []string
}

// openMarkdown shows a Markdown file's preview; follow: it is reached through a link of the document on screen,
// which Back returns to; otherwise it replaces whatever was shown.
func (a *app) openMarkdown(path, anchor string, follow bool) {
	cur := a.mdDoc.Peek()
	if follow && cur != nil {
		back := cur.back
		if cur.path != path {
			back = append(append([]string{}, cur.back...), cur.path)
		}
		a.mdDoc.Set(&openMarkdownDoc{path: path, anchor: anchor, back: back})
		return
	}
	a.mdDoc.Set(&openMarkdownDoc{path: path, anchor: anchor})
}

// markdownBack goes back to the document whose link led to this one.
func (a *app) markdownBack() {
	cur := a.mdDoc.Peek()
	if cur == nil || len(cur.back) == 0 {
		return
	}
	a.mdDoc.Set(&openMarkdownDoc{path: cur.back[len(cur.back)-1], back: cur.back[:len(cur.back)-1]})
}

var webLink = regexp.MustCompile("(?i)^(?:https?|mailto):")

// dataImage decodes a data: URL's picture.
func dataImage(url string) (ui.ImageSource, error) {
	_, data, ok := strings.Cut(url, ";base64,")
	if !ok {
		return nil, errors.New("not a picture")
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, err
	}
	return ui.DecodeImage(raw)
}

// markdownReader is the document shown over the window, if any.
func (a *app) markdownReader() {
	ui.DialogFor(a.mdDoc, func(doc *openMarkdownDoc, panel ui.Element) {
		if doc == nil {
			return
		}
		path := doc.path
		file := ui.NewSignalFunc[*shared.MarkdownFile](nil, func(x, y *shared.MarkdownFile) bool { return x == y })
		failed := ui.NewSignal("")
		gone := ui.NewSignal(false)
		fresh := ui.NewSignal(time.Time{})
		source := ui.NewSignal(0)
		version := ""
		busy := false
		load := func() {
			if busy {
				return
			}
			busy = true
			var f *shared.MarkdownFile
			var err error
			unless := version
			a.run(func() { f, err = a.b.ReadMarkdownFile(path, shared.ReadMarkdownOptions{Unless: unless}) }, func() {
				busy = false
				switch {
				case err != nil && version != "":
					gone.Set(true)
				case err != nil:
					failed.Set(shared.DescribeError(err))
				case f != nil:
					gone.Set(false)
					if version != "" {
						fresh.Set(time.Now())
					}
					version = f.Version
					file.Set(f)
				default:
					gone.Set(false)
				}
			})
		}
		load()
		c := ui.Current()
		stopped := false
		var follow func()
		follow = func() {
			if stopped {
				return
			}
			load()
			c.After(markdownFollowEvery, follow)
		}
		c.After(markdownFollowEvery, follow)
		ui.OnCleanup(func() { stopped = true })
		var view *markdown.ViewElement
		opts := a.markdownOptions(path, func() *markdown.ViewElement { return view }, func(to, anchor string) { a.openMarkdown(to, anchor, true) })
		outline := ui.NewSignal(true)
		name := filepath.Base(path)
		panel.Label(name).Style(s.Width(1180), s.MaxWidth(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Padding(0), s.Gap(0), s.Overflow(s.Clip), s.Radius(10), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Background(tk.Bg1))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(44), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 8, 0, 14), s.Background(tk.Bg2), s.BorderWidth(0, 0, 1, 0), s.BorderColor(tk.Border), s.FontSize(fsMD)).Children(func() {
			if n := len(doc.back); n > 0 {
				searchButton("arrow-left", "Back to "+filepath.Base(doc.back[n-1]), a.markdownBack)
			}
			ui.Icon(icon("file-text")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Text2))
			ui.Text(name).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0), s.MaxLines(1), s.NoShrink(true)).Tooltip(path)
			ui.Text(tildify(filepath.Dir(path), a.info.Peek().HomeDir)).Style(s.TextColor(tk.Text3), s.FontSize(fsSM), s.MaxLines(1), s.Shrink(1), s.MinWidth(0)).Tooltip(path)
			ui.Dynamic(func() {
				switch {
				case gone.Get():
					ui.Text("The file is no longer there").Style(s.FontSize(fsXS), s.TextColor(tk.Warning), s.NoShrink(true))
				case time.Since(fresh.Get()) < 1800*time.Millisecond:
					ui.Text("Updated").Style(edBadge, s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
					c.After(1900*time.Millisecond, func() { fresh.Set(time.Time{}) })
				}
			})
			ui.Box().Style(s.Grow(1))
			ui.Segmented(source, "Preview", "Source")
			ui.Show(func() bool { return source.Get() == 0 && file.Get() != nil }, func() {
				ui.ButtonBase().Style(searchIcon, s.Dynamic(func() s.Attr {
					if outline.Get() {
						return s.Of(s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
					}
					return s.Of()
				})).Label("Outline").Tooltip(func() string {
					if outline.Get() {
						return "Hide the outline"
					}
					return "Show the outline"
				}).OnClick(func() { outline.Set(!outline.Peek()) }).Children(func() {
					ui.Icon(icon("list-tree")).Style(s.Width(15), s.Height(15))
				})
			})
			ghostAction("square-pen", "Edit", "Edit it in Adar", false, func() {
				a.mdDoc.Set(nil)
				a.editAnyFile(path)
			})
			ghostAction("folder-open", revealLabel(), revealLabel(), false, func() { a.showInFolder(path) })
			searchButton("x", "Close (Esc)", func() { a.mdDoc.Set(nil) })
		})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch), s.Background(tk.Bg0)).Children(func() {
			ui.Dynamic(func() {
				f := file.Get()
				switch {
				case failed.Get() != "":
					viewMessage("triangle-alert", "Could not open this file", failed.Get(), func() {
						ui.Button("Close").OnClick(func() { a.mdDoc.Set(nil) })
					})
					return
				case f == nil:
					ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
					return
				}
				text := ui.NewMemo(func() string {
					if f := file.Get(); f != nil {
						return f.Text
					}
					return ""
				})
				if source.Get() == 1 {
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
						ui.Text(text.Get).Style(s.Padding(24, 32), s.Font(fontMono), s.FontSize(12.5), s.LineHeight(1.55), s.TextColor(tk.Text1), s.Width(s.Fill)).Selectable()
					})
					return
				}
				outlineHost := ui.NewSignal(0)
				ui.Show(func() bool { outlineHost.Get(); return outline.Get() && view != nil && len(outlineHeads(view)) > 1 }, func() {
					ui.ScrollView().Style(s.Width(220), s.NoShrink(true), s.Height(s.Fill), s.Padding(14, 0), s.BorderWidth(0, 1, 0, 0), s.BorderColor(tk.Border), s.Background(tk.Bg1)).Children(func() {
						heads := outlineHeads(view)
						top := 6
						for _, h := range heads {
							top = min(top, h.Level)
						}
						for _, h := range heads {
							ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(4, 12, 4, float32(12+(h.Level-top)*12)), s.Justify(s.Start), s.Direction(s.Horizontal), s.FontSize(fsSM), s.TextColor(tk.Text2), s.TextAlign(s.Start), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0))).
								Label(h.Text).Tooltip(h.Text).OnClick(func() { view.ScrollToAnchor(h.Anchor) }).Children(func() {
								ui.Text(h.Text).Style(s.MaxLines(1))
							})
						}
					})
				})
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(860), s.Padding(28, 40, 48, 40)).Children(func() {
							view = markdown.View(text.Get, opts)
							view.Style(s.Width(s.Fill))
						})
					})
				})
				// The outline comes once the document has its headings.
				c.After(50*time.Millisecond, func() {
					outlineHost.Set(outlineHost.Peek() + 1)
					if doc.anchor != "" && view != nil {
						view.ScrollToAnchor(doc.anchor)
					}
				})
			})
		})
	})
}

// outlineHeads are a document's headings an outline lists: the first three levels.
func outlineHeads(v *markdown.ViewElement) []markdown.Heading {
	var out []markdown.Heading
	for _, h := range v.Headings() {
		if h.Level <= 3 && h.Text != "" {
			out = append(out, h)
		}
	}
	return out
}

// editAnyFile edits a file: in the Files view of the open repository that holds it, else in the sheet over the window.
func (a *app) editAnyFile(path string) {
	for _, t := range a.tabs.Peek() {
		root := strings.TrimRight(t.Path, "/") + "/"
		if strings.HasPrefix(path, root) {
			a.active.Set(t.Path)
			a.editFile(t.Path, strings.TrimPrefix(path, root))
			return
		}
	}
	a.openDoc(path, "")
	a.sheet.Set(path)
}

// markdownOptions are how a document at path shows: its pictures read by the backend, its links followed (a heading
// of its own, the web, another document through follow, any other file shown in its folder).
func (a *app) markdownOptions(path string, view func() *markdown.ViewElement, follow func(path, anchor string)) *markdown.Options {
	return &markdown.Options{
		LoadImage: func(src string) (ui.ImageSource, error) {
			url, err := a.b.MarkdownImage(path, src)
			if err != nil || url == "" {
				return nil, errors.New("no picture to show")
			}
			return dataImage(url)
		},
		OnLink: func(href string) {
			if strings.HasPrefix(href, "#") {
				if v := view(); v != nil {
					v.ScrollToAnchor(strings.TrimPrefix(href, "#"))
				}
				return
			}
			if webLink.MatchString(href) {
				a.OpenURL(href)
				return
			}
			var link *shared.MarkdownLink
			var err error
			a.run(func() { link, err = a.b.MarkdownLink(path, href) }, func() {
				switch {
				case err != nil:
					a.toastError(err)
				case link == nil:
					a.toast("Nothing to open at " + href)
				case !link.Markdown:
					// Another file is only shown in its folder, never opened.
					a.showInFolder(link.Path)
				case link.Path == path:
					if v := view(); v != nil {
						v.ScrollToAnchor(link.Anchor)
					}
				default:
					follow(link.Path, link.Anchor)
				}
			})
		},
	}
}

// markdownPreview is a Markdown file of the Files view as it reads, following its text as it is typed.
func (a *app) markdownPreview(d *editorDoc) {
	text := ui.NewSignal(d.state.Buffer.String())
	at := d.state.Buffer.Version()
	c := ui.Current()
	stopped := false
	var follow func()
	follow = func() {
		if stopped {
			return
		}
		if v := d.state.Buffer.Version(); v != at {
			at = v
			text.Set(d.state.Buffer.String())
		}
		c.After(300*time.Millisecond, follow)
	}
	c.After(300*time.Millisecond, follow)
	ui.OnCleanup(func() { stopped = true })
	var view *markdown.ViewElement
	opts := a.markdownOptions(d.key, func() *markdown.ViewElement { return view }, func(to, anchor string) {
		// Another document of the repository is previewed in its turn, here.
		if d.repo != "" && strings.HasPrefix(to, strings.TrimRight(d.repo, "/")+"/") {
			a.editFile(d.repo, strings.TrimPrefix(to, strings.TrimRight(d.repo, "/")+"/"))
			if nd := a.docs[to]; nd != nil {
				nd.preview = true
				a.docsChanged()
			}
			return
		}
		a.openMarkdown(to, anchor, false)
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(tk.Bg0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(860), s.Padding(28, 40, 48, 40)).Children(func() {
				view = markdown.View(text.Get, opts)
				view.Style(s.Width(s.Fill))
			})
		})
	})
}
