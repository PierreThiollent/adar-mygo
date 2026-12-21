package terminal

import (
	"encoding/json"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type session struct {
	info                             shared.TerminalInfo
	proc                             PTY
	shell, launcher, replay, pending string
	scan                             *shared.ScanState
	run                              shared.RunState
	lastInput                        time.Time
	attached, closing, starting      bool
	unacked                          int
	resume                           *sync.Cond
	timer                            *time.Timer
}

func missingSession() error {
	return terminalError(shared.CodeNotFound, "Terminal is no longer running")
}
func (m *Manager) emit(e shared.AdarEvent) {
	if m.deps.Emit != nil {
		m.deps.Emit(e)
	}
}
func (m *Manager) changed(i shared.TerminalInfo) {
	m.emit(shared.AdarEvent{Type: shared.EventTerminalInfo, Info: &i})
}
func (m *Manager) hooks(env map[string]string) error {
	dir := filepath.Join(m.deps.UserDataDir, "terminal")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	file := filepath.Join(dir, "claude-hooks.json")
	if m.signals == "" {
		data, e := json.Marshal(ClaudeHooks())
		if e != nil {
			return e
		}
		if e = writePrivate(file, data); e != nil {
			return e
		}
		p := filepath.Join(dir, "signals")
		if e = writePrivate(p, nil); e != nil {
			return e
		}
		m.signals = p
	}
	env["ADAR_SIGNALS"] = m.signals
	env["ADAR_CLAUDE_SETTINGS"] = file
	return nil
}
func (s *session) setRun(run shared.RunState) bool {
	if run == s.run {
		return false
	}
	s.run = run
	s.info.Message = run.Message
	s.info.State = nil
	if run.State != "" {
		s.info.State = &run.State
	}
	return true
}
func (s *session) refresh() bool {
	name := s.proc.Foreground()
	if name == "" {
		return false
	}
	name = strings.TrimPrefix(filepath.Base(name), "-")
	busy := name != s.shell
	if s.starting && !busy {
		return false
	}
	s.starting = false
	if s.info.Process == name && s.info.Busy == busy {
		return false
	}
	s.info.Process = name
	s.info.Busy = busy
	if !busy {
		if s.run.By == "agent" {
			s.setRun(shared.IdleRun)
		}
		s.info.Name = s.launcher
		s.info.Reminders = nil
	}
	return true
}
func (s *session) signal(sig shared.TerminalSignal, bell time.Duration) {
	switch sig.Kind {
	case "title":
		s.info.Title = sig.Title
	case "cwd":
		if filepath.IsAbs(sig.Cwd) {
			s.info.Cwd = sig.Cwd
		}
	case "command":
		s.info.Command = sig.Command
		s.info.Title = ""
		if sig.Command != "" {
			s.launcher = ""
			s.info.Name = shared.AgentNames[shared.AgentOfCommand(sig.Command)]
		} else {
			s.refresh()
		}
	case "reminders":
		var list []shared.TerminalReminder
		now := time.Now().UnixMilli()
		for _, r := range sig.Reminders {
			v := shared.TerminalReminder{ReminderSeen: r, Since: now}
			for _, old := range s.info.Reminders {
				if old.ReminderSeen == r {
					v = old
					break
				}
			}
			list = append(list, v)
		}
		s.info.Reminders = list
	default:
		if sig.Kind == "attention" && sig.Message == "" && time.Since(s.lastInput) < bell {
			return
		}
		if sig.Kind == "agent" {
			if sig.What == "idle" {
				s.starting = false
			} else if s.info.Name == "" {
				s.info.Name = shared.AgentNames[shared.AgentOfCommand(sig.App)]
			}
		}
		s.setRun(shared.AfterSignal(s.run, sig))
	}
}
func (m *Manager) poll() {
	t := time.NewTicker(1500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-m.done:
			return
		case <-t.C:
			m.ReadSignalsNow()
			var updates []shared.TerminalInfo
			m.mu.Lock()
			for _, s := range m.sessions {
				if s.refresh() {
					updates = append(updates, s.info)
				}
			}
			m.mu.Unlock()
			for _, v := range updates {
				m.changed(v)
			}
		}
	}
}
func (m *Manager) flush(s *session) {
	m.mu.Lock()
	data := s.pending
	s.pending = ""
	s.timer = nil
	s.unacked += len(data)
	m.mu.Unlock()
	if data != "" {
		m.emit(shared.AdarEvent{Type: shared.EventTerminalData, ID: s.info.ID, Data: data})
	}
}
func (m *Manager) read(s *session) {
	buf := make([]byte, 32768)
	for {
		n, e := s.proc.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])
			m.mu.Lock()
			s.replay += chunk
			if len(s.replay) > 400000 {
				s.replay = s.replay[len(s.replay)-300000:]
				for len(s.replay) > 0 && !utf8.RuneStart(s.replay[0]) {
					s.replay = s.replay[1:]
				}
			}
			var updates []shared.TerminalInfo
			for _, sig := range shared.ScanOutput(s.scan, chunk) {
				s.signal(sig, m.deps.TypingBell)
				updates = append(updates, s.info)
			}
			if s.attached {
				s.pending += chunk
				if s.timer == nil {
					s.timer = time.AfterFunc(m.deps.FlushDelay, func() { m.flush(s) })
				}
			}
			flush := len(s.pending) >= 64000 && s.timer.Stop()
			m.mu.Unlock()
			for _, i := range updates {
				m.changed(i)
			}
			if flush {
				m.flush(s)
			}
			m.mu.Lock()
			for !s.closing && s.unacked > 1500000 {
				s.resume.Wait()
			}
			m.mu.Unlock()
		}
		if e != nil {
			break
		}
	}
	code, signal := s.proc.Wait()
	m.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
	}
	delete(m.sessions, s.info.ID)
	m.mu.Unlock()
	m.flush(s)
	m.emit(shared.AdarEvent{Type: shared.EventTerminalExit, ID: s.info.ID, Code: &code, Signal: &signal})
}
