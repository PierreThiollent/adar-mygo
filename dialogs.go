package main

// The app's questions (src/renderer/src/components/common/dialogs.tsx): a confirmation, a value to type, or a
// choice in a list, in one dialog the window shows above the rest.

import (
	"regexp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dangerButton confirms what cannot be undone, as Electron's danger buttons.
var dangerButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Height(30), s.Padding(0, 14), s.Radius(radius), s.Background(tk.Danger), s.TextColor(s.Hex("#ffffff")), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer), s.Hover(s.Background(tk.Danger.Alpha(0.85))))

// question is what the dialog asks.
type question struct {
	title, message string
	// field asks a value when its label is set, checked by validate ("" when fine).
	field struct {
		label, placeholder, value string
		mono                      bool
		validate                  func(string) string
	}
	// choices ask one of them, labelled choiceLabel, starting at choice.
	choices     []string
	choiceLabel string
	choice      int
	confirm     string
	danger      bool
	// onConfirm gets the value typed, or the choice made.
	onConfirm func(answer string)
}

// ask shows a question.
func (a *app) ask(q *question) { a.question.Set(q) }

// confirmAction asks to confirm an action, dangerous or not, then runs it.
func (a *app) confirmAction(title, message, label string, danger bool, run func()) {
	q := &question{title: title, message: message, confirm: label, danger: danger}
	q.onConfirm = func(string) { run() }
	a.ask(q)
}

// questionDialog shows the question asked, if any.
func (a *app) questionDialog() {
	ui.DialogFor(a.question, func(q *question, panel ui.Element) {
		value := ui.NewSignal(q.field.value)
		first := ""
		if len(q.choices) > 0 {
			first = q.choices[min(max(q.choice, 0), len(q.choices)-1)]
		}
		choice := ui.NewSignal(first)
		touched := ui.NewSignal(false)
		problem := func() string {
			if q.field.label == "" || q.field.validate == nil || !touched.Get() {
				return ""
			}
			return q.field.validate(value.Get())
		}
		submit := func() {
			touched.Set(true)
			if q.field.label != "" && q.field.validate != nil && q.field.validate(value.Peek()) != "" {
				return
			}
			answer := value.Peek()
			if len(q.choices) > 0 {
				answer = choice.Peek()
			}
			a.question.Set(nil)
			q.onConfirm(answer)
		}
		panel.Label(q.title).Style(s.Width(460), s.Gap(14))
		ui.Text(q.title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		if q.message != "" {
			ui.Text(q.message).Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		}
		if q.field.label != "" {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text(q.field.label).Style(fieldLabel)
				in := ui.TextInput(value).Placeholder(q.field.placeholder).OnChange(func() { touched.Set(true) }).OnSubmit(submit)
				look := s.Of(s.Width(s.Fill))
				if q.field.mono {
					look = s.Of(look, s.Font(fontMono), s.FontSize(fsSM))
				}
				in.Label(q.field.label).Style(look)
				in.Focus()
				ui.Text(problem).Style(fieldError)
			})
		}
		if len(q.choices) > 0 {
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text(q.choiceLabel).Style(fieldLabel)
				ui.Select(choice, q.choices).Label(q.choiceLabel).Style(s.Width(s.Fill))
			})
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.question.Set(nil) })
			if q.danger {
				ui.ButtonBase().Label(q.confirm).Style(dangerButton).OnClick(submit).Children(func() { ui.Text(q.confirm) })
				return
			}
			ui.PrimaryButton(q.confirm).OnClick(submit).Disabled(func() bool { return problem() != "" })
		})
	})
}

var refNameBad = regexp.MustCompile("[~^:?*[\\\x00-\x1f\x7f]")

// validateRefName says what is wrong with a branch or tag name, "" when nothing is.
func validateRefName(name string) string {
	n := strings.TrimSpace(name)
	switch {
	case n == "":
		return "Name is required"
	case strings.ContainsAny(n, " \t\n\r\f\v"):
		return "Spaces are not allowed"
	case refNameBad.MatchString(n):
		return "Contains invalid characters (~ ^ : ? * [ \\)"
	case strings.Contains(n, ".."):
		return `".." is not allowed`
	case strings.Contains(n, "@{"):
		return `"@{" is not allowed`
	case strings.HasPrefix(n, "/") || strings.HasSuffix(n, "/") || strings.Contains(n, "//"):
		return `Invalid use of "/"`
	case strings.HasSuffix(n, ".") || strings.HasSuffix(n, ".lock"):
		return `Cannot end with "." or ".lock"`
	case strings.HasPrefix(n, "-"):
		return `Cannot start with "-"`
	case n == "@":
		return `"@" is not a valid name`
	case slices.ContainsFunc(strings.Split(n, "/"), func(p string) bool { return strings.HasPrefix(p, ".") }):
		return `Components cannot start with "."`
	}
	return ""
}
