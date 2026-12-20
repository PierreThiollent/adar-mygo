package main

// The author identity dialog (src/renderer/src/components/modals/IdentityModal.tsx and identity.ts): the name and
// email commits get, for this repository or every one.

import (
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// emailPattern is an address with one "@", no spaces nor angle brackets.
var emailPattern = regexp.MustCompile(`^[^\s@<>]+@[^\s@<>]+$`)

// validateIdentity checks the proposed Git author name and email: "" when they are fine.
func validateIdentity(name, email string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "Name is required"
	case strings.ContainsAny(name, "<>\n"):
		return "Name cannot contain < > or line breaks"
	case strings.TrimSpace(email) == "":
		return "Email is required"
	case !emailPattern.MatchString(strings.TrimSpace(email)):
		return "Enter a valid email address"
	}
	return ""
}

// scopeDescription explains where Git obtained the identity.
func scopeDescription(scope shared.IdentityScope) string {
	switch scope {
	case shared.ScopeLocal:
		return "this repository (.git/config)"
	case shared.ScopeGlobal:
		return "your global config (~/.gitconfig)"
	case shared.ScopeSystem:
		return "the system-wide git config"
	}
	return "nowhere — no identity is configured"
}

// identityDialog sets the identity of the repository open shows ("" for the global one) while it is not nil.
func (a *app) identityDialog(open *ui.Signal[*string]) {
	ui.DialogFor(open, func(repo *string, panel ui.Element) {
		close := func() { open.Set(nil) }
		current := ui.NewSignal[*shared.Identity](nil)
		name, email := ui.NewSignal(""), ui.NewSignal("")
		touched := ui.NewSignal(false)
		local := ui.NewSignal(0)
		var id shared.Identity
		var err error
		a.run(func() { id, err = a.b.Identity(*repo) }, func() {
			if err != nil {
				a.toast(shared.DescribeError(err))
				close()
				return
			}
			current.Set(&id)
			name.Set(id.Name)
			email.Set(id.Email)
		})
		save := func() {
			touched.Set(true)
			if validateIdentity(name.Peek(), email.Peek()) != "" {
				return
			}
			scope := shared.ScopeGlobal
			if *repo != "" && local.Peek() == 0 {
				scope = shared.ScopeLocal
			}
			n, e := strings.TrimSpace(name.Peek()), strings.TrimSpace(email.Peek())
			var err error
			a.run(func() { err = a.b.SetIdentity(*repo, n, e, scope) }, func() {
				if err != nil {
					a.toast(shared.DescribeError(err))
					return
				}
				if scope == shared.ScopeLocal {
					a.toast("Identity set for " + folderName(*repo))
				} else {
					a.toast("Global Git identity saved")
				}
				a.identity.Set(&shared.Identity{Name: n, Email: e, Scope: scope})
				close()
			})
		}
		title := "Global Git identity"
		if *repo != "" {
			title = "Author identity"
		}
		panel.Label(title).Style(s.Width(480), s.Gap(14))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icon("user-round")).Style(s.Width(16), s.Height(16))
			ui.Text(title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		})
		ui.Text(func() string {
			switch id := current.Get(); {
			case id == nil:
				return "Reading git config…"
			case id.Scope == shared.ScopeNone:
				return "No identity is configured. Git needs a name and email to create commits."
			default:
				return "Currently using " + cmpOr(id.Name, "(no name)") + " <" + cmpOr(id.Email, "no email") + "> from " + scopeDescription(id.Scope) + "."
			}
		}).Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
		nameProblem := func() string {
			if touched.Get() && strings.TrimSpace(name.Get()) == "" {
				return "Name is required"
			}
			return ""
		}
		emailProblem := func() string {
			if !touched.Get() || nameProblem() != "" {
				return ""
			}
			return validateIdentity(name.Get(), email.Get())
		}
		textField("Name", name, "Jane Doe", false, nameProblem, nil)
		textField("Email", email, "jane@example.com", false, emailProblem, func() string {
			return "Use the email registered with your Git host so commits are linked to your account."
		})
		if *repo != "" {
			ui.Text("Save to").Style(s.FontSize(fsSM), s.FontWeight(s.Medium))
			ui.Segmented(local, "This repository ("+folderName(*repo)+")", "All repositories (global)")
		}
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Cancel").OnClick(close)
			ui.PrimaryButton("Save").OnClick(save).Disabled(func() bool { return current.Get() == nil })
		})
	})
}

// cmpOr is v, or fallback when v is empty.
func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
