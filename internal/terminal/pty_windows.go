package terminal

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsPTY struct {
	in, out          *os.File
	mu               sync.Mutex
	console, process windows.Handle
	done             chan struct{}
	code             int
}

func (p *windowsPTY) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *windowsPTY) Write(b []byte) (int, error) { return p.in.Write(b) }
func (p *windowsPTY) Foreground() string          { return "" }
func (p *windowsPTY) Resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.console == 0 {
		return os.ErrClosed
	}
	return windows.ResizePseudoConsole(p.console, windows.Coord{X: int16(cols), Y: int16(rows)})
}
func (p *windowsPTY) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.process == 0 {
		return nil
	}
	return windows.TerminateProcess(p.process, 1)
}
func (p *windowsPTY) Wait() (int, int) { <-p.done; p.out.Close(); return p.code, 0 }
func (p *windowsPTY) wait() {
	defer close(p.done)
	_, err := windows.WaitForSingleObject(p.process, windows.INFINITE)
	var code uint32
	p.mu.Lock()
	if err == nil && windows.GetExitCodeProcess(p.process, &code) == nil {
		p.code = int(code)
	}
	windows.CloseHandle(p.process)
	p.process = 0
	console := p.console
	p.console = 0
	p.mu.Unlock()
	p.in.Close()
	// The reader must still be draining the console while it closes.
	windows.ClosePseudoConsole(console)
}
func startPTY(file string, args []string, o StartOptions) (PTY, error) {
	path, e := exec.LookPath(file)
	if e != nil {
		return nil, e
	}
	exe, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	line, e := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args...)))
	if e != nil {
		return nil, e
	}
	dir, e := windows.UTF16PtrFromString(o.Dir)
	if e != nil {
		return nil, e
	}
	slices.SortFunc(o.Env, func(a, b string) int { return strings.Compare(strings.ToUpper(a), strings.ToUpper(b)) })
	env := utf16.Encode([]rune(strings.Join(o.Env, "\x00") + "\x00\x00"))
	in, writer, e := os.Pipe()
	if e != nil {
		return nil, e
	}
	defer in.Close()
	reader, out, e := os.Pipe()
	if e != nil {
		writer.Close()
		return nil, e
	}
	defer out.Close()
	p := &windowsPTY{in: writer, out: reader, done: make(chan struct{}), code: -1}
	started := false
	defer func() {
		if !started {
			reader.Close()
			writer.Close()
			if p.console != 0 {
				windows.ClosePseudoConsole(p.console)
			}
		}
	}()
	if e = windows.CreatePseudoConsole(windows.Coord{X: int16(o.Cols), Y: int16(o.Rows)}, windows.Handle(in.Fd()), windows.Handle(out.Fd()), 0, &p.console); e != nil {
		return nil, e
	}
	attrs, e := windows.NewProcThreadAttributeList(1)
	if e != nil {
		return nil, e
	}
	defer attrs.Delete()
	// Unlike most attributes the console handle is passed by value.
	update := windows.NewLazySystemDLL("kernel32.dll").NewProc("UpdateProcThreadAttribute")
	ok, _, err := update.Call(uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(p.console), unsafe.Sizeof(p.console), 0, 0)
	if ok == 0 {
		return nil, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if e = windows.CreateProcess(exe, line, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, &env[0], dir, &si.StartupInfo, &pi); e != nil {
		return nil, e
	}
	windows.CloseHandle(pi.Thread)
	p.process = pi.Process
	started = true
	go p.wait()
	return p, nil
}
