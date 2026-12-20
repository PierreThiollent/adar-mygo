package main

// The credential dialog's words (src/renderer/src/components/modals/credentials.ts): titles, labels and hints
// read from the prompt git or ssh printed, never from the secret typed.
//
// Trust: only text git or OpenSSH write themselves may name the host or pick a service's advice. git's own
// prompts are exactly "Username for '<url>': " and "Password for '<url>': ". An SSH server can send any text
// through keyboard-interactive authentication (OpenSSH prefixes it with "(user@host) "), such as a fake
// "Password for 'https://github.com':" to phish a GitHub token: that text is shown as the server's words, with
// the host taken from OpenSSH's prefix.

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// credentialTarget identifies a host in Git's own username or password prompt.
type credentialTarget struct{ protocol, host, user string }

// sshServerPrompt separates the OpenSSH prefix from untrusted server text.
type sshServerPrompt struct{ user, host, message string }

// credentialPrompt describes the request, never the entered response.
type credentialPrompt struct {
	kind   shared.CredentialKind
	prompt string
	secret bool
}

var (
	// gitPromptRe is git's own prompt (askpass trims its final space).
	gitPromptRe = regexp.MustCompile(`(?i)^(?:Username|Password) for '([a-z][a-z0-9+.-]*)://(?:([^@'/]*)@)?(\[[0-9a-f:.]+\]|[^/'@:\[\]]+)(?::\d+)?(?:/[^']*)?':?$`)
	// sshServerRe is a keyboard-interactive prompt; the user may hold "@", so the host follows the last one.
	sshServerRe       = regexp.MustCompile(`^\(([^\s()]+)@([^\s()@]+)\) ((?s).*)$`)
	yesNoRe           = regexp.MustCompile(`(?i)\(yes/no(/\[fingerprint\])?\)`)
	passphraseWordRe  = regexp.MustCompile(`(?i)passphrase`)
	passwordWordRe    = regexp.MustCompile(`(?i)password|token`)
	usernameWordRe    = regexp.MustCompile(`(?i)username`)
	hostKeyRe         = regexp.MustCompile(`(?i)authenticity of host|host key|fingerprint`)
	hostKeyQuestionRe = regexp.MustCompile(`(?i)authenticity of host|fingerprint`)
)

// parseCredentialTarget is the URL git asks about ("Password for 'https://me@github.com':" → github.com). Only
// git's own prompt counts: a URL anywhere else in the text, such as one an SSH server sent, is ignored.
func parseCredentialTarget(prompt string) *credentialTarget {
	if parseSSHServerPrompt(prompt) != nil {
		return nil
	}
	m := gitPromptRe.FindStringSubmatch(strings.TrimSpace(prompt))
	if m == nil {
		return nil
	}
	t := &credentialTarget{protocol: strings.ToLower(m[1]), host: strings.ToLower(m[3])}
	if m[2] != "" {
		t.user = m[2]
		if u, err := url.PathUnescape(m[2]); err == nil {
			t.user = u
		}
	}
	return t
}

// parseSSHServerPrompt recognises OpenSSH keyboard-interactive prompts.
func parseSSHServerPrompt(prompt string) *sshServerPrompt {
	m := sshServerRe.FindStringSubmatch(strings.TrimLeft(prompt, " \t\r\n"))
	if m == nil {
		return nil
	}
	return &sshServerPrompt{user: m[1], host: strings.ToLower(m[2]), message: strings.TrimSpace(m[3])}
}

// inferKind classifies prompts without trusting server-provided labels: some arrive as "other" but are
// recognisable, and an SSH server's text decides nothing (it may claim to want a token or a yes/no).
func inferKind(kind shared.CredentialKind, prompt string) shared.CredentialKind {
	switch {
	case parseSSHServerPrompt(prompt) != nil:
		return shared.CredentialOther
	case kind != shared.CredentialOther:
		return kind
	case yesNoRe.MatchString(prompt):
		return shared.CredentialYesNo
	case passphraseWordRe.MatchString(prompt):
		return shared.CredentialPassphrase
	case passwordWordRe.MatchString(prompt):
		return shared.CredentialPassword
	case usernameWordRe.MatchString(prompt):
		return shared.CredentialUsername
	}
	return shared.CredentialOther
}

// credentialIsSecret determines whether to mask a response. An SSH server's prompt is always masked: its text
// cannot be trusted to say what it wants.
func credentialIsSecret(req credentialPrompt) bool {
	k := inferKind(req.kind, req.prompt)
	return req.secret || k == shared.CredentialPassword || k == shared.CredentialPassphrase || parseSSHServerPrompt(req.prompt) != nil
}

// credentialTitle names the request and its trusted source.
func credentialTitle(kind shared.CredentialKind, prompt string) string {
	if server := parseSSHServerPrompt(prompt); server != nil {
		return "Prompt from SSH server " + server.host
	}
	where := ""
	if t := parseCredentialTarget(prompt); t != nil {
		where = " for " + t.host
	}
	switch inferKind(kind, prompt) {
	case shared.CredentialUsername:
		return "Username" + where
	case shared.CredentialPassword:
		return "Password" + where
	case shared.CredentialPassphrase:
		return "SSH key passphrase"
	case shared.CredentialYesNo:
		if hostKeyRe.MatchString(prompt) {
			return "Verify SSH host"
		}
		return "Confirm"
	}
	return "Git needs your input"
}

// credentialLabel labels the response field.
func credentialLabel(kind shared.CredentialKind, prompt string) string {
	switch inferKind(kind, prompt) {
	case shared.CredentialUsername:
		return "Username"
	case shared.CredentialPassword:
		return "Password or token"
	case shared.CredentialPassphrase:
		return "Passphrase"
	}
	return "Response"
}

// tokenHosts are the hosting services: their own domains, a looser pattern that also matches self-hosted
// installs, and their name.
var tokenHosts = []struct {
	exact, loose *regexp.Regexp
	name         string
}{
	{regexp.MustCompile(`(^|\.)github\.com$`), regexp.MustCompile(`(^|\.)github\.com$`), "GitHub"},
	{regexp.MustCompile(`(^|\.)gitlab\.com$`), regexp.MustCompile(`(^|\.)gitlab\.com$|gitlab`), "GitLab"},
	{regexp.MustCompile(`(^|\.)bitbucket\.org$`), regexp.MustCompile(`(^|\.)bitbucket\.org$|bitbucket`), "Bitbucket"},
	{regexp.MustCompile(`(^|\.)dev\.azure\.com$|(^|\.)visualstudio\.com$`), regexp.MustCompile(`(^|\.)dev\.azure\.com$|visualstudio\.com$`), "Azure DevOps"},
}

// hostingProvider is the hosting service host belongs to, "" for none. exact only recognises the services' own
// domains (for credential advice, where a look-alike such as gitlab.evil.example must get none); otherwise a
// self-hosted gitlab.mycorp.net is GitLab too.
func hostingProvider(host string, exact bool) string {
	for _, h := range tokenHosts {
		re := h.loose
		if exact {
			re = h.exact
		}
		if re.MatchString(host) {
			return h.name
		}
	}
	return ""
}

// credentialHint is the advice shown under the field, "" for none. An SSH server's prompt never gets a
// service's advice: the dialog warns about it instead.
func credentialHint(kind shared.CredentialKind, prompt string) string {
	if parseSSHServerPrompt(prompt) != nil {
		return ""
	}
	t := parseCredentialTarget(prompt)
	isHTTP := t != nil && (t.protocol == "https" || t.protocol == "http")
	switch inferKind(kind, prompt) {
	case shared.CredentialPassword:
		if !isHTTP {
			return ""
		}
		lead := ""
		if p := hostingProvider(t.host, true); p != "" {
			lead = fmt.Sprintf("%s does not accept account passwords over HTTPS. ", p)
		}
		return lead + "For GitHub/GitLab use a personal access token as the password (Bitbucket: app password or API token; Azure DevOps: PAT)."
	case shared.CredentialUsername:
		if isHTTP {
			return "Your account username on this server. A credential helper (e.g. osxkeychain or Git Credential Manager) can remember it."
		}
	case shared.CredentialPassphrase:
		return "The passphrase protecting your SSH private key. It is passed to ssh only and never stored by Adar."
	case shared.CredentialYesNo:
		if hostKeyQuestionRe.MatchString(prompt) {
			return "Only accept if the fingerprint matches the one published by your Git host. Accepting adds it to ~/.ssh/known_hosts."
		}
	}
	return ""
}

// The dialog that answers git's and ssh's prompts through the askpass bridge (CredentialDialog.tsx). The value
// typed lives in the dialog's signal only, on its way to the backend: never logged nor kept.

var (
	credPromptBox = s.Of(s.Width(s.Fill), s.Padding(9, 12), s.Radius(radius), s.Background(tk.BgInput), s.BorderWidth(1), s.BorderColor(tk.Border), s.Font(fontMono), s.FontSize(11.5), s.LineHeight(1.5), s.TextColor(tk.Text1))
	credNote      = s.Of(s.Width(s.Fill), s.Padding(8, 10), s.BorderWidth(0, 0, 0, 3), s.Radius(0, radiusSM, radiusSM, 0), s.FontSize(fsSM), s.LineHeight(1.5))
	credTag       = s.Of(s.Height(16), s.Padding(0, 6), s.Radius(8), s.FontSize(10), s.FontWeight(s.Bold), s.Background(tk.AccentSoft), s.TextColor(tk.Accent), s.Align(s.Center), s.Justify(s.Center))
)

// onCredentialRequest queues a prompt of git or ssh, and shows it when none shows.
func (a *app) onCredentialRequest(ev shared.AdarEvent) {
	a.credentials.Set(append(slices.Clone(a.credentials.Peek()), ev))
	if a.credential.Peek() == nil {
		a.credential.Set(&a.credentials.Peek()[0])
	}
}

// answerCredential answers the request id (nil cancels it), then shows the next one.
func (a *app) answerCredential(id string, value *string) {
	if err := a.b.AnswerCredentialRequest(id, value); err != nil {
		// The request may have timed out: say so, without the value.
		a.toast(shared.DescribeError(err))
	}
	queue := slices.DeleteFunc(slices.Clone(a.credentials.Peek()), func(e shared.AdarEvent) bool { return e.ID == id })
	a.credentials.Set(queue)
	if len(queue) == 0 {
		a.credential.Set(nil)
		return
	}
	a.credential.Set(&queue[0])
}

// credentialDialog shows the first credential request waiting. Closing it (Escape, a press outside) cancels it.
func (a *app) credentialDialog() {
	ui.DialogFor(a.credential, func(req *shared.AdarEvent, panel ui.Element) {
		value := ui.NewSignal("")
		reveal := ui.NewSignal(false)
		answered := false
		answer := func(v *string) {
			if answered {
				return
			}
			answered = true
			value.Set("")
			a.answerCredential(req.ID, v)
		}
		// A dismissed dialog cancels git's question, after the dialog is gone.
		ui.OnCleanup(func() {
			if !answered {
				answered = true
				a.run(func() {}, func() { a.answerCredential(req.ID, nil) })
			}
		})
		kind := inferKind(req.Kind, req.Prompt)
		secret := credentialIsSecret(credentialPrompt{kind: req.Kind, prompt: req.Prompt, secret: req.Secret})
		target := parseCredentialTarget(req.Prompt)
		server := parseSSHServerPrompt(req.Prompt)
		hint := credentialHint(req.Kind, req.Prompt)
		title := credentialTitle(req.Kind, req.Prompt)
		submit := func() {
			v := value.Peek()
			if kind == shared.CredentialYesNo || kind == shared.CredentialUsername && strings.TrimSpace(v) == "" {
				return
			}
			answer(&v)
		}

		panel.Label(title).Style(s.Width(480), s.Gap(14), s.BorderWidth(2, 0, 0, 0), s.BorderColor(tk.Accent))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			name := "key-round"
			switch {
			case kind == shared.CredentialYesNo:
				name = "shield-check"
			case server != nil:
				name = "server-cog"
			}
			ui.Icon(icon(name)).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			ui.Text(title).Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		})
		targetRow := func(tag, host, user string) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(fsSM)).Children(func() {
				ui.Text(tag).Style(credTag)
				ui.Text(host).Style(s.FontWeight(s.Semibold), s.TextColor(tk.Text0))
				if user != "" {
					ui.Text("as " + user).Style(s.TextColor(tk.Text2))
				}
			})
		}
		if server != nil {
			targetRow("SSH", server.host, server.user)
			ui.Text("The server says:").Style(s.FontSize(fsSM), s.TextColor(tk.Text2))
			msg := server.message
			if msg == "" {
				msg = "(no text)"
			}
			ui.Text(msg).Style(credPromptBox, s.BorderWidth(1, 1, 1, 3), s.BorderColor(tk.Warning.Alpha(0.6)))
			ui.Text("This text comes from the SSH server "+server.host+", not from Adar or git, and the server can write anything here. Only answer if you expect "+server.host+" itself to ask for it — never enter a password or token for another service (such as GitHub).").
				Style(credNote, s.BorderColor(tk.Warning), s.Background(tk.WarningSoft), s.TextColor(tk.Text0))
		} else {
			prompt := strings.TrimSpace(req.Prompt)
			if prompt == "" {
				prompt = "Git is asking for input."
			}
			ui.Text(prompt).Style(credPromptBox)
		}
		if target != nil {
			targetRow(strings.ToUpper(target.protocol), target.host, target.user)
		}
		if kind != shared.CredentialYesNo {
			label := credentialLabel(req.Kind, req.Prompt)
			ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				ui.Text(label).Style(fieldLabel)
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					in := ui.TextInput(value).OnSubmit(submit)
					in.Label(label).Style(s.Grow(1))
					if secret {
						in.Password(func() bool { return !reveal.Get() })
					}
					in.Focus()
					if secret {
						ui.ButtonBase().Label(func() string {
							if reveal.Get() {
								return "Hide"
							}
							return "Show"
						}).Style(s.Width(26), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(radiusSM), s.TextColor(tk.Text2), s.Hover(s.Background(tk.Bg3), s.TextColor(tk.Text0))).
							OnClick(func() { reveal.Set(!reveal.Peek()) }).
							Children(func() {
								ui.Icon(func() *ui.SVG {
									if reveal.Get() {
										return icon("eye-off")
									}
									return icon("eye")
								}).Style(s.Width(14), s.Height(14))
							})
					}
				})
			})
		}
		if hint != "" {
			ui.Text(hint).Style(credNote, s.BorderColor(tk.Info), s.Background(tk.Bg1), s.TextColor(tk.Text1))
		}
		ui.Show(func() bool { return len(a.credentials.Get()) > 1 }, func() {
			ui.Text(func() string {
				n := len(a.credentials.Get()) - 1
				if n == 1 {
					return "1 more request waiting"
				}
				return strconv.Itoa(n) + " more requests waiting"
			}).Style(s.FontSize(fsXS), s.TextColor(tk.Text2))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			if kind == shared.CredentialYesNo {
				no, yes := "no", "yes"
				ui.Button("No").OnClick(func() { answer(&no) })
				ui.PrimaryButton("Yes").OnClick(func() { answer(&yes) }).Focus()
				return
			}
			ui.Button("Cancel").OnClick(func() { answer(nil) })
			ui.PrimaryButton("Submit").OnClick(submit).Disabled(func() bool {
				return kind == shared.CredentialUsername && strings.TrimSpace(value.Get()) == ""
			})
		})
	})
}
