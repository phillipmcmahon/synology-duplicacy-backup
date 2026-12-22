// Package lock provides directory-based PID locking for concurrency control.
// A stable advisory lock protects the lifetime of each diagnostic PID directory.
package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	apperrors "github.com/phillipmcmahon/synology-duplicacy-backup/internal/errors"
)

var (
	lockMkdirAll  = os.MkdirAll
	lockMkdir     = os.Mkdir
	lockRemoveAll = removePIDDirectory
	lockReadFile  = os.ReadFile
	lockWriteFile = os.WriteFile
	lockStat      = os.Stat
	lockChown     = os.Chown
	processExists = linuxProcProcessExists
)

// Lock represents a directory-based process lock.
type Lock struct {
	Path     string
	PIDFile  string
	pid      int
	ownerUID int
	ownerGID int
	hasOwner bool
	guard    *os.File
}

type Status struct {
	Path    string
	PID     int
	Present bool
	Active  bool
	Stale   bool
}

// New creates a new Lock for the given backup label.
func New(lockParent, label string) *Lock {
	return newLock(lockParent, fmt.Sprintf("backup-%s.lock.d", label))
}

// NewWithOwner creates a lock that restores parent, lock directory, and pid
// ownership to the supplied profile owner after root creates them via sudo.
func NewWithOwner(lockParent, label string, uid, gid int) *Lock {
	l := newLock(lockParent, fmt.Sprintf("backup-%s.lock.d", label))
	l.ownerUID = uid
	l.ownerGID = gid
	l.hasOwner = true
	return l
}

// NewTarget creates a target-scoped repository lock for the given label/target pair.
func NewTarget(lockParent, label, target string) *Lock {
	return newLock(lockParent, fmt.Sprintf("backup-%s-%s.lock.d", label, target))
}

// NewSource creates a short-lived source lock for snapshot operations on a label.
func NewSource(lockParent, label string) *Lock {
	return newLock(lockParent, fmt.Sprintf("source-%s.lock.d", label))
}

// NewSourceWithOwner creates a source lock owned by the sudoing operator.
func NewSourceWithOwner(lockParent, label string, uid, gid int) *Lock {
	l := newLock(lockParent, fmt.Sprintf("source-%s.lock.d", label))
	l.ownerUID = uid
	l.ownerGID = gid
	l.hasOwner = true
	return l
}

func newLock(lockParent, lockName string) *Lock {
	lockPath := filepath.Join(lockParent, lockName)
	return &Lock{
		Path:    lockPath,
		PIDFile: filepath.Join(lockPath, "pid"),
		pid:     os.Getpid(),
	}
}

// Guard holds an advisory lock until the caller closes the returned file.
// The sidecar inode must remain in place across all acquisitions, including
// stale PID recovery. State writers wait, whereas jobs refuse contention.
func Guard(path string, uid, gid int, hasOwner, wait bool) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	mode := syscall.LOCK_EX
	if !wait {
		mode |= syscall.LOCK_NB
	}
	for {
		err = syscall.Flock(int(f.Fd()), mode)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err == nil && hasOwner {
		err = f.Chown(uid, gid)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func removePIDDirectory(path string) error {
	if err := os.Remove(filepath.Join(path, "pid")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(path)
}

// Acquire attempts to acquire the lock. Returns an error if another process
// holds it, or removes stale locks and retries.
func (l *Lock) Acquire() error {
	// Ensure parent directory exists
	if err := lockMkdirAll(filepath.Dir(l.Path), 0755); err != nil {
		return apperrors.NewLockError("create-parent", fmt.Errorf("failed to create lock parent directory: %w", err), "path", filepath.Dir(l.Path))
	}
	if err := l.chownPath(filepath.Dir(l.Path)); err != nil {
		return err
	}

	guard, err := Guard(l.Path+".guard", l.ownerUID, l.ownerGID, l.hasOwner, false)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return apperrors.NewLockError("held", fmt.Errorf("another backup is already running"))
	}
	if err != nil {
		return apperrors.NewLockError("guard", err, "path", l.Path)
	}
	if err := l.claimPIDDirectory(); err != nil {
		_ = guard.Close()
		return err
	}
	l.guard = guard
	return nil
}

func (l *Lock) claimPIDDirectory() error {
	if err := lockMkdir(l.Path, 0755); err != nil {
		if !os.IsExist(err) {
			return apperrors.NewLockError("create", fmt.Errorf("failed to create lock directory: %w", err), "path", l.Path)
		}
		// Older releases have no guard. Only reclaim a real directory with
		// a readable, valid PID known to be absent.
		st, statErr := os.Lstat(l.Path)
		pid, readErr := l.readPID()
		if statErr != nil || !st.IsDir() || readErr != nil || pid <= 0 {
			return apperrors.NewLockError("held", fmt.Errorf("cannot establish lock ownership, refusing to remove %s", l.Path))
		}
		if processExists(pid) {
			return apperrors.NewLockError("held", fmt.Errorf("another backup is already running (PID: %d)", pid), "pid", strconv.Itoa(pid))
		}
		if err := lockRemoveAll(l.Path); err != nil {
			return apperrors.NewLockError("stale-remove", fmt.Errorf("failed to remove stale lock: %w", err), "path", l.Path)
		}
		if err := lockMkdir(l.Path, 0755); err != nil {
			if os.IsExist(err) {
				return apperrors.NewLockError("held", fmt.Errorf("another backup is already running"))
			}
			return apperrors.NewLockError("stale-retry", fmt.Errorf("failed to acquire lock after removing stale lock: %w", err), "path", l.Path)
		}
	}
	if err := l.chownPath(l.Path); err != nil {
		_ = os.Remove(l.Path)
		return err
	}
	if err := l.writePID(); err != nil {
		_ = removePIDDirectory(l.Path)
		return err
	}
	return nil
}

// Release removes only the diagnostic directory created by this lock handle.
// Never unlink the guard file, or another opener could lock a different inode.
func (l *Lock) Release() bool {
	if l.Path == "" {
		return false
	}
	if l.guard == nil {
		_, err := os.Lstat(l.Path)
		return os.IsNotExist(err)
	}
	guard := l.guard
	l.guard = nil
	defer guard.Close()
	pid, err := l.readPID()
	return err == nil && pid == l.pid && lockRemoveAll(l.Path) == nil
}

func (l *Lock) writePID() error {
	if err := lockWriteFile(l.PIDFile, []byte(strconv.Itoa(l.pid)), 0644); err != nil {
		return err
	}
	return l.chownPath(l.PIDFile)
}

func (l *Lock) chownPath(path string) error {
	if !l.hasOwner {
		return nil
	}
	if err := lockChown(path, l.ownerUID, l.ownerGID); err != nil {
		return apperrors.NewLockError("ownership", fmt.Errorf("failed to set lock ownership to %d:%d: %w", l.ownerUID, l.ownerGID, err), "path", path)
	}
	return nil
}

func (l *Lock) readPID() (int, error) {
	data, err := lockReadFile(l.PIDFile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// linuxProcProcessExists checks whether a PID exists through Linux /proc.
// Synology DSM runs on Linux, which is the production target for runtime
// locking. On non-Linux development hosts without /proc, arbitrary PIDs are
// treated as absent and stale-lock tests skip active-process assertions.
func linuxProcProcessExists(pid int) bool {
	_, err := lockStat(fmt.Sprintf("/proc/%d", pid))
	return !os.IsNotExist(err)
}

func Inspect(lockParent, label string) (*Status, error) {
	l := New(lockParent, label)
	return inspectLock(l)
}

func InspectTarget(lockParent, label, target string) (*Status, error) {
	return inspectLock(NewTarget(lockParent, label, target))
}

func InspectSource(lockParent, label string) (*Status, error) {
	return inspectLock(NewSource(lockParent, label))
}

func inspectLock(l *Lock) (*Status, error) {
	status := &Status{Path: l.Path}

	if _, err := lockStat(l.Path); err != nil {
		if os.IsNotExist(err) {
			return status, nil
		}
		return nil, apperrors.NewLockError("stat", fmt.Errorf("failed to inspect lock path: %w", err), "path", l.Path)
	}

	status.Present = true
	pid, err := l.readPID()
	if err != nil {
		status.Stale = true
		return status, nil
	}
	status.PID = pid
	status.Active = processExists(pid)
	status.Stale = !status.Active
	return status, nil
}
