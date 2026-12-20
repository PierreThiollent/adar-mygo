package system

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// The askpass bridge: git and ssh run a helper script for credentials, which asks Adar over a local HTTP server
// (a token in a header); Adar shows the prompt in the window and answers. The helper is Adar's own binary started
// with ADAR_ASKPASS=1 (AskpassClientMain), never a script of the repository's.

// AskpassTokenHeader carries the token the server checks.
const AskpassTokenHeader = "X-Adar-Askpass-Token"

// AskpassEnv is the variable that makes the binary the askpass helper.
const AskpassEnv = "ADAR_ASKPASS"

// AskpassOpEnv carries the id of the network command that runs the helper, so that a cancelled prompt can be told
// from a failure.
const AskpassOpEnv = "ADAR_ASKPASS_OP"

const (
	askpassPortEnv  = "ADAR_ASKPASS_PORT"
	askpassTokenEnv = "ADAR_ASKPASS_TOKEN"
	// askpassTimeout cancels a prompt nobody answers.
	askpassTimeout = 5 * time.Minute
	// askpassMaxBody bounds what the server reads of a request.
	askpassMaxBody = 64 << 10
	// cancelTTL forgets cancelled-op markers nobody took.
	cancelTTL = 30 * time.Minute
)

// Prompt is what a credential prompt asks for.
type Prompt struct {
	Kind   shared.CredentialKind
	Secret bool
}

var (
	// OpenSSH prefixes keyboard-interactive prompts (text chosen by the server) with "(user@host) ".
	sshServerPromptRe = regexp.MustCompile(`^\s*\([^@\s()]+@[^\s()]+\)\s`)
	usernamePromptRe  = regexp.MustCompile(`(?i)^\s*username\b|username for`)
	yesNoPromptRe     = regexp.MustCompile(`(?i)\(yes/no|yes/no/\[fingerprint\]`)
	passphraseRe      = regexp.MustCompile(`(?i)passphrase`)
	passwordPromptRe  = regexp.MustCompile(`(?i)password for|password:|^\s*password\b`)
	askpassOpRe       = regexp.MustCompile(`^[\w-]{1,64}$`)
)

// ClassifyPrompt tells what a prompt of git or ssh asks for.
func ClassifyPrompt(prompt string) Prompt {
	switch {
	case sshServerPromptRe.MatchString(prompt):
		// Never trust the wording of a server's prompt to show the answer in clear.
		return Prompt{Kind: shared.CredentialOther, Secret: true}
	case usernamePromptRe.MatchString(prompt):
		return Prompt{Kind: shared.CredentialUsername}
	case yesNoPromptRe.MatchString(prompt):
		return Prompt{Kind: shared.CredentialYesNo}
	case passphraseRe.MatchString(prompt):
		return Prompt{Kind: shared.CredentialPassphrase, Secret: true}
	case passwordPromptRe.MatchString(prompt):
		return Prompt{Kind: shared.CredentialPassword, Secret: true}
	}
	return Prompt{Kind: shared.CredentialOther, Secret: true}
}

var shSpecial = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")

// ShDoubleQuote quotes s for sh inside double quotes.
func ShDoubleQuote(s string) string {
	return `"` + shSpecial.Replace(s) + `"`
}

// AskpassShellScript is the helper script: it runs exe as the askpass helper.
func AskpassShellScript(exe string) string {
	return "#!/bin/sh\nexec env " + AskpassEnv + "=1 " + ShDoubleQuote(exe) + " \"$@\"\n"
}

// AskpassWSLScript is the helper git inside WSL runs: exe is Adar's Windows executable as Linux reaches it
// (/mnt/c/…, winExe on Windows), run through interop with the askpass variables handed back to Windows through
// WSLENV, so that the prompt reaches the server on Windows' 127.0.0.1.
func AskpassWSLScript(exe, winExe string) string {
	vars := strings.Join([]string{AskpassEnv, askpassPortEnv, askpassTokenEnv, AskpassOpEnv}, ":")
	return strings.Join([]string{
		"#!/bin/sh",
		"# Adar askpass helper for git inside WSL (generated).",
		AskpassEnv + "=1",
		"WSLENV=" + vars,
		"export " + AskpassEnv + " WSLENV",
		"exec " + ShDoubleQuote(exe) + ` "$@"`,
		"",
	}, "\n")
}

// AskpassService serves the helper's requests.
type AskpassService struct {
	dir   string
	exe   string
	emit  func(shared.AdarEvent)
	token string

	mu        sync.Mutex
	pending   map[string]*pendingPrompt
	cancelled map[string]time.Time // op → when the user cancelled one of its prompts
	server    *http.Server
	closed    bool
}

type pendingPrompt struct {
	reply chan *string
	timer *time.Timer
	op    string
}

// NewAskpassService writes its helper in dir, running exe, and sends credential-request events with emit.
func NewAskpassService(dir, exe string, emit func(shared.AdarEvent)) *AskpassService {
	return &AskpassService{
		dir:       dir,
		exe:       exe,
		emit:      emit,
		token:     randomHex(24),
		pending:   map[string]*pendingPrompt{},
		cancelled: map[string]time.Time{},
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b) // crypto/rand.Read never fails
	return hex.EncodeToString(b)
}

// Start writes the helper and starts the server; it returns the environment network git commands run with.
func (s *AskpassService) Start() (map[string]string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("starting the askpass server: %w", err)
	}
	server := &http.Server{Handler: http.HandlerFunc(s.serveHTTP), ReadHeaderTimeout: 30 * time.Second}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		ln.Close()
		return map[string]string{}, nil
	}
	s.server = server
	s.mu.Unlock()
	go server.Serve(ln) // returns http.ErrServerClosed on Close

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	// A shebang script works everywhere git runs it (Git for Windows runs "#!/bin/sh" scripts too).
	helper := filepath.Join(s.dir, "askpass.sh")
	if err := writeExecutable(helper, AskpassShellScript(s.exe)); err != nil {
		return nil, err
	}
	display := os.Getenv("DISPLAY")
	if display == "" {
		display = ":0"
	}
	env := map[string]string{
		"GIT_ASKPASS":         helper,
		"SSH_ASKPASS":         helper,
		"SSH_ASKPASS_REQUIRE": "force",
		"DISPLAY":             display,
		askpassPortEnv:        strconv.Itoa(ln.Addr().(*net.TCPAddr).Port),
		askpassTokenEnv:       s.token,
	}
	// Windows: git inside WSL (repositories on \\wsl.localhost\…) runs this one instead.
	if runtime.GOOS == "windows" {
		if exe, ok := git.WindowsToWSL("", s.exe); ok {
			wsl := filepath.Join(s.dir, "askpass-wsl.sh")
			if err := writeExecutable(wsl, AskpassWSLScript(exe, s.exe)); err != nil {
				return nil, err
			}
			env[git.AskpassWSLEnv] = wsl
		}
	}
	return env, nil
}

func writeExecutable(path, content string) error {
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return err
	}
	return os.Chmod(path, 0o755) // WriteFile keeps the mode of a file already there
}

// Request asks the window (op names the network command); ok is false when the user cancelled.
func (s *AskpassService) Request(prompt, op string) (string, bool) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", false
	}
	id := randomHex(16)
	p := &pendingPrompt{reply: make(chan *string, 1), op: op}
	p.timer = time.AfterFunc(askpassTimeout, func() { s.Answer(id, nil) })
	s.pending[id] = p
	s.mu.Unlock()

	c := ClassifyPrompt(prompt)
	s.emit(shared.AdarEvent{Type: shared.EventCredentialRequest, ID: id, Prompt: prompt, Kind: c.Kind, Secret: c.Secret})
	v := <-p.reply
	if v == nil {
		return "", false
	}
	return *v, true
}

// Answer gives the answer to a request; nil cancels it. Unknown ids are ignored.
func (s *AskpassService) Answer(id string, value *string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	if !ok {
		return
	}
	delete(s.pending, id)
	p.timer.Stop()
	if value == nil && p.op != "" {
		now := time.Now()
		for op, t := range s.cancelled {
			if now.Sub(t) > cancelTTL {
				delete(s.cancelled, op)
			}
		}
		s.cancelled[p.op] = now
	}
	p.reply <- value
}

// TakeCancelled reports, once, whether a prompt raised by the network command op was cancelled.
func (s *AskpassService) TakeCancelled(op string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.cancelled[op]
	delete(s.cancelled, op)
	return ok
}

// Close stops the server and cancels what is pending.
func (s *AskpassService) Close() error {
	s.mu.Lock()
	s.closed = true
	ids := make([]string, 0, len(s.pending))
	for id := range s.pending {
		ids = append(ids, id)
	}
	server := s.server
	s.server = nil
	s.mu.Unlock()
	for _, id := range ids {
		s.Answer(id, nil)
	}
	if server == nil {
		return nil
	}
	return server.Close()
}

type askpassRequest struct {
	Prompt string `json:"prompt"`
	Op     string `json:"op"`
}

type askpassReply struct {
	Value     *string `json:"value,omitempty"`
	Cancelled bool    `json:"cancelled,omitempty"`
	Error     string  `json:"error,omitempty"`
}

func (s *AskpassService) checkToken(got string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

func (s *AskpassService) serveHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, body askpassReply) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(body) // the helper exits 1 on anything it cannot read
	}
	if r.Method != http.MethodPost || r.URL.Path != "/askpass" || !s.checkToken(r.Header.Get(AskpassTokenHeader)) {
		reply(http.StatusForbidden, askpassReply{Error: "forbidden"})
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, askpassMaxBody+1))
	var req askpassRequest
	if err != nil || len(raw) > askpassMaxBody || json.Unmarshal(raw, &req) != nil {
		reply(http.StatusBadRequest, askpassReply{Error: "bad request"})
		return
	}
	if !askpassOpRe.MatchString(req.Op) {
		req.Op = ""
	}
	prompt := strings.TrimSpace(req.Prompt)
	if len(prompt) > 2000 {
		prompt = strings.ToValidUTF8(prompt[:2000], "")
	}
	if prompt == "" {
		prompt = "Credentials required"
	}
	v, ok := s.Request(prompt, req.Op)
	if !ok {
		reply(http.StatusOK, askpassReply{Cancelled: true})
		return
	}
	reply(http.StatusOK, askpassReply{Value: &v})
}

// AskpassClientMain is the helper: it asks the server for args[0] and prints the answer; 1 when cancelled.
func AskpassClientMain(args []string) int {
	port, token := os.Getenv(askpassPortEnv), os.Getenv(askpassTokenEnv)
	if port == "" || token == "" {
		return 1
	}
	var prompt string
	if len(args) > 0 {
		prompt = args[0]
	}
	body, _ := json.Marshal(askpassRequest{Prompt: prompt, Op: os.Getenv(AskpassOpEnv)}) // strings always marshal
	req, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+port+"/askpass", bytes.NewReader(body))
	if err != nil {
		return 1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(AskpassTokenHeader, token)
	client := &http.Client{Timeout: askpassTimeout + time.Minute}
	res, err := client.Do(req)
	if err != nil {
		return 1
	}
	defer res.Body.Close()
	var out askpassReply
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&out) != nil || out.Value == nil {
		return 1
	}
	if _, err := fmt.Fprintln(os.Stdout, *out.Value); err != nil {
		return 1
	}
	return 0
}
