package main

// Turning pull requests on (src/renderer/src/components/pulls/ConnectDialog.tsx), for the service of the repository
// that asked. GitHub (github.com or a GitHub Enterprise server): the GitHub CLI's sign-in when it is there (nothing
// typed, nothing kept), signing in on github.com from the browser (a code to type there), or a personal access
// token. GitLab: a personal access token with the api scope. Bitbucket Cloud: the Atlassian account's email and an
// API token; Data Center: the server's address and an HTTP access token. Azure DevOps: a personal access token.
// Tokens are kept by the system's credential store, never shown again.

import (
	"net/url"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// connectTarget is the service the dialog turns pull requests on for.
type connectTarget struct {
	Provider shared.HostingProvider
	// Server is, for servers, their web address as found from the remote; RemoteHost the remote's host.
	Server, RemoteHost string
	// Next runs once they are on.
	Next func()
}

const githubNewTokenURL = "https://github.com/settings/personal-access-tokens/new"
const atlassianTokensURL = "https://id.atlassian.com/manage-profile/security/api-tokens"

var (
	connectOption   = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Padding(10, 12), s.Width(s.Fill), s.Radius(radius), s.BorderWidth(1), s.BorderColor(tk.Border), s.Hover(s.Background(tk.Bg3)))
	connectOptionOn = s.Of(connectOption, s.BorderColor(tk.AccentLine), s.Background(tk.AccentSoft))
	connectDesc     = s.Of(s.FontSize(fsSM), s.TextColor(tk.Text2), s.LineHeight(1.4))
	connectPrivacy  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Padding(10, 12), s.Radius(radius), s.Background(tk.Bg2), s.FontSize(fsSM), s.TextColor(tk.Text2), s.Width(s.Fill))
	connectError    = s.Of(s.Padding(8, 10), s.Radius(radius), s.Background(tk.DangerSoft), s.TextColor(tk.Danger), s.FontSize(fsSM), s.Width(s.Fill))
)

// openConnect opens the dialog for a repository's hosting (GitHub when there is none), then runs next.
func (a *app) openConnect(repo string, next func()) {
	t := connectTarget{Provider: shared.HostingProviderGithub, Next: next}
	if tab := a.repoTab(repo); tab != nil && tab.Info != nil {
		if h, ok := repoHosting(*tab.Info, knownServersOf(a.settings.Peek())); ok {
			t.Provider, t.Server = h.Provider, h.Server
			if h.Provider == shared.HostingProviderBitbucketServer || h.Provider == shared.HostingProviderGitlab || h.Provider == shared.HostingProviderGithub && h.Server != "" {
				t.RemoteHost = h.Host
			}
		}
	}
	a.connectFor.Set(&t)
}

// hostOf is the host of a web address, "" when it is none.
func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return ""
	}
	return u.Host
}

// connectDialog is the dialog that turns pull requests on.
func (a *app) connectDialog() {
	open := ui.NewSignal(false)
	ui.Watch(func() bool { return a.connectFor.Get() != nil }, func(on, _ bool) { open.Set(on) })
	ui.Watch(open.Get, func(on, _ bool) {
		if !on {
			a.connectFor.Set(nil)
		}
	})
	ui.Dialog(open, func(panel ui.Element) {
		t := ui.Untrack(a.connectFor.Get)
		if t == nil {
			return
		}
		panel.Label("Pull requests in Adar").Style(s.Width(540), s.Gap(14))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(icon("git-pull-request")).Style(s.Width(16), s.Height(16))
			ui.Text("Pull requests in Adar").Style(s.FontSize(fsLG), s.FontWeight(s.Semibold))
		})
		switch t.Provider {
		case shared.HostingProviderGithub:
			a.githubConnect(*t, open)
		case shared.HostingProviderGitlab:
			a.gitlabConnect(*t, open)
		default:
			a.tokenConnect(*t, open)
		}
	})
}

// connected takes the sign-ins a dialog changed, reads the active repository's pull requests, and closes it.
func (a *app) connected(t connectTarget, open *ui.Signal[bool], syncSettings bool) {
	if syncSettings {
		if st, err := a.b.Settings(); err == nil {
			a.settings.Set(st)
		}
	}
	a.pulls.Set(map[string]repoPulls{})
	a.loadConnections()
	open.Set(false)
	if t.Next != nil {
		t.Next()
	}
}

// repoLabel is the active repository's owner/name when it lives on provider, for the dialog's first line.
func (a *app) repoLabel(provider shared.HostingProvider) string {
	if tab := a.repoTab(a.active.Peek()); tab != nil && tab.Info != nil {
		if h, ok := repoHosting(*tab.Info, knownServersOf(a.settings.Peek())); ok && h.Provider == provider {
			return h.Owner + "/" + h.Name
		}
	}
	return ""
}

// githubConnect is the GitHub part of the dialog.
func (a *app) githubConnect(t connectTarget, open *ui.Signal[bool]) {
	enterprise := t.Server != ""
	addr := ui.NewSignal(t.Server)
	token := ui.NewSignal("")
	method := ui.NewSignal[shared.GithubAuthMethod]("")
	busy := ui.NewSignal(false)
	errText := ui.NewSignal("")
	device := ui.NewSignal[*shared.GithubDeviceCode](nil)
	checking := ui.NewSignal(true)
	conn := ui.NewSignal[*shared.GithubConnection](nil)
	// Whether gh is signed in is asked only here, while the user chooses how to sign in.
	// What the backend says is put in the signals back on the window's thread: MyGo refuses a signal set elsewhere.
	var gh *shared.GithubConnection
	a.run(func() {
		if c, err := a.b.GithubConnection(shared.GithubConnectionOptions{DetectGh: true, Server: t.Server}); err == nil {
			gh = &c
		}
	}, func() {
		if gh != nil {
			conn.Set(gh)
		}
		checking.Set(false)
	})
	host := func() string {
		if !enterprise {
			return "github.com"
		}
		return hostOf(addr.Get())
	}
	ghFound := func() bool { c := conn.Get(); return !checking.Get() && c != nil && c.GhLogin != nil }
	canToken := func() bool { c := conn.Get(); return c != nil && c.CanStoreToken }
	// github.com only: GitHub Enterprise servers would each need their own OAuth app.
	canBrowser := func() bool { c := conn.Get(); return !enterprise && c != nil && c.CanUseBrowser }
	chosen := func() shared.GithubAuthMethod {
		switch m := method.Get(); {
		case m != "":
			return m
		case checking.Get():
			return ""
		case ghFound():
			return shared.GithubAuthMethodGH
		case canBrowser():
			return shared.GithubAuthMethodBrowser
		case canToken():
			return shared.GithubAuthMethodToken
		}
		return ""
	}
	done := func(c shared.GithubConnection) {
		a.connected(t, open, enterprise)
	}
	// The code shown, asked about as often as GitHub allows until it is approved.
	var check func(code shared.GithubDeviceCode)
	check = func(code shared.GithubDeviceCode) {
		a.window.After(time.Duration(max(code.Interval, 1))*time.Second, func() {
			if d := device.Peek(); d == nil || d.ID != code.ID || !open.Peek() {
				return
			}
			var (
				c   *shared.GithubConnection
				err error
			)
			a.run(func() { c, err = a.b.CheckGithubSignIn(code.ID) }, func() {
				switch {
				case err != nil:
					device.Set(nil)
					errText.Set(shared.DescribeError(err))
				case c != nil:
					device.Set(nil)
					done(*c)
				default:
					check(code)
				}
			})
		})
	}
	ui.Watch(open.Get, func(on, _ bool) {
		// Closing the dialog gives the code up.
		if d := device.Peek(); !on && d != nil {
			id := d.ID
			a.run(func() { _ = a.b.CancelGithubSignIn(id) }, func() {})
		}
	})
	turnOn := func() {
		m := chosen()
		if m == "" || busy.Peek() {
			return
		}
		busy.Set(true)
		errText.Set("")
		if m == shared.GithubAuthMethodBrowser {
			var (
				code shared.GithubDeviceCode
				err  error
			)
			a.run(func() { code, err = a.b.StartGithubSignIn() }, func() {
				busy.Set(false)
				if err != nil {
					errText.Set(shared.DescribeError(err))
					return
				}
				device.Set(&code)
				// The code is on the clipboard by the time GitHub's page asks for it.
				if a.window != nil {
					a.window.Clipboard().SetText(code.UserCode)
				}
				a.OpenURL(code.VerificationURI)
				check(code)
			})
			return
		}
		var server *shared.GithubServerTarget
		if enterprise {
			server = &shared.GithubServerTarget{URL: strings.TrimRight(strings.TrimSpace(addr.Peek()), "/"), RemoteHost: t.RemoteHost}
		}
		tok := ""
		if m == shared.GithubAuthMethodToken {
			tok = strings.TrimSpace(token.Peek())
		}
		var (
			c   shared.GithubConnection
			err error
		)
		a.run(func() { c, err = a.b.ConnectGithub(m, tok, server) }, func() {
			busy.Set(false)
			if err != nil {
				errText.Set(shared.DescribeError(err))
				return
			}
			done(c)
		})
	}
	ui.Show(func() bool { return device.Get() != nil }, func() {
		code := ui.Untrack(device.Get)
		ui.Text("Enter this code on GitHub and approve Adar. It is already on the clipboard.").Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		ui.Column().Style(s.Align(s.Center), s.Gap(10), s.Padding(16), s.Radius(radiusLG), s.Background(tk.Bg2), s.Width(s.Fill)).Children(func() {
			ui.Text(code.UserCode).Style(s.Font(fontMono), s.FontSize(28), s.FontWeight(s.Semibold), s.LetterSpacing(3)).Label("Code " + code.UserCode)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("Copy code").OnClick(func() { a.CopyText(code.UserCode, "Copied the code") })
				ui.Button("Open GitHub").OnClick(func() { a.OpenURL(code.VerificationURI) })
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
			ui.Spinner().Style(s.Width(12), s.Height(12))
			ui.Text("Waiting for GitHub… This window carries on by itself once you approve.")
		})
		connectPrivacyNote("Adar keeps the token GitHub gives it encrypted on this computer, and uses it only for pull requests. Revoke it any time in GitHub → Settings → Applications.")
		ui.Row().Style(s.Justify(s.End), s.Width(s.Fill)).Children(func() {
			ui.Button("Back").OnClick(func() {
				if d := device.Peek(); d != nil {
					id := d.ID
					a.run(func() { _ = a.b.CancelGithubSignIn(id) }, func() {})
				}
				device.Set(nil)
			})
		})
	}, func() {
		lead := "your GitHub repositories"
		if name := a.repoLabel(shared.HostingProviderGithub); name != "" {
			lead = name
		}
		where := ""
		if enterprise {
			where = " on " + ui.Untrack(host)
		}
		ui.Text("Adar shows the pull requests of "+lead+where+" on their branches, and creates, checks out and merges them for you. It asks GitHub with your own sign-in.").Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
		if enterprise {
			connectField("GitHub Enterprise address", addr, false, "From the remote. Change it if the server's web address is a different one.", turnOn)
		}
		ui.Text("SIGN IN WITH").Style(detLabel)
		option := func(m shared.GithubAuthMethod, iconName, title string, enabled func() bool, desc func() string, found func() bool) {
			ui.ButtonBase().Label(title).Disabled(func() bool { return !enabled() }).
				Style(s.Dynamic(func() s.Attr {
					if chosen() == m {
						return connectOptionOn
					}
					return connectOption
				}), s.Disabled(s.Opacity(0.55))).
				OnClick(func() { method.Set(m) }).Children(func() {
				ui.Icon(icon(iconName)).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.MarginTop(2))
				ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(title).Style(s.FontWeight(s.Semibold))
						if found != nil {
							ui.Show(found, func() {
								ui.Text("Found on this computer").Style(s.FontSize(fsXS), s.Padding(1, 6), s.Radius(999), s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
							})
						}
					})
					ui.Text(desc).Style(connectDesc)
				})
			})
		}
		option(shared.GithubAuthMethodGH, "square-terminal", "GitHub CLI", ghFound, func() string {
			switch {
			case checking.Get():
				return "Looking for the GitHub CLI…"
			case ghFound():
				who := ""
				if l := conn.Get().GhLogin; l != nil && *l != "" {
					who = "Signed in as " + *l + ". "
				}
				return who + "Adar asks gh for the token each time and keeps no copy."
			case enterprise:
				h := host()
				if h == "" {
					h = "<host>"
				}
				return "Not found. Install the GitHub CLI and run gh auth login --hostname " + h + ", then open this again."
			}
			return "Not found. Install the GitHub CLI and run gh auth login, then open this again."
		}, ghFound)
		ui.Show(canBrowser, func() {
			option(shared.GithubAuthMethodBrowser, "globe", "Sign in on GitHub", func() bool { return true }, func() string {
				return "Adar shows a code, you enter it on github.com and approve Adar. The token GitHub gives it is kept encrypted on this computer."
			}, nil)
		})
		option(shared.GithubAuthMethodToken, "key-round", "Personal access token", canToken, func() string {
			switch {
			case !canToken():
				return "This computer offers no protected storage for a token."
			case enterprise:
				return "A token with the repo scope, created on the server. Kept encrypted on this computer."
			}
			return "A fine-grained token with Pull requests: Read and write (and Contents: Read). Kept encrypted on this computer."
		}, nil)
		ui.Show(func() bool { return chosen() == shared.GithubAuthMethodToken }, func() {
			hint := "Create one on GitHub"
			link := githubNewTokenURL
			if enterprise {
				hint, link = "Create one on the server", strings.TrimRight(addr.Peek(), "/")+"/settings/tokens/new?scopes=repo&description=Adar"
			}
			connectSecret("Token", token, turnOn)
			ui.ButtonBase().Label(hint).Style(s.FontSize(fsSM), s.TextColor(tk.Accent)).OnClick(func() { a.OpenURL(link) }).Children(func() { ui.Text(hint) })
		})
		ui.Show(func() bool { return errText.Get() != "" }, func() { ui.Text(errText.Get).Style(connectError) })
		talks := "api.github.com, only for repositories on GitHub"
		if enterprise {
			talks = "your server, only for its repositories"
		}
		connectPrivacyNote("Adar only talks to " + talks + ", and only while this is on. Turn it off in Settings → Integrations.")
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
			ui.Button("Not now").OnClick(func() { open.Set(false) })
			ui.PrimaryButton(func() string {
				if chosen() == shared.GithubAuthMethodBrowser {
					return "Continue on GitHub"
				}
				return "Turn on"
			}).Disabled(func() bool {
				return busy.Get() || chosen() == "" || host() == "" || chosen() == shared.GithubAuthMethodToken && strings.TrimSpace(token.Get()) == ""
			}).OnClick(turnOn)
		})
	})
}

// tokenConnect is the dialog's part for GitLab, Bitbucket and Azure DevOps: an address or an email, and a token.
func (a *app) tokenConnect(t connectTarget, open *ui.Signal[bool]) {
	cloud := t.Provider == shared.HostingProviderBitbucketCloud
	email := ui.NewSignal(a.settings.Peek().BitbucketEmail)
	addr := ui.NewSignal(t.Server)
	token := ui.NewSignal("")
	busy := ui.NewSignal(false)
	errText := ui.NewSignal("")
	service := shared.ProviderNames[t.Provider]
	noun := "pull requests"
	if t.Provider == shared.HostingProviderGitlab {
		noun = "merge requests"
	}
	ready := func() bool {
		if strings.TrimSpace(token.Get()) == "" {
			return false
		}
		if cloud {
			return strings.TrimSpace(email.Get()) != ""
		}
		return hostOf(addr.Get()) != ""
	}
	turnOn := func() {
		if !ui.Untrack(ready) || busy.Peek() {
			return
		}
		busy.Set(true)
		errText.Set("")
		tok, u := strings.TrimSpace(token.Peek()), strings.TrimSpace(addr.Peek())
		var err error
		a.run(func() {
			switch t.Provider {
			case shared.HostingProviderGitlab:
				_, err = a.b.ConnectGitlab(shared.GitlabConnect{URL: u, Method: shared.ServerAuthToken, Token: tok, RemoteHost: t.RemoteHost})
			case shared.HostingProviderAzure:
				_, err = a.b.ConnectAzure(shared.AzureConnect{URL: u, Token: tok})
			case shared.HostingProviderBitbucketCloud:
				_, err = a.b.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindCloud, Email: strings.TrimSpace(email.Peek()), Token: tok})
			default:
				_, err = a.b.ConnectBitbucket(shared.BitbucketConnect{Kind: shared.BitbucketKindServer, URL: u, Token: tok, RemoteHost: t.RemoteHost})
			}
		}, func() {
			busy.Set(false)
			if err != nil {
				errText.Set(shared.DescribeError(err))
				return
			}
			a.connected(t, open, true)
		})
	}
	lead := "your repositories"
	if name := a.repoLabel(t.Provider); name != "" {
		lead = name
	}
	ui.Text("Adar shows the "+noun+" of "+lead+" on "+service+" on their branches, and creates, checks out and merges them for you. It asks "+service+" with a token of yours.").Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
	tokenLabel, hint := "Personal access token", ""
	switch t.Provider {
	case shared.HostingProviderBitbucketCloud:
		tokenLabel, hint = "API token", "In your Atlassian API tokens, choose Create API token with scopes, pick Bitbucket as the app, and give it read and write access to repositories and pull requests."
		connectField("Atlassian account email", email, false, "The email you sign in to Atlassian with.", turnOn)
	case shared.HostingProviderBitbucketServer:
		tokenLabel, hint = "HTTP access token", "Create one in Bitbucket (Manage account → HTTP access tokens) with Repository write permission."
		connectField("Bitbucket address", addr, false, "From the remote. Change it if Bitbucket's web address is a different one.", turnOn)
	case shared.HostingProviderGitlab:
		hint = "A personal access token with the api scope (User settings → Access tokens)."
		connectField("GitLab address", addr, false, "From the remote. Change it if GitLab's web address is a different one.", turnOn)
	case shared.HostingProviderAzure:
		hint = "A personal access token for this organization with the Code (Read & write) scope."
		connectField("Organization", addr, false, "https://dev.azure.com/<organization>", turnOn)
	}
	connectSecret(tokenLabel, token, turnOn)
	ui.Text(hint).Style(connectDesc)
	if cloud {
		ui.ButtonBase().Label("Atlassian API tokens").Style(s.FontSize(fsSM), s.TextColor(tk.Accent)).OnClick(func() { a.OpenURL(atlassianTokensURL) }).Children(func() { ui.Text("Open Atlassian API tokens") })
	}
	ui.Show(func() bool { return errText.Get() != "" }, func() { ui.Text(errText.Get).Style(connectError) })
	connectPrivacyNote("Adar only talks to " + service + ", only for its repositories, and only while this is on. The token is kept encrypted on this computer. Turn it off in Settings → Integrations.")
	ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
		ui.Button("Not now").OnClick(func() { open.Set(false) })
		ui.PrimaryButton("Turn on").Disabled(func() bool { return busy.Get() || !ready() }).OnClick(turnOn)
	})
}

// connectField is a labelled one-line field of the dialog.
func connectField(label string, value *ui.Signal[string], mono bool, hint string, submit func()) {
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(fieldLabel)
		in := ui.TextInput(value).OnSubmit(submit)
		look := s.Of(s.Width(s.Fill))
		if mono {
			look = s.Of(look, s.Font(fontMono), s.FontSize(fsSM))
		}
		in.Label(label).Style(look)
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(fsXS), s.TextColor(tk.Text3))
		}
	})
}

// connectSecret is a field for a token, hidden as it is typed.
func connectSecret(label string, value *ui.Signal[string], submit func()) {
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(fieldLabel)
		in := ui.TextInput(value).OnSubmit(submit)
		in.Label(label).Style(s.Width(s.Fill), s.Font(fontMono), s.FontSize(fsSM))
		in.Password(func() bool { return true })
		in.Focus()
	})
}

// connectPrivacyNote says what Adar talks to, and how to stop it.
func connectPrivacyNote(text string) {
	ui.Row().Style(connectPrivacy).Children(func() {
		ui.Icon(icon("shield-check")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(tk.Accent))
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.LineHeight(1.4))
	})
}

// connectChoice is a way of signing in the dialog offers: chosen while on says so, greyed while it is not available.
func connectChoice(on, available func() bool, iconName, title string, desc func() string, found func() bool, choose func()) {
	ui.ButtonBase().Label(title).Disabled(func() bool { return !available() }).
		Style(s.Dynamic(func() s.Attr {
			if on() {
				return connectOptionOn
			}
			return connectOption
		}), s.Disabled(s.Opacity(0.55))).
		OnClick(choose).Children(func() {
		ui.Icon(icon(iconName)).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.MarginTop(2))
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Semibold))
				if found != nil {
					ui.Show(found, func() {
						ui.Text("Found on this computer").Style(s.FontSize(fsXS), s.Padding(1, 6), s.Radius(999), s.Background(tk.AccentSoft), s.TextColor(tk.Accent))
					})
				}
			})
			ui.Text(desc).Style(connectDesc)
		})
	})
}

// gitlabConnect is the GitLab part of the dialog: glab's sign-in or the token git keeps when they are there (nothing
// typed), else a personal access token.
func (a *app) gitlabConnect(t connectTarget, open *ui.Signal[bool]) {
	server := t.Server
	if server == "" {
		server = shared.GitlabCom
	}
	com := server == shared.GitlabCom
	addr := ui.NewSignal(server)
	token := ui.NewSignal("")
	method := ui.NewSignal[shared.ServerAuth]("")
	busy, checking := ui.NewSignal(false), ui.NewSignal(true)
	errText := ui.NewSignal("")
	found := ui.NewSignal(shared.GitlabConnectionsFound{})
	canStore := ui.NewSignal(true)
	// What glab and git's credential helper have for this GitLab is asked only here.
	var gl *shared.GitlabConnections
	a.run(func() {
		if c, err := a.b.GitlabConnections(shared.GitlabConnectionsOptions{Detect: server}); err == nil {
			gl = &c
		}
	}, func() {
		if gl != nil {
			if gl.Found != nil {
				found.Set(*gl.Found)
			}
			canStore.Set(gl.CanStoreToken)
		}
		checking.Set(false)
	})
	host := func() string { return hostOf(addr.Get()) }
	chosen := func() shared.ServerAuth {
		switch m := method.Get(); {
		case m != "":
			return m
		case checking.Get():
			return ""
		case found.Get().Glab:
			return shared.ServerAuthGlab
		case found.Get().Git:
			return shared.ServerAuthGit
		case canStore.Get():
			return shared.ServerAuthToken
		}
		return ""
	}
	ready := func() bool {
		m := chosen()
		return host() != "" && m != "" && (m != shared.ServerAuthToken || strings.TrimSpace(token.Get()) != "" && canStore.Get())
	}
	turnOn := func() {
		if !ui.Untrack(ready) || busy.Peek() {
			return
		}
		busy.Set(true)
		errText.Set("")
		opts := shared.GitlabConnect{URL: strings.TrimRight(strings.TrimSpace(addr.Peek()), "/"), Method: ui.Untrack(chosen), RemoteHost: t.RemoteHost}
		if opts.Method == shared.ServerAuthToken {
			opts.Token = strings.TrimSpace(token.Peek())
		}
		var err error
		a.run(func() { _, err = a.b.ConnectGitlab(opts) }, func() {
			busy.Set(false)
			if err != nil {
				errText.Set(shared.DescribeError(err))
				return
			}
			a.connected(t, open, true)
		})
	}
	lead := "your repositories"
	if name := a.repoLabel(shared.HostingProviderGitlab); name != "" {
		lead = name
	}
	where := "GitLab"
	if !com {
		where = "your GitLab"
	}
	ui.Text("Adar shows the merge requests of "+lead+" on "+where+" on their branches, and creates, checks out and merges them for you. It asks GitLab with your own sign-in.").Style(s.TextColor(tk.Text1), s.LineHeight(1.45))
	if !com {
		connectField("GitLab address", addr, false, "From the remote. Change it if GitLab's web address is a different one.", turnOn)
	}
	ui.Text("SIGN IN WITH").Style(detLabel)
	is := func(m shared.ServerAuth) func() bool { return func() bool { return chosen() == m } }
	connectChoice(is(shared.ServerAuthGlab), func() bool { return found.Get().Glab }, "square-terminal", "GitLab CLI", func() string {
		switch {
		case checking.Get():
			return "Looking for the GitLab CLI…"
		case found.Get().Glab:
			return "Signed in to " + host() + ". Adar asks glab for the token each time and keeps no copy."
		case com:
			return "Not signed in to gitlab.com. Run glab auth login, then open this again."
		}
		return "Not signed in to " + host() + ". Run glab auth login --hostname " + host() + ", then open this again."
	}, func() bool { return found.Get().Glab }, func() { method.Set(shared.ServerAuthGlab) })
	connectChoice(is(shared.ServerAuthGit), func() bool { return found.Get().Git }, "key-round", "The token git uses", func() string {
		if found.Get().Git {
			return "Git's credential helper keeps a token for " + host() + ". Adar asks it each time and keeps no copy."
		}
		return "Git's credential helper has no token for " + host() + "."
	}, func() bool { return found.Get().Git }, func() { method.Set(shared.ServerAuthGit) })
	connectChoice(is(shared.ServerAuthToken), canStore.Get, "key-round", "Personal access token", func() string {
		if !canStore.Get() {
			return "This computer offers no protected storage for a token."
		}
		return "A token with the api scope (User settings → Access tokens). Kept encrypted on this computer."
	}, nil, func() { method.Set(shared.ServerAuthToken) })
	ui.Show(func() bool { return chosen() == shared.ServerAuthToken }, func() { connectSecret("Token", token, turnOn) })
	ui.Show(func() bool { return errText.Get() != "" }, func() { ui.Text(errText.Get).Style(connectError) })
	connectPrivacyNote("Adar only talks to " + ui.Untrack(host) + ", only for its repositories, and only while this is on. Turn it off in Settings → Integrations.")
	ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
		ui.Button("Not now").OnClick(func() { open.Set(false) })
		ui.PrimaryButton("Turn on").Disabled(func() bool { return busy.Get() || !ready() }).OnClick(turnOn)
	})
}
