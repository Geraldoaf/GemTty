package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/creack/pty"
)

const cwdProbeInterval = 250 * time.Millisecond

type localSession struct {
	ptmx       *os.File
	cmd        *exec.Cmd
	name       string
	initialDir string

	dirMu        sync.Mutex
	cachedDir    string
	lastDirRead  time.Time
	cachedProc   string
	lastProcRead time.Time
}

func newLocalSession(rows, cols int, shell, workDir string) (*localSession, error) {
	if shell == "" {
		shell = os.Getenv("SHELL")
	}
	if shell == "" {
		shell = "/bin/bash"
	}

	initialDir := ""
	if workDir != "" {
		if info, err := os.Stat(workDir); err == nil && info.IsDir() {
			initialDir = filepath.Clean(workDir)
		}
	}
	if initialDir == "" {
		if wd, err := os.Getwd(); err == nil && wd != "" {
			initialDir = filepath.Clean(wd)
		}
	}

	cmd := exec.Command(shell)
	if initialDir != "" {
		cmd.Dir = initialDir
	}
	env := make([]string, 0, len(os.Environ())+2)
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "GESH_ACTIVE=") {
			continue
		}
		env = append(env, e)
	}
	cmd.Env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		return nil, err
	}

	// Evita processos zumbis quando o shell encerrar
	go func() {
		_ = cmd.Wait()
	}()

	return &localSession{
		ptmx:       ptmx,
		cmd:        cmd,
		name:       "Local (" + shell + ")",
		initialDir: initialDir,
		cachedDir:  initialDir,
	}, nil
}

func (session *localSession) Read(buf []byte) (int, error)  { return session.ptmx.Read(buf) }
func (session *localSession) Write(buf []byte) (int, error) { return session.ptmx.Write(buf) }
func (session *localSession) Title() string { return session.name }

func (session *localSession) ForegroundProcess() string {
	session.dirMu.Lock()
	defer session.dirMu.Unlock()

	if time.Since(session.lastProcRead) < cwdProbeInterval {
		return session.cachedProc
	}
	session.lastProcRead = time.Now()
	session.cachedProc = ""

	if session.ptmx == nil || session.cmd == nil || session.cmd.Process == nil {
		return ""
	}
	var pgrp int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, session.ptmx.Fd(), syscall.TIOCGPGRP, uintptr(unsafe.Pointer(&pgrp)))
	if errno != 0 || pgrp <= 0 || int(pgrp) == session.cmd.Process.Pid {
		return ""
	}
	comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pgrp))
	if err != nil {
		return ""
	}
	session.cachedProc = strings.TrimSpace(string(comm))
	return session.cachedProc
}

func (session *localSession) WorkingDir() string {
	session.dirMu.Lock()
	defer session.dirMu.Unlock()

	if session.cachedDir != "" && time.Since(session.lastDirRead) < cwdProbeInterval {
		return session.cachedDir
	}

	session.lastDirRead = time.Now()
	if session.cmd != nil && session.cmd.Process != nil {
		procCwd := fmt.Sprintf("/proc/%d/cwd", session.cmd.Process.Pid)
		if targetDir, err := os.Readlink(procCwd); err == nil && targetDir != "" {
			session.cachedDir = filepath.Clean(targetDir)
			return session.cachedDir
		}
	}

	if session.cachedDir != "" {
		return session.cachedDir
	}
	return session.initialDir
}

func (session *localSession) Resize(rows, cols int) error {
	return pty.Setsize(session.ptmx, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
}

func (session *localSession) Close() error {
	if session.cmd.Process != nil {
		_ = session.cmd.Process.Kill()
	}
	return session.ptmx.Close()
}
