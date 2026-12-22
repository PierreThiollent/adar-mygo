package backend

import (
	"encoding/base64"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	gitrun "github.com/PierreThiollent/adar-mygo/internal/git"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/PierreThiollent/adar-mygo/internal/system"
)

// TestMain lets the test binary play the askpass helper, as Adar's main does.
func TestMain(m *testing.M) {
	if os.Getenv(system.AskpassEnv) == "1" {
		os.Exit(system.AskpassClientMain(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestAskpassThroughGit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var auth, prompts []string
	answers := map[shared.CredentialKind]string{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auth = append(auth, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("WWW-Authenticate", `Basic realm="adar-test"`)
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte("auth required"))
	})}
	go server.Serve(ln)
	defer server.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	url := "http://" + ln.Addr().String() + "/private/repo.git"

	var b *Backend
	b = New(Options{UserDataDir: tempDir(t), AppVersion: "test", Platform: fakePlatform{}, AskpassExe: exe, Emit: func(e shared.AdarEvent) {
		if e.Type != shared.EventCredentialRequest {
			return
		}
		mu.Lock()
		prompts = append(prompts, string(e.Kind)+":"+e.Prompt)
		v, ok := answers[e.Kind]
		mu.Unlock()
		go func() {
			time.Sleep(10 * time.Millisecond)
			if ok {
				b.AnswerCredentialRequest(e.ID, &v)
			} else {
				b.AnswerCredentialRequest(e.ID, nil)
			}
		}()
	}})
	defer b.Close()
	cwd := tempDir(t)

	answers = map[shared.CredentialKind]string{shared.CredentialUsername: "qa-user", shared.CredentialPassword: "qa-pass"}
	_, err = b.gitNetwork(cwd, []string{"ls-remote", url}, "", gitrun.RunOptions{})
	if codeOf(err) != shared.CodeAuthFailed || !strings.Contains(err.Error(), "Authentication failed for 127.0.0.1:") {
		t.Errorf("wrong credentials: %v", err)
	}
	mu.Lock()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("qa-user:qa-pass"))
	found := false
	for _, a := range auth {
		found = found || a == want
	}
	if !found {
		t.Errorf("auth %q", auth)
	}
	if len(prompts) < 2 || prompts[0] != "username:Username for 'http://127.0.0.1:"+strconv.Itoa(port)+"':" ||
		!regexp.MustCompile(`^password:Password for 'http://qa-user@127\.0\.0\.1:\d+':$`).MatchString(prompts[1]) {
		t.Errorf("prompts %q", prompts)
	}
	asked := len(prompts)
	mu.Unlock()
	// A clone asks too, though it has no repository yet.
	if _, err := b.CloneRepo(url, cwd, shared.CloneOptions{DirName: "private"}); codeOf(err) != shared.CodeAuthFailed {
		t.Errorf("clone: %v", err)
	}
	mu.Lock()
	if len(prompts) == asked {
		t.Error("the clone asked for nothing")
	}
	answers = map[shared.CredentialKind]string{}
	mu.Unlock()

	_, err = b.gitNetwork(cwd, []string{"ls-remote", url}, "", gitrun.RunOptions{AllowFailure: true})
	if codeOf(err) != shared.CodeCancelled {
		t.Errorf("cancelled: %v", err)
	}
}
