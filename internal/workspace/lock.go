//go:build unix

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// ErrServeAlreadyLocked indicates another `dop serve` instance already holds the lock for this workspace.
var ErrServeAlreadyLocked = errors.New("workspace is already served by another dop serve instance")

// LockInfo describes the active `dop serve` process holding the workspace lock.
type LockInfo struct {
	PID       int       `json:"pid"`
	Addr      string    `json:"addr"`
	Workspace string    `json:"workspace"`
	StartedAt time.Time `json:"started_at"`
}

// ServeLock represents an exclusive OS-level file lock preventing multiple `dop serve`
// processes from serving the same workspace simultaneously.
type ServeLock struct {
	file *os.File
	path string
	info LockInfo
}

// AcquireServeLock acquires an exclusive non-blocking flock on <workspace>/serve.lock.
func (w *Workspace) AcquireServeLock(addr string) (*ServeLock, error) {
	if err := w.Ensure(); err != nil {
		return nil, err
	}

	lockPath := w.LockPath()
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open serve lock file %s: %w", lockPath, err)
	}

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		// Read existing holder info to give an informative error message.
		existing := readLockInfo(lockPath)
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			if existing != nil && existing.PID > 0 {
				return nil, fmt.Errorf("%w (pid=%d, addr=%s, started=%s, lock=%s)",
					ErrServeAlreadyLocked,
					existing.PID,
					existing.Addr,
					existing.StartedAt.Format(time.RFC3339),
					lockPath,
				)
			}
			return nil, fmt.Errorf("%w (lock=%s)", ErrServeAlreadyLocked, lockPath)
		}
		return nil, fmt.Errorf("acquire flock on %s: %w", lockPath, err)
	}

	info := LockInfo{
		PID:       os.Getpid(),
		Addr:      addr,
		Workspace: w.Root,
		StartedAt: time.Now().UTC(),
	}
	payload, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		return nil, fmt.Errorf("marshal lock info: %w", err)
	}

	if err := f.Truncate(0); err != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		return nil, fmt.Errorf("truncate lock file: %w", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		return nil, fmt.Errorf("seek lock file: %w", err)
	}
	if _, err := f.Write(append(payload, '\n')); err != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		return nil, fmt.Errorf("write lock info: %w", err)
	}
	_ = f.Sync()

	return &ServeLock{
		file: f,
		path: lockPath,
		info: info,
	}, nil
}

// Info returns the lock metadata for this holder.
func (l *ServeLock) Info() LockInfo {
	return l.info
}

// Release unlocks and closes the lock file.
func (l *ServeLock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	_ = f.Truncate(0)
	unlockErr := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	closeErr := f.Close()
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}

func readLockInfo(path string) *LockInfo {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	var info LockInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil
	}
	return &info
}
