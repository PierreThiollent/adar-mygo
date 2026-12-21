package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

func TestConnectDialog(t *testing.T) {
	t.Run("offers GitHub's ways to sign in, and a token field for the token", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 2)
		a.connectFor.Set(&connectTarget{Provider: shared.HostingProviderGithub})
		frames(tt, 3)
		shot(t, tt, "connect-github")
		for _, want := range []string{"Pull requests in Adar", "GitHub CLI", "Personal access token", "Not now"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
		if err := tt.Click("Not now"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 2)
		if a.connectFor.Peek() != nil {
			t.Error("still open")
		}
	})
	t.Run("asks GitLab for its address and a token", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 2)
		a.connectFor.Set(&connectTarget{Provider: shared.HostingProviderGitlab, Server: "https://gitlab.example.com"})
		frames(tt, 3)
		shot(t, tt, "connect-gitlab")
		for _, want := range []string{"GitLab address", "GitLab CLI", "The token git uses", "Personal access token", "Turn on"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
	})
	t.Run("lists the services in Settings → Integrations", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 2)
		a.settingsOpen.Set(true)
		frames(tt, 2)
		if err := tt.Click("Integrations"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 3)
		shot(t, tt, "integrations")
		for _, want := range []string{"PULL REQUESTS", "GitHub", "GitLab", "Bitbucket Cloud"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
	})
}
