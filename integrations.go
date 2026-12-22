package main

// Settings → Integrations (src/renderer/src/components/modals/SettingsModal.tsx, PullsSettings): a row per place pull
// requests come from, to turn them on, sign in again or turn them off.

import (
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// orStr is *p, or else when p is nil.
func orStr(p *string, otherwise string) string {
	if p != nil {
		return *p
	}
	return otherwise
}

// integrationSettings is the Integrations page; settings is the dialog, closed while the sign-in dialog shows.
func (a *app) integrationSettings(settings *ui.Signal[bool]) {
	a.loadConnections()
	reopen := func() { settings.Set(true) }
	connect := func(t connectTarget) {
		t.Next = reopen
		settings.Set(false)
		a.connectFor.Set(&t)
	}
	off := func(what string, run func() error) {
		var err error
		a.run(func() { err = run() }, func() {
			if err != nil {
				a.toastError(err)
				return
			}
			if st, serr := a.b.Settings(); serr == nil {
				a.settings.Set(st)
			}
			a.pulls.Set(map[string]repoPulls{})
			a.loadConnections()
			a.toastSuccess(what + " are off")
		})
	}
	status := func(text string, failed bool) string { return text }
	buttons := func(failed bool, again func(), turnOff func()) {
		ui.Row().Style(s.Gap(6)).Children(func() {
			if failed {
				ui.Button("Sign in again…").OnClick(again)
			}
			ui.Button("Turn off").OnClick(turnOff)
		})
	}
	settingGroup("PULL REQUESTS", func() {
		ui.Text("GitHub Enterprise, GitLab and Bitbucket Data Center servers, and Azure DevOps organizations, are turned on from one of their repositories.").Style(s.FontSize(fsSM), s.TextColor(tk.Text2), s.MarginBottom(4))
		ui.DynamicOn(func() string {
			c := a.conns.Get()
			return fingerprint(c)
		}, func(string) {
			c := ui.Untrack(a.conns.Get)
			gh := c.Github
			switch {
			case gh == nil:
				settingRow("GitHub", "Checking…", false, func() {})
			case gh.Method == nil:
				settingRow("GitHub", "Show pull requests on their branches, and create, check out and merge them. Adar talks to GitHub only while this is on.", false, func() {
					ui.PrimaryButton("Turn on…").OnClick(func() { connect(connectTarget{Provider: shared.HostingProviderGithub}) })
				})
			default:
				how := "With a personal access token"
				switch *gh.Method {
				case shared.GithubAuthMethodGH:
					how = "Through the GitHub CLI"
				case shared.GithubAuthMethodBrowser:
					how = "Signed in on GitHub"
				}
				if gh.Login != nil {
					how += " as " + *gh.Login
				}
				settingRow("GitHub", status(orStr(gh.Error, how+". Checked when Adar fetches."), gh.Error != nil), false, func() {
					buttons(gh.Error != nil, func() { connect(connectTarget{Provider: shared.HostingProviderGithub}) }, func() {
						off("GitHub pull requests", func() error { _, err := a.b.DisconnectGithub(""); return err })
					})
				})
			}
			if gh != nil {
				for _, srv := range gh.Servers {
					how := "with a personal access token"
					if srv.Method == shared.GithubAuthMethodGH {
						how = "through the GitHub CLI"
					}
					if srv.Login != nil {
						how += " as " + *srv.Login
					}
					settingRow(srv.Host, orStr(srv.Error, "GitHub Enterprise, "+how+"."), false, func() {
						buttons(srv.Error != nil, func() {
							connect(connectTarget{Provider: shared.HostingProviderGithub, Server: srv.URL, RemoteHost: srv.Host})
						}, func() {
							off("Pull requests from "+srv.Host, func() error { _, err := a.b.DisconnectGithub(srv.URL); return err })
						})
					})
				}
			}
			gitlabHow := func(m shared.ServerAuth) string {
				switch m {
				case shared.ServerAuthGlab:
					return "through the GitLab CLI"
				case shared.ServerAuthGit:
					return "with the token git uses"
				}
				return "with a personal access token"
			}
			gitlabCom := connectTarget{Provider: shared.HostingProviderGitlab, Server: shared.GitlabCom, RemoteHost: "gitlab.com"}
			switch gl := c.Gitlab; {
			case gl == nil:
				settingRow("GitLab", "Checking…", false, func() {})
			default:
				var com *shared.GitlabConnectionsServer
				for i := range gl.Servers {
					if gl.Servers[i].URL == shared.GitlabCom {
						com = &gl.Servers[i]
					}
				}
				if com == nil {
					settingRow("GitLab", "Merge requests on gitlab.com. Adar talks to GitLab only while this is on.", false, func() {
						ui.PrimaryButton("Turn on…").OnClick(func() { connect(gitlabCom) })
					})
				} else {
					settingRow("GitLab", orStr(com.Error, "As "+orStr(com.Login, "you")+", "+gitlabHow(com.Method)+"."), false, func() {
						buttons(com.Error != nil, func() { connect(gitlabCom) }, func() {
							off("Merge requests from gitlab.com", func() error { _, err := a.b.DisconnectGitlab(shared.GitlabCom); return err })
						})
					})
				}
				for _, srv := range gl.Servers {
					if srv.URL == shared.GitlabCom {
						continue
					}
					who := ""
					if srv.Login != nil {
						who = ", as " + *srv.Login
					}
					settingRow(srv.Host, orStr(srv.Error, "GitLab"+who+", "+gitlabHow(srv.Method)+"."), false, func() {
						buttons(srv.Error != nil, func() {
							connect(connectTarget{Provider: shared.HostingProviderGitlab, Server: srv.URL, RemoteHost: srv.Host})
						}, func() {
							off("Merge requests from "+srv.Host, func() error { _, err := a.b.DisconnectGitlab(srv.URL); return err })
						})
					})
				}
			}
			cloudTarget := connectTarget{Provider: shared.HostingProviderBitbucketCloud, RemoteHost: "bitbucket.org"}
			switch bb := c.Bitbucket; {
			case bb == nil:
				settingRow("Bitbucket Cloud", "Checking…", false, func() {})
			default:
				if cl := bb.Cloud; cl == nil {
					settingRow("Bitbucket Cloud", "The same for repositories on bitbucket.org, with an API token. Adar talks to Bitbucket only while this is on.", false, func() {
						ui.PrimaryButton("Turn on…").OnClick(func() { connect(cloudTarget) })
					})
				} else {
					who := "As " + cl.Email
					if cl.Login != nil {
						who = "As " + *cl.Login + " (" + cl.Email + ")"
					}
					settingRow("Bitbucket Cloud", orStr(cl.Error, who+", with an API token."), false, func() {
						buttons(cl.Error != nil, func() { connect(cloudTarget) }, func() {
							off("Bitbucket pull requests", func() error {
								_, err := a.b.DisconnectBitbucket(shared.BitbucketTarget{Kind: shared.BitbucketKindCloud})
								return err
							})
						})
					})
				}
				for _, srv := range bb.Servers {
					who := ""
					if srv.Login != nil {
						who = ", as " + *srv.Login
					}
					settingRow(srv.Host, orStr(srv.Error, "Bitbucket Data Center"+who+", with an HTTP access token."), false, func() {
						buttons(srv.Error != nil, func() {
							connect(connectTarget{Provider: shared.HostingProviderBitbucketServer, Server: srv.URL, RemoteHost: srv.Host})
						}, func() {
							off("Pull requests from "+srv.Host, func() error {
								_, err := a.b.DisconnectBitbucket(shared.BitbucketTarget{Kind: shared.BitbucketKindServer, URL: srv.URL})
								return err
							})
						})
					})
				}
			}
			if az := c.Azure; az != nil {
				for _, org := range az.Organizations {
					who := "With a personal access token."
					if org.Login != nil {
						who = "As " + *org.Login + ", with a personal access token."
					}
					settingRow("Azure DevOps · "+org.Name, orStr(org.Error, who), false, func() {
						buttons(org.Error != nil, func() {
							connect(connectTarget{Provider: shared.HostingProviderAzure, Server: org.URL, RemoteHost: "dev.azure.com"})
						}, func() {
							name := strings.TrimPrefix(org.URL, "https://dev.azure.com/")
							off("Pull requests from "+name, func() error { _, err := a.b.DisconnectAzure(org.URL); return err })
						})
					})
				}
			}
		})
	})
	a.cliSettings()
}

// fingerprint is what the Integrations page shows of the sign-ins, to draw it again when that changes.
func fingerprint(c pullConnections) string {
	var b strings.Builder
	if g := c.Github; g != nil {
		b.WriteString("gh:" + string(orMethod(g.Method)) + orStr(g.Login, "") + orStr(g.Error, ""))
		for _, s := range g.Servers {
			b.WriteString("|" + s.URL + orStr(s.Login, "") + orStr(s.Error, ""))
		}
	}
	if g := c.Gitlab; g != nil {
		b.WriteString(";gl")
		for _, s := range g.Servers {
			b.WriteString("|" + s.URL + string(s.Method) + orStr(s.Login, "") + orStr(s.Error, ""))
		}
	}
	if bb := c.Bitbucket; bb != nil {
		b.WriteString(";bb")
		if bb.Cloud != nil {
			b.WriteString(bb.Cloud.Email + orStr(bb.Cloud.Login, "") + orStr(bb.Cloud.Error, ""))
		}
		for _, s := range bb.Servers {
			b.WriteString("|" + s.URL + orStr(s.Login, "") + orStr(s.Error, ""))
		}
	}
	if az := c.Azure; az != nil {
		b.WriteString(";az")
		for _, o := range az.Organizations {
			b.WriteString("|" + o.URL + orStr(o.Login, "") + orStr(o.Error, ""))
		}
	}
	return b.String()
}

func orMethod(m *shared.GithubAuthMethod) shared.GithubAuthMethod {
	if m == nil {
		return ""
	}
	return *m
}
