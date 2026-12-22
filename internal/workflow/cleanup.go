package workflow

import (
	"fmt"
	"os"
	"syscall"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/btrfs"
)

func (e *Executor) cleanup() {
	if e.cleanedUp {
		return
	}
	e.cleanedUp = true
	if e.plan.Request.Verbose && e.cleanupHasDetails() {
		e.view.PrintPhase("Cleanup")
	}
	e.cleanupSnapshot()
	e.cleanupWorkRoot()

	if e.report != nil {
		e.report.CompleteRun(e.exitCode, e.report.FailureMessage, e.rt.Now())
	}
	if e.targetLockAcquired && !e.plan.Request.DryRun {
		if err := updateRunState(e.meta, e.plan, e.report, e.lastBackupRevision); err != nil {
			e.log.Warn("%s", statusLinef("Failed to update local run state: %v", err))
		}
	}
	e.releaseTargetLock()
	if e.exitCode != 0 {
		e.maybeSendFailureNotification()
	}
	e.view.PrintCompletion(e.exitCode, e.startedAt)
	e.log.Close()
}

func (e *Executor) cleanupHasDetails() bool {
	return e.ownedSnapshot != nil || e.ownedWorkRoot != nil
}

// Keep a descriptor open to pin the original inode until cleanup. The planned
// pathname alone never establishes ownership.
func openOwnedDirectory(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
}

func checkOwnedDirectory(dir *os.File, path string) error {
	original, err := dir.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil || dir.Name() != path || !os.SameFile(original, current) {
		return fmt.Errorf("refusing to remove a changed path %s", path)
	}
	return nil
}

func (e *Executor) cleanupFailed(err error) {
	if e.exitCode == 0 {
		e.fail(err)
	} else {
		e.log.Warn("%v", err)
	}
}

func (e *Executor) cleanupSnapshot() {
	if e.plan.Request.NeedsSnapshot && e.plan.Request.DryRun {
		e.log.PrintLine("Snapshot", e.plan.Paths.SnapshotTarget)
		e.log.DryRun("%s", e.cmds.SnapshotDelete())
		return
	}
	dir := e.ownedSnapshot
	if dir == nil {
		return
	}
	e.ownedSnapshot = nil
	defer dir.Close()
	target := e.plan.Paths.SnapshotTarget
	err := e.withSourceLock(func() error {
		if err := checkOwnedDirectory(dir, target); err != nil {
			return err
		}
		// Only a subvolume delete is valid here. Leave failures intact.
		return btrfs.DeleteSnapshot(e.runner, target, false)
	})
	if err != nil {
		e.cleanupFailed(NewMessageError("Snapshot cleanup failed at %s: %v", target, err))
	} else if e.plan.Request.Verbose {
		e.log.PrintLine("Snapshot", "Removed")
	}
}

func (e *Executor) cleanupWorkRoot() {
	path := e.plan.Paths.WorkRoot
	if e.plan.Request.DryRun && !e.plan.Request.DoPrune {
		if e.plan.Request.Verbose {
			e.log.PrintLine("Work Dir", path)
		}
		e.log.DryRun("%s", e.cmds.WorkDirRemove(path))
		return
	}
	dir := e.ownedWorkRoot
	if dir == nil {
		return
	}
	e.ownedWorkRoot = nil
	defer dir.Close()
	if err := checkOwnedDirectory(dir, path); err != nil {
		e.cleanupFailed(err)
		return
	}
	if err := os.RemoveAll(path); err != nil {
		e.cleanupFailed(NewMessageError("Failed to remove work directory %s: %v", path, err))
	} else if e.plan.Request.Verbose {
		e.log.PrintLine("Work Dir", "Removed")
	}
}

func (e *Executor) releaseTargetLock() {
	if e.targetLockAcquired && e.targetLock != nil {
		if !e.targetLock.Release() {
			e.log.Warn("Could not release target lock %s", e.targetLock.Path)
		}
		e.targetLockAcquired = false
	}
}
