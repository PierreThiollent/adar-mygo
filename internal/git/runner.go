package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// RunOptions tune RunGit.
type RunOptions struct {
	// Dir is the working directory; required unless the command needs no repository (clone, version).
	Dir string
	// Input is written to git's stdin, which is then closed.
	Input []byte
	// Env are variables set over the base environment ("" unsets one).
	Env map[string]string
	// OKCodes are the exit codes taken for success (0 when empty).
	OKCodes []int
	// AllowFailure never makes a non-zero exit an error: the caller reads Result.Code.
	AllowFailure bool
	// Timeout kills git after this long (2 minutes when 0; network operations pass more, or a negative value
	// for none).
	Timeout time.Duration
	// OnProgress hears each progress line git writes to stderr (\r or \n terminated).
	OnProgress func(line string)
	// MaxBuffer is the most stdout kept (256 MB when 0); beyond it git is killed and Result.Truncated set.
	MaxBuffer int
}

// Result is what a git run printed and how it ended.
type Result struct {
	Stdout    string
	Stderr    string
	Code      int
	Truncated bool
}

// gitEnv are the variables every git run gets: stable, English, non-interactive output, never an editor.
var gitEnv = map[string]string{
	"LC_ALL":              "C",
	"LANG":                "C",
	"LANGUAGE":            "C",
	"GIT_PAGER":           "cat",
	"PAGER":               "cat",
	"GIT_EDITOR":          "true",
	"GIT_MERGE_AUTOEDIT":  "no",
	"GIT_TERMINAL_PROMPT": "0",
}

// globalFlags go before every command.
var globalFlags = []string{"-c", "core.quotepath=false", "-c", "color.ui=false", "-c", "core.pager=cat", "-c", "advice.detachedHead=false"}

var (
	executableMu sync.RWMutex
	executable   = "git"
)

// SetExecutable sets the git program Adar runs.
func SetExecutable(path string) {
	executableMu.Lock()
	defer executableMu.Unlock()
	executable = path
}

// Executable is the git program Adar runs.
func Executable() string {
	executableMu.RLock()
	defer executableMu.RUnlock()
	return executable
}

// BaseEnv is the environment of a git run: this process's, with Adar's variables and extra over it ("" unsets).
func BaseEnv(extra map[string]string) []string {
	env := environment()
	for k, v := range gitEnv {
		env[k] = v
	}
	for k, v := range extra {
		if v == "" {
			delete(env, k)
		} else {
			env[k] = v
		}
	}
	out := environ(env)
	slices.Sort(out)
	return out
}

// progressWriter keeps git's stderr and passes its progress lines on.
type progressWriter struct {
	buf      bytes.Buffer
	pending  string
	progress func(string)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.buf.Write(p)
	if w.buf.Len() > 1_000_000 {
		tail := w.buf.Bytes()[w.buf.Len()-500_000:]
		w.buf = *bytes.NewBuffer(append([]byte(nil), tail...))
	}
	if w.progress != nil {
		w.pending += string(p)
		parts := strings.FieldsFunc(w.pending, func(r rune) bool { return r == '\r' || r == '\n' })
		ended := strings.HasSuffix(w.pending, "\r") || strings.HasSuffix(w.pending, "\n")
		w.pending = ""
		if !ended && len(parts) > 0 {
			w.pending = parts[len(parts)-1]
			parts = parts[:len(parts)-1]
		}
		for _, line := range parts {
			if line = strings.TrimSpace(line); line != "" {
				w.progress(line)
			}
		}
	}
	return len(p), nil
}

// limitWriter keeps at most max bytes and reports going past them.
type limitWriter struct {
	buf      bytes.Buffer
	max      int
	overflow func()
	over     bool
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.over {
		return len(p), nil
	}
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		w.overflow()
		return len(p), nil
	}
	return w.buf.Write(p)
}

// RunGit runs git with an argument array (never a shell) in a stable, English, non-interactive environment. A
// failure is a *shared.AdarError; a missing working directory is CodeNotFound, not CodeGitNotInstalled. In a repository
// inside WSL (Windows) the distribution's own git runs, with its login shell's PATH and SSH agent.
func RunGit(ctx context.Context, args []string, opts RunOptions) (Result, error) {
	display := CommandDisplay(args)
	if opts.Dir != "" && !isDir(opts.Dir) {
		return Result{}, notFound(opts.Dir, display)
	}
	loc, inWSL := WSLTarget(opts.Dir, currentOS)
	var login *WSLLoginEnv
	if inWSL {
		// Before the timeout starts: the first command may start WSL.
		login = wslLoginEnv(ctx, loc.Distro)
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	maxBuffer := opts.MaxBuffer
	if maxBuffer == 0 {
		maxBuffer = 256 << 20
	}
	fullArgs := append(slices.Clone(globalFlags), args...)
	var cmd *exec.Cmd
	if inWSL {
		var err error
		if cmd, err = wslCommand(ctx, loc, fullArgs, opts.Env, login); err != nil {
			return Result{}, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: err.Error(), Code: shared.CodeInvalidArgument, Command: display}}
		}
	} else {
		cmd = exec.CommandContext(ctx, Executable(), fullArgs...)
		cmd.Dir = opts.Dir
		cmd.Env = BaseEnv(opts.Env)
		hideWindow(cmd)
	}
	stderr := &progressWriter{progress: opts.OnProgress}
	stdout := &limitWriter{max: maxBuffer}
	stdout.overflow = func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if opts.Input != nil {
		cmd.Stdin = bytes.NewReader(opts.Input)
	}
	err := cmd.Run()
	res := Result{Stdout: stdout.buf.String(), Stderr: stderr.buf.String(), Truncated: stdout.over}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		res.Code = exit.ExitCode()
		if res.Code < 0 {
			res.Code = 128
		}
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return res, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: fmt.Sprintf("git timed out after %ds", int(timeout.Round(time.Second)/time.Second)), Code: shared.CodeGitFailed, Command: display, Stderr: res.Stderr}}
	case errors.Is(ctx.Err(), context.Canceled):
		return res, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Cancelled", Code: shared.CodeCancelled, Command: display}}
	case inWSL && (errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)):
		return res, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "WSL is not installed, so Adar cannot run git in " + loc.Distro + ". Install WSL (wsl --install) and restart Adar.", Code: shared.CodeGitNotInstalled, Command: display}}
	default:
		return res, spawnError(err, display, opts.Dir)
	}
	if ctx.Err() != nil && !res.Truncated {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return res, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: fmt.Sprintf("git timed out after %ds", int(timeout.Round(time.Second)/time.Second)), Code: shared.CodeGitFailed, Command: display, Stderr: res.Stderr}}
		}
		return res, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Cancelled", Code: shared.CodeCancelled, Command: display}}
	}
	if inWSL && res.Code != 0 && !res.Truncated {
		// wsl.exe's own failures (the distribution, git itself missing) are never git's answer.
		if failure := WSLFailure(loc.Distro, int64(res.Code), res.Stderr, res.Stdout[:min(len(res.Stdout), 4000)]); failure != nil {
			failure.Command, failure.Stderr = display, strings.TrimSpace(res.Stderr)
			return res, &shared.AdarError{AdarErrorPayload: *failure}
		}
	}
	if res.Truncated && !opts.AllowFailure {
		// Truncation is reported, not fatal: callers decide (a diff too large).
		return res, nil
	}
	ok := slices.Contains(opts.OKCodes, res.Code) || len(opts.OKCodes) == 0 && res.Code == 0
	if opts.AllowFailure || ok {
		return res, nil
	}
	return res, GitError(display, res)
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func notFound(dir, command string) *shared.AdarError {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Repository folder not found: " + dir, Code: shared.CodeNotFound, Command: command}}
}

func spawnError(err error, command, dir string) *shared.AdarError {
	if dir != "" && !isDir(dir) {
		return notFound(dir, command)
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		hint := "e.g. from git-scm.com"
		if runtime.GOOS == "darwin" {
			hint = "e.g. `xcode-select --install` or `brew install git`"
		}
		return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Git was not found. Install Git (" + hint + ") and restart Adar.", Code: shared.CodeGitNotInstalled, Command: command}}
	}
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: err.Error(), Code: shared.CodeUnknown, Command: command}}
}

var (
	authRe     = regexp.MustCompile(`authentication failed|could not read username|could not read password|permission denied \(publickey|terminal prompts disabled|invalid username or password|access denied|403 forbidden|returned error: 403|host key verification failed|repository not found`)
	networkRe  = regexp.MustCompile(`could not resolve host|unable to access|connection timed out|connection refused|network is unreachable|failed to connect|operation timed out|ssl certificate|ssl_(?:connect|error|read|write)|ssl routines|ssl protocol|ssl: (?:no|certificate|unable)|gnutls_|schannel:|certificate verification failed`)
	notRepoRe  = regexp.MustCompile(`not a git repository`)
	dirtyRe    = regexp.MustCompile(`would be overwritten|commit your changes or stash them|please move or remove them|you have unstaged changes|your local changes`)
	conflictRe = regexp.MustCompile(`conflict`)
)

// ClassifyGitError tells what kind of failure git's stderr describes (a dirty worktree before a conflict).
func ClassifyGitError(stderr string) shared.AdarErrorCode {
	s := strings.ToLower(stderr)
	switch {
	case authRe.MatchString(s):
		return shared.CodeAuthFailed
	// Not a bare "ssl": file names such as src/ssl.ts appear in dirty-worktree refusals.
	case networkRe.MatchString(s):
		return shared.CodeNetwork
	case notRepoRe.MatchString(s):
		return shared.CodeNotARepo
	// Dirty-worktree refusals list file names, which may contain "conflict": test them first.
	case dirtyRe.MatchString(s):
		return shared.CodeDirtyWorktree
	case conflictRe.MatchString(s):
		return shared.CodeConflict
	}
	return shared.CodeGitFailed
}

// GitError turns a failed run into an error with a message in plain language, keeping git's stderr.
func GitError(command string, r Result) *shared.AdarError {
	stderr := strings.TrimSpace(r.Stderr)
	output := stderr + "\n" + head(r.Stdout, 2000)
	code := ClassifyGitError(output)
	message, ok := FriendlyMessage(code, output)
	if !ok {
		if message, ok = SummarizeGitOutput(r.Stderr, false); !ok {
			if message, ok = SummarizeGitOutput(head(r.Stdout, 4000), true); !ok {
				message = fmt.Sprintf("git exited with code %d", r.Code)
			}
		}
	}
	if stderr == "" {
		stderr = head(strings.TrimSpace(r.Stdout), 4000)
	}
	exit := r.Code
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: DedupeSentences(message), Code: code, Command: command, Stderr: stderr, ExitCode: &exit}}
}

func head(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

var prefixRe = regexp.MustCompile(`(?i)^(?:(?:fatal|error|warning):\s*)+`)

// StripGitPrefix removes the "error:" and "fatal:" prefixes of a line.
func StripGitPrefix(line string) string {
	return strings.TrimSpace(prefixRe.ReplaceAllString(strings.TrimSpace(line), ""))
}

// listFiles is "a", "a, b", "a, b, c, d" or "a, b, c and 5 more".
func listFiles(files []string) string {
	if len(files) <= 4 {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(files[:3], ", "), len(files)-3)
}

// itemsBelow are the indented entries git lists under lines[index]: a tab-indented path per line, or one
// space-indented line of paths (merge-ort's index check).
func itemsBelow(lines []string, index int) []string {
	var items []string
	for _, l := range lines[index+1:] {
		if l == "" || (l[0] != ' ' && l[0] != '\t') || strings.TrimSpace(l) == "" {
			break
		}
		if l[0] == '\t' {
			items = append(items, strings.TrimSpace(l))
		} else {
			items = append(items, strings.Fields(l)...)
		}
	}
	return items
}

// filesAfter are the entries under the first line of output matching header.
func filesAfter(output string, header *regexp.Regexp) []string {
	lines := strings.Split(output, "\n")
	for i, l := range lines {
		if header.MatchString(l) {
			return itemsBelow(lines, i)
		}
	}
	return nil
}

var (
	hintRe       = regexp.MustCompile(`(?i)^\s*hint:`)
	errorLineRe  = regexp.MustCompile(`(?i)^\s*(fatal|error):`)
	trailColonRe = regexp.MustCompile(`\s*:$`)
)

// SummarizeGitOutput picks the line of git's output that says what happened, with the entries listed under it;
// ok is false when there is none. The first error line wins, else the first unindented line (the last with
// preferLast, which sums up status-like output).
func SummarizeGitOutput(text string, preferLast bool) (string, bool) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	var candidates, plain []int
	for i, l := range lines {
		if strings.TrimSpace(l) != "" && !hintRe.MatchString(l) {
			candidates = append(candidates, i)
			if l[0] != ' ' && l[0] != '\t' {
				plain = append(plain, i)
			}
		}
	}
	if len(candidates) == 0 {
		return "", false
	}
	main := -1
	for _, i := range candidates {
		if errorLineRe.MatchString(lines[i]) {
			main = i
			break
		}
	}
	switch {
	case main >= 0:
	case len(plain) > 0 && preferLast:
		main = plain[len(plain)-1]
	case len(plain) > 0:
		main = plain[0]
	default:
		main = candidates[0]
	}
	message := StripGitPrefix(lines[main])
	if strings.HasSuffix(message, ":") {
		items := itemsBelow(lines, main)
		message = trailColonRe.ReplaceAllString(message, "")
		if len(items) > 0 {
			message += ": " + listFiles(items)
		}
	}
	return message, message != ""
}

var sentenceEndRe = regexp.MustCompile(`[\s.:!?]+$`)

// DedupeSentences removes sentences that repeat an earlier one (ignoring git's prefixes, case and the final
// punctuation).
func DedupeSentences(text string) string {
	// Sentences end at . ! or ? followed by blanks, which are kept as separators.
	var sentences, seps []string
	start := 0
	for i := 0; i < len(text); i++ {
		if (text[i] == '.' || text[i] == '!' || text[i] == '?') && i+1 < len(text) && isSpace(text[i+1]) {
			j := i + 1
			for j < len(text) && isSpace(text[j]) {
				j++
			}
			sentences = append(sentences, text[start:i+1])
			seps = append(seps, text[i+1:j])
			start = j
			i = j - 1
		}
	}
	sentences = append(sentences, text[start:])
	seen := map[string]bool{}
	var out strings.Builder
	for i, s := range sentences {
		key := strings.ToLower(sentenceEndRe.ReplaceAllString(StripGitPrefix(s), ""))
		if key != "" && seen[key] {
			continue
		}
		if key != "" {
			seen[key] = true
		}
		if out.Len() > 0 {
			sep := " "
			if i > 0 {
				sep = seps[i-1]
			}
			out.WriteString(sep)
		}
		out.WriteString(s)
	}
	return strings.TrimSpace(out.String())
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

var (
	localChangesRe  = regexp.MustCompile(`(?i)your local changes (?:to the following files )?would be overwritten by (\w[\w-]*)`)
	localHeaderRe   = regexp.MustCompile(`(?i)your local changes to the following files would be overwritten`)
	untrackedRe     = regexp.MustCompile(`(?i)the following untracked working tree files would be (overwritten|removed) by (\w[\w-]*)`)
	untrackedHdrRe  = regexp.MustCompile(`(?i)untracked working tree files would be`)
	unstagedRe      = regexp.MustCompile(`(?i)you have unstaged changes|commit your changes or stash them`)
	publickeyRe     = regexp.MustCompile(`(?i)permission denied \(publickey`)
	hostKeyRe       = regexp.MustCompile(`(?i)host key verification failed`)
	repoNotFoundRe  = regexp.MustCompile(`(?i)repository not found`)
	authHostRe      = regexp.MustCompile(`(?i)for '(?:https?://)?(?:[^@'/]+@)?([^/']+)`)
	noCredentialsRe = regexp.MustCompile(`(?i)could not read (username|password)|terminal prompts disabled`)
	badPasswordRe   = regexp.MustCompile(`(?i)authentication failed|invalid username or password`)
	deniedRe        = regexp.MustCompile(`(?i)403|access denied`)
	resolveHostRe   = regexp.MustCompile(`(?i)could not resolve host:?\s*([^\s'"]+)`)
	connectRe       = regexp.MustCompile(`(?i)connection refused|failed to connect|network is unreachable|timed out`)
	unableAccessRe  = regexp.MustCompile(`(?i)unable to access '([^']+)'`)
	lockRe          = regexp.MustCompile(`(?i)unable to create '([^']+\.lock)': file exists`)
	identityRe      = regexp.MustCompile(`(?i)please tell me who you are|unable to auto-detect email address|empty ident name`)
	signRe          = regexp.MustCompile(`(?i)gpg failed to sign|error: cannot run gpg|failed to write commit object.*sign|ssh-keygen.*sign`)
	noSuchRefRe     = regexp.MustCompile(`(?i)no such ref was fetched`)
	rejectedRe      = regexp.MustCompile(`(?i)\[rejected\]|\(fetch first\)|non-fast-forward`)
	failedPushRe    = regexp.MustCompile(`(?i)failed to push`)
	remoteRejectRe  = regexp.MustCompile(`(?i)\[remote rejected\]|pre-receive hook declined|protected branch`)
	remoteWhyRe     = regexp.MustCompile(`(?i)\[remote rejected\][^(]*\(([^)]+)\)`)
	pathSepRe       = regexp.MustCompile(`[\\/]`)
)

// FriendlyMessage explains a common failure in plain language (git's own text stays in Stderr); ok is false when
// git's first error line already says it best.
func FriendlyMessage(code shared.AdarErrorCode, output string) (string, bool) {
	s := output
	switch code {
	case shared.CodeDirtyWorktree:
		if m := localChangesRe.FindStringSubmatch(s); m != nil {
			what := "Your local changes"
			if files := filesAfter(s, localHeaderRe); len(files) > 0 {
				what = "Your local changes to " + listFiles(files)
			}
			return what + " would be overwritten by " + m[1] + ". Commit, stash or discard them first.", true
		}
		if m := untrackedRe.FindStringSubmatch(s); m != nil {
			files := filesAfter(s, untrackedHdrRe)
			what, them := "Untracked files", "them"
			switch len(files) {
			case 0:
			case 1:
				what, them = "Untracked file "+listFiles(files), "it"
			default:
				what = "Untracked files " + listFiles(files)
			}
			return what + " would be " + strings.ToLower(m[1]) + " by " + m[2] + ". Move or remove " + them + " first.", true
		}
		if unstagedRe.MatchString(s) {
			return "You have uncommitted changes. Commit or stash them first.", true
		}
	case shared.CodeAuthFailed:
		switch {
		case publickeyRe.MatchString(s):
			return "SSH authentication failed (publickey). Check that your SSH key is added to your account and loaded in ssh-agent.", true
		case hostKeyRe.MatchString(s):
			return "SSH host key verification failed. Connect to this host once from a terminal to trust its key.", true
		case repoNotFoundRe.MatchString(s):
			return "Repository not found, or you do not have access to it.", true
		}
		host := ""
		if m := authHostRe.FindStringSubmatch(s); m != nil {
			host = m[1]
		}
		switch {
		case noCredentialsRe.MatchString(s):
			return "Authentication required" + ifSet(" for ", host) + ": no credentials were provided.", true
		case badPasswordRe.MatchString(s):
			return "Authentication failed" + ifSet(" for ", host) + ". Check your username and password or access token.", true
		case deniedRe.MatchString(s):
			return "Access denied" + ifSet(" by ", host) + ": you do not have permission for this repository.", true
		}
	case shared.CodeNetwork:
		if m := resolveHostRe.FindStringSubmatch(s); m != nil {
			return "Could not reach " + strings.TrimRight(m[1], ".:") + ". Check your network connection.", true
		}
		if connectRe.MatchString(s) {
			where := "the remote"
			if m := unableAccessRe.FindStringSubmatch(s); m != nil {
				where = strings.TrimSuffix(m[1], "/")
			}
			return "Could not connect to " + where + ". Check your network connection.", true
		}
	case shared.CodeGitFailed:
		switch {
		case lockRe.MatchString(s):
			parts := pathSepRe.Split(lockRe.FindStringSubmatch(s)[1], -1)
			return "Another Git process seems to be running in this repository (" + strings.Join(parts[max(0, len(parts)-2):], "/") + " exists). If none is running, delete that file and try again.", true
		case identityRe.MatchString(s):
			return "Git needs your name and email to commit: set your identity (user.name and user.email) first.", true
		case signRe.MatchString(s):
			return "Signing the commit failed. Check your GPG / SSH signing setup, or disable commit.gpgsign for this repository.", true
		case noSuchRefRe.MatchString(s):
			return "The upstream branch no longer exists on the remote. Choose another upstream or push the branch again.", true
		case rejectedRe.MatchString(s) && failedPushRe.MatchString(s):
			return "Push rejected: the remote branch has commits you do not have. Pull first, or force push.", true
		case remoteRejectRe.MatchString(s):
			why := ""
			if m := remoteWhyRe.FindStringSubmatch(s); m != nil {
				why = ": " + m[1]
			}
			return "The remote rejected the push" + why + ".", true
		}
	}
	return "", false
}

func ifSet(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

var credentialsRe = regexp.MustCompile(`(?i)(https?://)([^/@\s]+)@`)

// CommandDisplay shows a git command line with the credentials of URLs hidden.
func CommandDisplay(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = credentialsRe.ReplaceAllString(a, "${1}***@")
	}
	return "git " + strings.Join(out, " ")
}

var percentRe = regexp.MustCompile(`(\d{1,3})%`)

// ParseProgressPercent reads the percentage of a progress line ("Receiving objects:  45% (450/1000)").
func ParseProgressPercent(line string) (int, bool) {
	m := percentRe.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1]) // at most three digits
	return min(100, n), true
}
