package system

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// The askpass bridge: git and ssh run a helper script for credentials, which asks Adar over a local HTTP server
// (a token in a header); Adar shows the prompt in the window and answers. The helper is Adar's own binary started
// with ADAR_ASKPASS=1 (AskpassClientMain), never a script of the repository's.

// AskpassTokenHeader carries the token the server checks.
const AskpassTokenHeader = "X-Adar-Askpass-Token"

// AskpassEnv is the variable that makes the binary the askpass helper.
const AskpassEnv = "ADAR_ASKPASS"

// Prompt is what a credential prompt asks for.
type Prompt struct {
	Kind   shared.CredentialKind
	Secret bool
}

// ClassifyPrompt tells what a prompt of git or ssh asks for.
func ClassifyPrompt(prompt string) Prompt {
	// not ported
	return Prompt{}
}

// ShDoubleQuote quotes s for sh inside double quotes.
func ShDoubleQuote(s string) string {
	// not ported
	return ""
}

// AskpassShellScript is the helper script: it runs exe as the askpass helper.
func AskpassShellScript(exe string) string {
	// not ported
	return ""
}

// AskpassWSLScript is the helper git inside WSL runs, reaching the Windows exe through interop.
func AskpassWSLScript(exe, winExe string) string {
	// not ported
	return ""
}

// AskpassService serves the helper's requests.
type AskpassService struct {
	dir  string
	exe  string
	emit func(shared.AdarEvent)
}

// NewAskpassService writes its helper in dir, running exe, and sends credential-request events with emit.
func NewAskpassService(dir, exe string, emit func(shared.AdarEvent)) *AskpassService {
	return &AskpassService{dir: dir, exe: exe, emit: emit}
}

// Start writes the helper and starts the server; it returns the environment network git commands run with.
func (s *AskpassService) Start() (map[string]string, error) {
	// not ported
	return nil, nil
}

// Request asks the window (op names the network command); ok is false when the user cancelled.
func (s *AskpassService) Request(prompt, op string) (string, bool) {
	// not ported
	return "", false
}

// Answer gives the answer to a request; nil cancels it. Unknown ids are ignored.
func (s *AskpassService) Answer(id string, value *string) {
	// not ported
}

// TakeCancelled reports, once, whether a prompt raised by the network command op was cancelled.
func (s *AskpassService) TakeCancelled(op string) bool {
	// not ported
	return false
}

// Close stops the server and cancels what is pending.
func (s *AskpassService) Close() error {
	// not ported
	return nil
}

// AskpassClientMain is the helper: it asks the server for args[0] and prints the answer; 1 when cancelled.
func AskpassClientMain(args []string) int {
	// not ported
	return 1
}
