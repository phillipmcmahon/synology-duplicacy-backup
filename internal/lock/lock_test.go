package lock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	apperrors "github.com/phillipmcmahon/synology-duplicacy-backup/internal/errors"
)

func requireLinuxProc(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux /proc process semantics")
	}
}

func restoreLockHooks(t *testing.T) {
	t.Helper()
	origMkdirAll := lockMkdirAll
	origMkdir := lockMkdir
	origRemoveAll := lockRemoveAll
	origReadFile := lockReadFile
	origWriteFile := lockWriteFile
	origStat := lockStat
	origChown := lockChown
	origProcessExists := processExists
	t.Cleanup(func() {
		lockMkdirAll = origMkdirAll
		lockMkdir = origMkdir
		lockRemoveAll = origRemoveAll
		lockReadFile = origReadFile
		lockWriteFile = origWriteFile
		lockStat = origStat
		lockChown = origChown
		processExists = origProcessExists
	})
}

func requireLockPhase(t *testing.T, err error, phase string) *apperrors.LockError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected LockError phase %q, got nil", phase)
	}
	var lockErr *apperrors.LockError
	if !errors.As(err, &lockErr) {
		t.Fatalf("expected LockError, got %T", err)
	}
	if lockErr.Phase != phase {
		t.Fatalf("LockError phase = %q, want %q", lockErr.Phase, phase)
	}
	return lockErr
}

// ─── New tests ──────────────────────────────────────────────────────────────

func TestNew_PathConstruction(t *testing.T) {
	lk := New("/tmp/locks", "homes")
	expected := filepath.Join("/tmp/locks", "backup-homes.lock.d")
	if lk.Path != expected {
		t.Errorf("Path = %q, want %q", lk.Path, expected)
	}
	if lk.PIDFile != filepath.Join(expected, "pid") {
		t.Errorf("PIDFile = %q", lk.PIDFile)
	}
	if lk.pid != os.Getpid() {
		t.Errorf("pid = %d, want %d", lk.pid, os.Getpid())
	}
}

func TestNewScopedLocksPathConstruction(t *testing.T) {
	target := NewTarget("/tmp/locks", "homes", "onsite-usb1")
	if want := filepath.Join("/tmp/locks", "backup-homes-onsite-usb1.lock.d"); target.Path != want {
		t.Fatalf("NewTarget Path = %q, want %q", target.Path, want)
	}
	if target.PIDFile != filepath.Join(target.Path, "pid") {
		t.Fatalf("NewTarget PIDFile = %q", target.PIDFile)
	}

	source := NewSource("/tmp/locks", "homes")
	if want := filepath.Join("/tmp/locks", "source-homes.lock.d"); source.Path != want {
		t.Fatalf("NewSource Path = %q, want %q", source.Path, want)
	}
	if source.PIDFile != filepath.Join(source.Path, "pid") {
		t.Fatalf("NewSource PIDFile = %q", source.PIDFile)
	}
}

func TestNew_DifferentLabels(t *testing.T) {
	l1 := New("/tmp/locks", "homes")
	l2 := New("/tmp/locks", "photos")
	if l1.Path == l2.Path {
		t.Error("different labels should produce different paths")
	}
}

// ─── Acquire tests ──────────────────────────────────────────────────────────

func TestAcquire_Success(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-acquire")

	if err := lk.Acquire(); err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}
	defer lk.Release()

	// Lock directory should exist
	if _, err := os.Stat(lk.Path); err != nil {
		t.Fatalf("lock directory not created: %v", err)
	}

	// PID file should contain our PID
	data, err := os.ReadFile(lk.PIDFile)
	if err != nil {
		t.Fatalf("failed to read PID file: %v", err)
	}
	pidStr := strings.TrimSpace(string(data))
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		t.Fatalf("invalid PID in file: %q", pidStr)
	}
	if pid != os.Getpid() {
		t.Errorf("PID = %d, want %d", pid, os.Getpid())
	}
}

func TestAcquire_BlockedByRunningProcess(t *testing.T) {
	requireLinuxProc(t)

	dir := t.TempDir()

	// First lock: simulate an existing lock held by this process (which is running)
	lk1 := New(dir, "test-blocked")
	if err := lk1.Acquire(); err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	defer lk1.Release()

	// Second lock with same label should fail because our process IS running
	lk2 := New(dir, "test-blocked")
	err := lk2.Acquire()
	if err == nil {
		t.Fatal("expected error when lock held by running process")
	}
	if !strings.Contains(err.Error(), "already running") {
		t.Errorf("error should mention 'already running', got: %v", err)
	}
}

func TestAcquire_StaleLockRemoval(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-stale")

	// Create a stale lock with a PID that doesn't exist
	os.MkdirAll(lk.Path, 0755)
	// Use a very high PID unlikely to exist
	os.WriteFile(lk.PIDFile, []byte("99999999"), 0644)

	// Acquire should succeed by removing stale lock
	if err := lk.Acquire(); err != nil {
		t.Fatalf("Acquire (stale lock removal) failed: %v", err)
	}
	defer lk.Release()

	// Verify our PID is now in the file
	data, _ := os.ReadFile(lk.PIDFile)
	pidStr := strings.TrimSpace(string(data))
	if pidStr != strconv.Itoa(os.Getpid()) {
		t.Errorf("PID file contains %q, want %q", pidStr, strconv.Itoa(os.Getpid()))
	}
}

func TestAcquire_CreatesParentDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deep", "nested")
	lk := New(dir, "test-parent")

	if err := lk.Acquire(); err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}
	defer lk.Release()

	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("parent directory not created: %v", err)
	}
}

func TestAcquire_WithOwnerRestoresLockOwnership(t *testing.T) {
	restoreLockHooks(t)
	dir := t.TempDir()

	var calls []string
	lockChown = func(path string, uid, gid int) error {
		calls = append(calls, filepath.Base(path))
		if uid != os.Getuid() || gid != os.Getgid() {
			t.Fatalf("lockChown(%q, %d, %d), want current user", path, uid, gid)
		}
		return nil
	}

	lk := NewWithOwner(dir, "test-acquire-owner", os.Getuid(), os.Getgid())
	if err := lk.Acquire(); err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	defer lk.Release()

	if len(calls) != 3 {
		t.Fatalf("lockChown calls = %v, want parent, lock dir, pid file", calls)
	}
	if calls[0] != filepath.Base(dir) || calls[1] != filepath.Base(lk.Path) || calls[2] != "pid" {
		t.Fatalf("lockChown calls = %v", calls)
	}
}

func TestAcquire_WithOwnerChownFailureReturnsLockError(t *testing.T) {
	restoreLockHooks(t)
	lockChown = func(string, int, int) error {
		return os.ErrPermission
	}

	lk := NewWithOwner(t.TempDir(), "test-owner-failure", 1026, 100)
	err := lk.Acquire()
	requireLockPhase(t, err, "ownership")
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Acquire() err = %v, want wrapped permission error", err)
	}
}

func TestAcquire_StaleLockNoPIDFile(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-nopid")

	// Create a lock dir but no PID file (corrupt lock)
	os.MkdirAll(lk.Path, 0755)

	requireLockPhase(t, lk.Acquire(), "held")
	if _, err := os.Stat(lk.Path); err != nil {
		t.Fatalf("uncertain lock must survive: %v", err)
	}
}

func TestAcquire_StaleLockInvalidPID(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-badpid")

	// Create a lock dir with invalid PID content
	os.MkdirAll(lk.Path, 0755)
	os.WriteFile(lk.PIDFile, []byte("not-a-pid"), 0644)

	requireLockPhase(t, lk.Acquire(), "held")
	if _, err := os.Stat(lk.Path); err != nil {
		t.Fatalf("uncertain lock must survive: %v", err)
	}
}

func TestAcquire_CreateParentFailureReturnsLockError(t *testing.T) {
	dir := t.TempDir()
	fileParent := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(fileParent, []byte("x"), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	lk := New(filepath.Join(fileParent, "child"), "test-parent-failure")
	err := lk.Acquire()
	if err == nil {
		t.Fatal("expected error when lock parent cannot be created")
	}

	var lockErr *apperrors.LockError
	if !errors.As(err, &lockErr) {
		t.Fatalf("expected LockError, got %T", err)
	}
	if lockErr.Phase != "create-parent" {
		t.Fatalf("LockError phase = %q, want create-parent", lockErr.Phase)
	}
}

func TestAcquire_CreateDirectoryFailureWrapsCause(t *testing.T) {
	restoreLockHooks(t)
	lockMkdir = func(string, os.FileMode) error {
		return os.ErrPermission
	}

	lk := New(t.TempDir(), "test-create-failure")
	err := lk.Acquire()
	requireLockPhase(t, err, "create")
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Acquire() err = %v, want wrapped permission error", err)
	}
}

func TestAcquire_StaleRemoveFailureWrapsCause(t *testing.T) {
	restoreLockHooks(t)
	processExists = func(int) bool { return false }
	lockRemoveAll = func(string) error {
		return os.ErrPermission
	}

	dir := t.TempDir()
	lk := New(dir, "test-stale-remove-failure")
	if err := os.MkdirAll(lk.Path, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(lk.Path) })
	if err := os.WriteFile(lk.PIDFile, []byte("99999999"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	err := lk.Acquire()
	requireLockPhase(t, err, "stale-remove")
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Acquire() err = %v, want wrapped permission error", err)
	}
}

func TestAcquire_StaleRetryFailureWrapsCause(t *testing.T) {
	restoreLockHooks(t)
	processExists = func(int) bool { return false }
	origMkdir := lockMkdir
	attempts := 0
	lockMkdir = func(path string, perm os.FileMode) error {
		attempts++
		if attempts == 2 {
			return os.ErrPermission
		}
		return origMkdir(path, perm)
	}

	dir := t.TempDir()
	lk := New(dir, "test-stale-retry-failure")
	if err := os.MkdirAll(lk.Path, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(lk.PIDFile, []byte("99999999"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	err := lk.Acquire()
	requireLockPhase(t, err, "stale-retry")
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Acquire() err = %v, want wrapped permission error", err)
	}
}

func TestAcquire_StaleRetryRaceReportsHeldLock(t *testing.T) {
	restoreLockHooks(t)
	processExists = func(pid int) bool { return pid == os.Getpid() }
	lockRemoveAll = func(path string) error {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if err := os.MkdirAll(path, 0755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(path, "pid"), []byte(strconv.Itoa(os.Getpid())), 0644)
	}

	dir := t.TempDir()
	lk := New(dir, "test-stale-race")
	if err := os.MkdirAll(lk.Path, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(lk.Path) })
	if err := os.WriteFile(lk.PIDFile, []byte("99999999"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	err := lk.Acquire()
	requireLockPhase(t, err, "held")
	if !strings.Contains(err.Error(), "already running") {
		t.Fatalf("Acquire() err = %v, want already running diagnostic", err)
	}
}

// ─── Release tests ──────────────────────────────────────────────────────────

func TestRelease_RemovesOwnedLock(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-release")

	if err := lk.Acquire(); err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	if !lk.Release() {
		t.Fatal("Release() = false, want true for owned lock")
	}

	if _, err := os.Stat(lk.Path); !os.IsNotExist(err) {
		t.Error("lock directory should be removed after Release")
	}
}

func TestRelease_IgnoresForeignLock(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-foreign")

	// Create a lock with different PID
	os.MkdirAll(lk.Path, 0755)
	os.WriteFile(lk.PIDFile, []byte("1"), 0644) // PID 1 (init, always running)

	if lk.Release() {
		t.Fatal("Release() = true, want false for foreign lock")
	}

	// Lock should still exist (not ours)
	if _, err := os.Stat(lk.Path); err != nil {
		t.Error("foreign lock should NOT be removed by Release")
	}

	// Cleanup
	os.RemoveAll(lk.Path)
}

func TestRelease_EmptyPath(t *testing.T) {
	lk := &Lock{Path: ""}
	// Should be a no-op, not panic
	if lk.Release() {
		t.Fatal("Release() = true, want false for empty path")
	}
}

func TestRelease_Idempotent(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-idempotent")

	if err := lk.Acquire(); err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	if !lk.Release() {
		t.Fatal("first Release() = false, want true")
	}
	// Second release should be safe
	if !lk.Release() {
		t.Fatal("second Release() = false, want true for idempotent cleanup")
	}
}

func TestInspect_NoLockPresent(t *testing.T) {
	status, err := Inspect(t.TempDir(), "homes")
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if status.Present || status.Active || status.Stale {
		t.Fatalf("status = %+v", status)
	}
}

func TestInspect_ActiveAndStale(t *testing.T) {
	requireLinuxProc(t)

	dir := t.TempDir()
	active := New(dir, "active")
	if err := active.Acquire(); err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	defer active.Release()

	status, err := Inspect(dir, "active")
	if err != nil {
		t.Fatalf("Inspect(active) error = %v", err)
	}
	if !status.Present || !status.Active || status.Stale {
		t.Fatalf("active status = %+v", status)
	}

	stale := New(dir, "stale")
	if err := os.MkdirAll(stale.Path, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(stale.PIDFile, []byte("99999999"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	status, err = Inspect(dir, "stale")
	if err != nil {
		t.Fatalf("Inspect(stale) error = %v", err)
	}
	if !status.Present || status.Active || !status.Stale {
		t.Fatalf("stale status = %+v", status)
	}
}

func TestInspectScopedLocks(t *testing.T) {
	restoreLockHooks(t)
	processExists = func(pid int) bool { return pid == 1234 }

	dir := t.TempDir()
	target := NewTarget(dir, "homes", "onsite-usb1")
	if err := os.MkdirAll(target.Path, 0755); err != nil {
		t.Fatalf("MkdirAll(target) error = %v", err)
	}
	if err := os.WriteFile(target.PIDFile, []byte("1234"), 0644); err != nil {
		t.Fatalf("WriteFile(target pid) error = %v", err)
	}

	status, err := InspectTarget(dir, "homes", "onsite-usb1")
	if err != nil {
		t.Fatalf("InspectTarget() error = %v", err)
	}
	if status.Path != target.Path || status.PID != 1234 || !status.Present || !status.Active || status.Stale {
		t.Fatalf("target status = %+v", status)
	}

	source := NewSource(dir, "homes")
	if err := os.MkdirAll(source.Path, 0755); err != nil {
		t.Fatalf("MkdirAll(source) error = %v", err)
	}

	status, err = InspectSource(dir, "homes")
	if err != nil {
		t.Fatalf("InspectSource() error = %v", err)
	}
	if status.Path != source.Path || !status.Present || !status.Stale || status.Active {
		t.Fatalf("source status = %+v", status)
	}
}

// ─── writePID / readPID tests ───────────────────────────────────────────────

func TestWriteReadPID(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-pid-rw")
	os.MkdirAll(lk.Path, 0755)

	if err := lk.writePID(); err != nil {
		t.Fatalf("writePID failed: %v", err)
	}

	pid, err := lk.readPID()
	if err != nil {
		t.Fatalf("readPID failed: %v", err)
	}
	if pid != os.Getpid() {
		t.Errorf("readPID = %d, want %d", pid, os.Getpid())
	}
}

func TestReadPID_MissingFile(t *testing.T) {
	lk := &Lock{PIDFile: "/nonexistent/pid"}
	_, err := lk.readPID()
	if err == nil {
		t.Fatal("expected error for missing PID file")
	}
}

func TestReadPID_WhitespaceHandling(t *testing.T) {
	dir := t.TempDir()
	lk := New(dir, "test-ws")
	os.MkdirAll(lk.Path, 0755)
	os.WriteFile(lk.PIDFile, []byte("  12345  \n"), 0644)

	pid, err := lk.readPID()
	if err != nil {
		t.Fatalf("readPID failed: %v", err)
	}
	if pid != 12345 {
		t.Errorf("pid = %d, want 12345", pid)
	}
}

// ─── processExists tests ───────────────────────────────────────────────────

func TestProcessExists_CurrentProcess(t *testing.T) {
	requireLinuxProc(t)

	if !processExists(os.Getpid()) {
		t.Error("current process should exist")
	}
}

func TestProcessExists_NonexistentProcess(t *testing.T) {
	// PID 99999999 is unlikely to exist
	if processExists(99999999) {
		t.Error("PID 99999999 should not exist")
	}
}

func TestProcessExists_PID1(t *testing.T) {
	requireLinuxProc(t)

	// PID 1 (init/systemd) should always exist on Linux
	if !processExists(1) {
		t.Error("PID 1 should exist")
	}
}

// ─── Concurrent lock tests ─────────────────────────────────────────────────

func TestConcurrentAcquire_SameLabel(t *testing.T) {
	requireLinuxProc(t)

	dir := t.TempDir()

	// Acquire first lock
	lk1 := New(dir, "concurrent")
	if err := lk1.Acquire(); err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	defer lk1.Release()

	// Try to acquire with same label (same process, simulating concurrent run)
	lk2 := New(dir, "concurrent")
	err := lk2.Acquire()
	if err == nil {
		t.Fatal("concurrent acquire with same label should fail")
	}
}

func TestAcquire_DifferentLabelsSucceed(t *testing.T) {
	dir := t.TempDir()

	lk1 := New(dir, "label-a")
	if err := lk1.Acquire(); err != nil {
		t.Fatalf("Acquire label-a failed: %v", err)
	}
	defer lk1.Release()

	lk2 := New(dir, "label-b")
	if err := lk2.Acquire(); err != nil {
		t.Fatalf("Acquire label-b should succeed (different label): %v", err)
	}
	defer lk2.Release()
}

func TestHeldBeforePIDPublication(t *testing.T) {
	restoreLockHooks(t)
	parent := t.TempDir()
	first := NewWithOwner(parent, "homes", os.Getuid(), os.Getgid())
	other := New(parent, "homes")
	writer := lockWriteFile
	lockWriteFile = func(path string, b []byte, mode os.FileMode) error {
		requireLockPhase(t, other.Acquire(), "held")
		if other.Release() {
			t.Fatal("foreign release while initialising")
		}
		return writer(path, b, mode)
	}
	if err := first.Acquire(); err != nil {
		t.Fatal(err)
	}
	lockWriteFile = writer
	if other.Release() {
		t.Fatal("foreign handle released same-PID lock")
	}
	if err := os.Remove(first.PIDFile); err != nil {
		t.Fatal(err)
	}
	if first.Release() {
		t.Fatal("released an unreadable PID")
	}
	requireLockPhase(t, other.Acquire(), "held")
}

func TestTwoStaleContenders(t *testing.T) {
	parent := t.TempDir()
	a, b := New(parent, "same"), New(parent, "same")
	if err := os.Mkdir(a.Path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.PIDFile, []byte("99999999"), 0600); err != nil {
		t.Fatal(err)
	}
	ch := make(chan error, 2)
	go func() { ch <- a.Acquire() }()
	go func() { ch <- b.Acquire() }()
	x, y := <-ch, <-ch
	if (x == nil) == (y == nil) {
		t.Fatalf("one holder required: %v, %v", x, y)
	}
	if a.guard != nil {
		a.Release()
	} else {
		b.Release()
	}
}

func TestLockOwnerExit(t *testing.T) {
	if dir := os.Getenv("TEST_LOCK_OWNER_DIR"); dir != "" {
		if err := New(dir, "dead").Acquire(); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockOwnerExit$")
	cmd.Env = append(os.Environ(), "TEST_LOCK_OWNER_DIR="+dir)
	if body, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child %v %s", err, body)
	}
	l := New(dir, "dead")
	if err := l.Acquire(); err != nil {
		t.Fatal(err)
	}
	if !l.Release() {
		t.Fatal("release failed after recovery")
	}
}

func TestGuardAndPIDFailureRollback(t *testing.T) {
	restoreLockHooks(t)
	l := New(t.TempDir(), "target")
	if err := os.Mkdir(l.Path+".guard", 0700); err != nil {
		t.Fatal(err)
	}
	requireLockPhase(t, l.Acquire(), "guard")
	if err := os.Remove(l.Path + ".guard"); err != nil {
		t.Fatal(err)
	}
	write := lockWriteFile
	lockWriteFile = func(string, []byte, os.FileMode) error { return os.ErrPermission }
	if err := l.Acquire(); !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	lockWriteFile = write
	if err := l.Acquire(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.PIDFile, []byte("456"), 0600); err != nil {
		t.Fatal(err)
	}
	if l.Release() {
		t.Fatal("removed changed lock")
	}
}
