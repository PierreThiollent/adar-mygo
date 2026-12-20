package main

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

// TestCredentialHelpers covers credential helpers.
func TestCredentialHelpers(t *testing.T) {
	t.Run("parses the target host from git prompts", func(t *testing.T) {
		eq(t, "password", parseCredentialTarget("Password for 'https://me@github.com':"), &credentialTarget{protocol: "https", host: "github.com", user: "me"})
		eq(t, "username", parseCredentialTarget("Username for 'https://gitlab.example.com':"), &credentialTarget{protocol: "https", host: "gitlab.example.com"})
		eq(t, "key", parseCredentialTarget("Enter passphrase for key '/Users/me/.ssh/id_ed25519':") == nil, true)
	})
	t.Run("infers the kind of \"other\" prompts", func(t *testing.T) {
		for _, tc := range []struct {
			kind   shared.CredentialKind
			prompt string
			want   shared.CredentialKind
		}{
			{"other", "Are you sure you want to continue connecting (yes/no/[fingerprint])?", "yesno"},
			{"other", "Enter passphrase for key '/k':", "passphrase"}, {"other", "Something else", "other"}, {"password", "whatever", "password"},
		} {
			eq(t, tc.prompt, inferKind(tc.kind, tc.prompt), tc.want)
		}
	})
	t.Run("builds titles and labels", func(t *testing.T) {
		eq(t, "password", credentialTitle("password", "Password for 'https://me@github.com':"), "Password for github.com")
		eq(t, "passphrase", credentialTitle("passphrase", "Enter passphrase"), "SSH key passphrase")
		eq(t, "host", credentialTitle("yesno", "The authenticity of host ... (yes/no)?"), "Verify SSH host")
		eq(t, "label", credentialLabel("password", ""), "Password or token")
	})
	t.Run("suggests personal access tokens for HTTPS passwords", func(t *testing.T) {
		hint := credentialHint("password", "Password for 'https://me@github.com':")
		eq(t, "token", strings.Contains(hint, "personal access token"), true)
		eq(t, "provider", strings.HasPrefix(hint, "GitHub"), true)
		eq(t, "custom", strings.Contains(credentialHint("password", "Password for 'https://git.mycorp.net':"), "personal access token"), true)
		eq(t, "generic", credentialHint("password", "Password:"), "")
		eq(t, "SSH", strings.Contains(credentialHint("passphrase", "Enter passphrase"), "SSH"), true)
	})
	t.Run("only trusts git's own \"Username/Password for '<url>'\" prompt for the target", func(t *testing.T) {
		eq(t, "path", parseCredentialTarget("Password for 'https://me@github.com/org/repo.git':"), &credentialTarget{protocol: "https", host: "github.com", user: "me"})
		eq(t, "port", parseCredentialTarget("Username for 'https://git.example.com:8443'"), &credentialTarget{protocol: "https", host: "git.example.com"})
		if got := parseCredentialTarget("Password for 'https://[::1]:8443':"); got == nil || got.host != "[::1]" {
			t.Error("expected IPv6 host")
		}
		for _, prompt := range []string{"Verification code (see https://github.com/login):", "Please re-enter Password for 'https://github.com': ", "Password for 'https://github.com': and more"} {
			eq(t, "free text", parseCredentialTarget(prompt) == nil, true)
		}
	})
	t.Run("treats an SSH keyboard-interactive prompt as untrusted server text (no spoofed GitHub target or hint)", func(t *testing.T) {
		const spoof = "(git@gitlab-mirror.evil.example) Password for 'https://github.com':"
		eq(t, "server", parseSSHServerPrompt(spoof), &sshServerPrompt{user: "git", host: "gitlab-mirror.evil.example", message: "Password for 'https://github.com':"})
		eq(t, "target", parseCredentialTarget(spoof) == nil, true)
		eq(t, "hint", credentialHint("password", spoof), "")
		title := credentialTitle("password", spoof)
		eq(t, "title", title, "Prompt from SSH server gitlab-mirror.evil.example")
		eq(t, "branding", strings.Contains(strings.ToLower(title), "github"), false)
		eq(t, "password", inferKind("password", spoof), shared.CredentialOther)
		eq(t, "yesno", inferKind("yesno", "(git@evil.example) Trust github.com? (yes/no)"), shared.CredentialOther)
		const username = "(git@evil.example) Username for 'https://github.com':"
		eq(t, "label", credentialLabel("username", username), "Response")
		eq(t, "masked", credentialIsSecret(credentialPrompt{kind: "username", prompt: username, secret: false}), true)
		if got := parseSSHServerPrompt("(a@github.com@evil.example) Password for 'https://github.com':"); got == nil || got.host != "evil.example" {
			t.Error("expected host after final @")
		}
		eq(t, "Git prompt", parseSSHServerPrompt("Password for 'https://github.com':") == nil, true)
	})
	t.Run("gives provider-branded advice only for the providers' own domains", func(t *testing.T) {
		eq(t, "imitation GitLab", hostingProvider("gitlab.evil.example", true), "")
		eq(t, "imitation Bitbucket", hostingProvider("bitbucket.evil.example", true), "")
		eq(t, "official", hostingProvider("gitlab.com", true), "GitLab")
		eq(t, "self-hosted", hostingProvider("gitlab.mycorp.net", false), "GitLab")
		eq(t, "untrusted", strings.HasPrefix(credentialHint("password", "Password for 'https://gitlab.evil.example':"), "GitLab"), false)
		eq(t, "trusted", strings.HasPrefix(credentialHint("password", "Password for 'https://gitlab.com':"), "GitLab"), true)
	})
}

func TestCredentialDialog(t *testing.T) {
	t.Run("asks git's questions one at a time, and a dismissed one is cancelled", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		a.onEvent(shared.AdarEvent{Type: shared.EventCredentialRequest, ID: "1", Prompt: "Password for 'https://me@github.com':", Kind: "password", Secret: true})
		a.onEvent(shared.AdarEvent{Type: shared.EventCredentialRequest, ID: "2", Prompt: "Username for 'https://gitlab.com':", Kind: "username"})
		for range 3 {
			tt.Frame()
		}
		shot(t, tt, "credential-password")
		for _, want := range []string{"Password for github.com", "HTTPS", "github.com", "as me", "Password or token", "1 more request waiting"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
		if !tt.HasText("GitHub does not accept account passwords over HTTPS") {
			t.Error("no hint")
		}
		tt.Type("s3cr3t")
		tt.Frame()
		if tt.HasText("s3cr3t") {
			t.Error("the password shows")
		}
		if err := tt.Click("Submit"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		if !tt.HasExactText("Username for gitlab.com") || tt.HasText("more request") {
			t.Errorf("next request: %q", tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		for range 5 {
			tt.Frame()
		}
		if len(a.credentials.Peek()) != 0 || a.credential.Peek() != nil || tt.HasText("Username for") {
			t.Errorf("still waiting: %v", a.credentials.Peek())
		}
	})

	t.Run("warns that an SSH server's prompt is the server's own words", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		a.onEvent(shared.AdarEvent{Type: shared.EventCredentialRequest, ID: "1", Prompt: "(git@evil.example) Password for 'https://github.com':", Kind: "other", Secret: true})
		for range 3 {
			tt.Frame()
		}
		shot(t, tt, "credential-ssh-server")
		if !tt.HasExactText("Prompt from SSH server evil.example") || !tt.HasText("This text comes from the SSH server evil.example") || tt.HasText("GitHub does not") {
			t.Errorf("texts %q", tt.Texts())
		}
	})
}
