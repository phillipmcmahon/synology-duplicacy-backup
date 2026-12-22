package workflow

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"time"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/btrfs"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/lock"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/logger"
)

var backupRevisionExtractPattern = regexp.MustCompile(`(?i)revision\s+(\d+)\s+completed`)

type Executor struct {
	ctx           context.Context
	ownedSnapshot *os.File
	ownedWorkRoot *os.File
	meta          Metadata
	rt            Env
	log           *logger.Logger
	runner        execpkg.Runner
	plan          *Plan
	view          *Presenter
	cmds          RuntimeCommandPresenter

	sourceLock         *lock.Lock
	targetLock         *lock.Lock
	dup                *duplicacy.Setup
	report             *RunReport
	startedAt          time.Time
	exitCode           int
	cleanedUp          bool
	targetLockAcquired bool
	lastBackupRevision int
	lastErr            error
	lastPrunePreview   *duplicacy.PrunePreview
	visibleRunStarted  bool
}

func NewExecutor(meta Metadata, rt Env, log *logger.Logger, runner execpkg.Runner, plan *Plan) *Executor {
	startedAt := rt.Now()
	targetLockKey := targetRepositoryLockKey(plan.Config.BackupLabel, plan.TargetName())
	sourceLock := rt.NewLock(meta.LockParent, "source-"+plan.Config.BackupLabel)
	if rt.NewSourceLock != nil {
		sourceLock = rt.NewSourceLock(meta.LockParent, plan.Config.BackupLabel)
	}
	return &Executor{
		ctx:        context.Background(),
		meta:       meta,
		rt:         rt,
		log:        log,
		runner:     runner,
		plan:       plan,
		view:       NewPresenter(meta, rt, log, plan.Request.Verbose),
		cmds:       NewRuntimeCommandPresenter(plan),
		sourceLock: sourceLock,
		targetLock: rt.NewLock(meta.LockParent, targetLockKey),
		startedAt:  startedAt,
		report:     NewRunReport(plan, startedAt),
	}
}

func (e *Executor) Run() (code int) {
	stop := func() {}
	defer func() {
		defer stop()
		e.cleanup()
		code = e.exitCode
	}()

	e.log.CleanupOldLogs(e.plan.Config.LogRetentionDays, e.plan.Request.DryRun)
	if err := e.confirmSafetyRails(); err != nil {
		e.view.PrintPreRunFailurePlan(e.plan)
		e.fail(err)
		return e.exitCode
	}

	// The main goroutine owns the job. A signal only cancels its child commands.
	stop = e.installSignalHandler()

	if err := e.acquireTargetLock(); err != nil {
		e.view.PrintPreRunFailurePlan(e.plan)
		e.fail(err)
		return e.exitCode
	}

	e.startVisibleRun()
	e.view.PrintHeader(e.plan, e.startedAt, e.targetLock.Path)
	if e.plan.Request.Verbose {
		e.view.PrintSummary(e.plan)
	}

	err := e.execute()
	if e.ctx.Err() != nil {
		e.fail(NewMessageError("Run interrupted by signal"))
	} else if err != nil {
		e.fail(err)
	}
	return e.exitCode
}

func (e *Executor) startVisibleRun() {
	e.startedAt = e.rt.Now()
	e.visibleRunStarted = true
	if e.report != nil {
		e.report.ResetStart(e.startedAt)
	}
}

func (e *Executor) installSignalHandler() func() {
	ctx, cancel := context.WithCancel(context.Background())
	e.ctx = ctx
	signals := make(chan os.Signal, 1)
	e.rt.SignalNotify(signals, SignalSet()...)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-signals:
			cancel()
		case <-ctx.Done():
		}
	}()
	return func() {
		signal.Stop(signals)
		cancel()
		<-done
	}
}

func (e *Executor) acquireTargetLock() error {
	if err := e.targetLock.Acquire(); err != nil {
		return err
	}
	e.targetLockAcquired = true
	return nil
}

func (e *Executor) confirmSafetyRails() error {
	stdin := e.rt.Stdin()
	if !shouldPromptForSafety(e.plan, e.log.Interactive(), e.rt.StdinIsTTY()) {
		return nil
	}

	for _, warning := range safetyWarnings(e.plan) {
		e.log.Warn("%s", statusLinef("%s", warning))
	}

	confirmed, err := e.log.Confirm("Continue with requested operations? [y/N]:", stdin)
	if err != nil {
		return NewMessageError("Could not read confirmation from the terminal")
	}
	if !confirmed {
		return NewMessageError("Operation cancelled at the interactive safety prompt")
	}
	return nil
}

func (e *Executor) execute() error {
	if e.plan.Request.NeedsDuplicacySetup {
		if e.plan.Request.DoBackup {
			e.view.PrintPhase("Backup")
			if err := e.runTrackedPhase("Backup", func() error {
				if err := e.prepareDuplicacySetup(); err != nil {
					return err
				}
				return e.runBackupPhase()
			}); err != nil {
				return err
			}
		} else {
			if e.plan.Request.DryRun {
				if err := e.runTrackedPhase("Setup", e.runSetupPhase); err != nil {
					return err
				}
			} else {
				if err := e.prepareDuplicacySetup(); err != nil {
					return err
				}
			}
		}
	}
	if e.plan.Request.DoPrune {
		if err := e.runTrackedPhase("Prune", e.runPrunePhase); err != nil {
			return err
		}
	}
	if e.plan.Request.DoCleanupStore {
		if err := e.runTrackedPhase("Storage cleanup", e.runCleanupStoragePhase); err != nil {
			return err
		}
	}
	return nil
}

func (e *Executor) runSetupPhase() error {
	e.view.PrintPhase("Setup")
	if err := e.prepareDuplicacySetup(); err != nil {
		return err
	}
	e.log.Info("%s", statusLinef("Setup phase completed (dry-run)"))
	return nil
}

func (e *Executor) runTrackedPhase(name string, fn func() error) error {
	index := -1
	if e.report != nil {
		index = e.report.StartPhase(name, e.rt.Now())
	}
	err := fn()
	if e.report != nil {
		result := "success"
		if err != nil {
			result = "failed"
		}
		e.report.CompletePhase(index, result, e.rt.Now())
	}
	return err
}

func (e *Executor) prepareDuplicacySetup() error {
	if e.plan.Request.NeedsSnapshot {
		if err := e.withSourceLock(func() error {
			if e.plan.Request.DryRun {
				e.log.DryRun("%s", e.cmds.SnapshotCreate())
				return nil
			}
			target := e.plan.Paths.SnapshotTarget
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				return NewMessageError("Refusing to create a snapshot at an existing or inaccessible path %s", target)
			}
			if err := btrfs.CreateSnapshotContext(e.ctx, e.runner, e.plan.Paths.SnapshotSource, target, false); err != nil {
				return err
			}
			snapshot, err := openOwnedDirectory(target)
			if err != nil {
				return err
			}
			e.ownedSnapshot = snapshot
			e.log.PrintLine("Snapshot", e.plan.Paths.SnapshotTarget)
			return nil
		}); err != nil {
			return err
		}
	}

	// A policy preview needs real, private preferences to query storage.
	simulation := e.plan.Request.DryRun && !e.plan.Request.DoPrune
	if !simulation {
		if err := os.Mkdir(e.plan.Paths.WorkRoot, 0700); err != nil {
			return fmt.Errorf("create private work directory: %w", err)
		}
		work, err := openOwnedDirectory(e.plan.Paths.WorkRoot)
		if err != nil {
			return err
		}
		e.ownedWorkRoot = work
	}
	dup := duplicacy.NewSetup(e.plan.Paths.WorkRoot, e.plan.Paths.RepositoryPath, e.plan.Paths.BackupTarget, simulation, e.runner)
	dup.Context = e.ctx
	if err := dup.CreateDirs(); err != nil {
		return err
	}
	if simulation {
		e.log.DryRun("%s", e.cmds.WorkDirCreate())
	}

	if err := dup.WritePreferences(e.plan.Secrets); err != nil {
		return err
	}
	if simulation {
		e.log.DryRun("%s", e.cmds.PreferencesWrite())
	}

	if e.plan.Request.DoBackup && e.plan.Config.Filter != "" {
		if err := dup.WriteFilters(e.plan.Config.Filter); err != nil {
			return err
		}
		if simulation {
			e.log.DryRun("%s", e.cmds.FiltersWrite())
		}
		if e.plan.Request.Verbose {
			for _, line := range e.plan.Config.FilterLines {
				e.log.PrintLine("Filter", line)
			}
		}
	}

	if err := dup.SetPermissions(); err != nil {
		return err
	}
	if simulation {
		e.log.DryRun("%s", e.cmds.WorkDirDirPerms())
		e.log.DryRun("%s", e.cmds.WorkDirFilePerms())
	}

	if e.plan.Request.Verbose {
		e.log.PrintLine("Directory", dup.DuplicacyRoot)
	}
	e.dup = dup
	return nil
}

func (e *Executor) runBackupPhase() error {
	start := e.rt.Now()
	stopBackup := e.view.StartStatusActivity("Backing up snapshot")

	if e.plan.Request.DryRun {
		e.log.DryRun("%s", e.cmds.Backup())
		stopBackup()
		e.log.Info("%s", statusLinef("Backup phase completed (dry-run)"))
		return nil
	}

	stdout, stderr, err := e.dup.RunBackup(e.plan.Config.Threads)
	stopBackup()
	e.view.PrintBackupResult(stdout, stderr, err != nil)
	if err := e.commandOutcome(stdout, stderr, err); err != nil {
		return err
	}
	if match := backupRevisionExtractPattern.FindStringSubmatch(stdout); len(match) > 1 {
		if revision, convErr := strconv.Atoi(match[1]); convErr == nil {
			e.lastBackupRevision = revision
		}
	}
	if e.plan.Request.Verbose {
		e.view.PrintDuration(start)
	}
	e.log.Info("%s", statusLinef("Backup phase completed successfully"))
	return nil
}

func (e *Executor) fail(err error) {
	e.log.Error("%s", OperatorMessage(err))
	e.exitCode = 1
	e.lastErr = err
	if e.report != nil {
		e.report.FailureMessage = OperatorMessage(err)
	}
}

func (e *Executor) Report() *RunReport {
	return e.report
}

func (e *Executor) withSourceLock(fn func() error) error {
	if e.sourceLock == nil {
		return NewMessageError("Cannot manage a snapshot without a source lock")
	}
	if err := e.sourceLock.Acquire(); err != nil {
		return err
	}
	defer e.sourceLock.Release()
	return fn()
}

func targetRepositoryLockKey(label, target string) string {
	return fmt.Sprintf("%s-%s", label, target)
}

func (e *Executor) commandOutcome(stdout, stderr string, err error) error {
	w := duplicacy.ParseWarnings(stdout, stderr)
	e.report.SkippedFiles += w.SkippedFiles
	e.report.SkippedDirectories += w.SkippedDirectories
	e.report.FailedDeletions += w.FailedDeletions
	if err != nil {
		return err
	}
	if w.SkippedFiles > 0 || w.SkippedDirectories > 0 {
		return NewMessageError("Incomplete backup due to access errors. Skipped files: %d, skipped directories: %d", w.SkippedFiles, w.SkippedDirectories)
	}
	if w.FailedDeletions > 0 {
		return NewMessageError("Incomplete maintenance. Failed deletions: %d", w.FailedDeletions)
	}
	return nil
}
