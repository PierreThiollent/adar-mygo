package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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

// parseCredentialTarget recognises only Git's own target syntax.
func parseCredentialTarget(prompt string) *credentialTarget {
	// not ported
	return nil
}

// parseSSHServerPrompt recognises OpenSSH keyboard-interactive prompts.
func parseSSHServerPrompt(prompt string) *sshServerPrompt {
	// not ported
	return nil
}

// inferKind classifies prompts without trusting server-provided labels.
func inferKind(kind shared.CredentialKind, prompt string) shared.CredentialKind {
	// not ported
	return ""
}

// credentialIsSecret determines whether to mask a response.
func credentialIsSecret(req credentialPrompt) bool {
	// not ported
	return false
}

// credentialTitle names the request and its trusted source.
func credentialTitle(kind shared.CredentialKind, prompt string) string {
	// not ported
	return ""
}

// credentialLabel labels the response field.
func credentialLabel(kind shared.CredentialKind, prompt string) string {
	// not ported
	return ""
}

// hostingProvider identifies a service, requiring its own domain for credential advice.
func hostingProvider(host string, exact bool) string {
	// not ported
	return ""
}

// credentialHint provides guidance appropriate to the prompt's origin.
func credentialHint(kind shared.CredentialKind, prompt string) string {
	// not ported
	return ""
}
