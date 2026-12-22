package workflow

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/lock"
)

type snapshotRunner struct{ *execpkg.MockRunner }

func (s *snapshotRunner) Run(ctx context.Context, cmd string, args ...string) (string, string, error) {
	if cmd == "btrfs" && args[1] == "snapshot" {
		if err := os.Mkdir(args[len(args)-1], 0700); err != nil {
			return "", "", err
		}
	}
	return s.MockRunner.Run(ctx, cmd, args...)
}

func mustOpenDir(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := openOwnedDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func previewRunner() *execpkg.MockRunner {
	return execpkg.NewMockRunner(execpkg.MockResult{}, execpkg.MockResult{Stdout: "Deleting snapshot data at revision 1\n"}, execpkg.MockResult{Stdout: "Snapshot data revision 1 created at 2026-12-01 12:00\nSnapshot data revision 2 created at 2026-12-02 12:00\n"})
}

func TestPrunePolicyAndVolumePreflight(t *testing.T) {
	for _, policy := range []string{"-r 7", "-keep 7:30 -dry-run", "   ", "-keep invalid", "-keep 0:999999999999999999999"} {
		dir := t.TempDir()
		writeTargetTestConfig(t, dir, "homes", "onsite-usb", localTargetConfig("homes", "/volume1/homes", "/backups", 4, policy))
		runner := execpkg.NewMockRunner()
		planner := NewPlanner(MetadataForLogDir("tool", "", "", t.TempDir()), testRuntime(), testLogger(t), runner)
		req := &Request{Source: "homes", DoPrune: true, RequestedStorageName: "onsite-usb", ConfigDir: dir}
		if _, err := planner.Build(runtimeRequestForTest(req)); err == nil || len(runner.Invocations) != 0 {
			t.Fatalf("accepted policy %q: %v", policy, err)
		}
		req.DoPrune, req.DoCleanupStore = false, true
		if _, err := planner.Build(runtimeRequestForTest(req)); err != nil {
			t.Fatalf("independent cleanup unavailable: %v", err)
		}
	}
	for _, fs := range []string{"btrfs", "ext4"} {
		dir := t.TempDir()
		writeTargetTestConfig(t, dir, "homes", "onsite-usb", localTargetConfig("homes", "/volume2/homes", "/backups", 4, ""))
		runner := execpkg.NewMockRunner(execpkg.MockResult{Stdout: fs}, execpkg.MockResult{Stdout: "256"}, execpkg.MockResult{Stdout: "btrfs"}, execpkg.MockResult{Stdout: "256"})
		planner := NewPlanner(MetadataForLogDir("tool", "", "", t.TempDir()), testRuntime(), testLogger(t), runner)
		req := &Request{Source: "homes", DoBackup: true, RequestedStorageName: "onsite-usb", ConfigDir: dir}
		if _, err := planner.Build(runtimeRequestForTest(req)); (err == nil) != (fs == "btrfs") {
			t.Fatalf("wrong outcome for %s: %v", fs, err)
		}
		if got := runner.Invocations[0].Args; got[len(got)-1] != "/volume2" {
			t.Fatalf("wrong root: %v", got)
		}
	}
}

func TestBackendCredentialsBeforeJob(t *testing.T) {
	for _, tc := range []struct {
		storage, keys string
		valid         bool
	}{
		{"s3://garage@example.com/bucket", "s3_id='a'", false},
		{"s3://garage@example.com/bucket", "s3_id='a'\ns3_secret='b'", true},
		{"storj://example", "storj_key='a'", false},
		{"storj://example", "storj_key='a'\nstorj_passphrase='b'", true},
	} {
		file := filepath.Join(t.TempDir(), "homes-secrets.toml")
		if err := os.WriteFile(file, []byte("[storage.store.keys]\n"+tc.keys+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		plan := &Plan{Config: PlanConfig{StorageName: "store"}, Paths: PlanPaths{SecretsFile: file, BackupTarget: tc.storage}}
		if _, err := new(Planner).LoadSecrets(plan); (err == nil) != tc.valid {
			t.Fatalf("unexpected result for %s: %v", tc.storage, err)
		}
	}
}

func TestPartialNativeOutcomes(t *testing.T) {
	for _, op := range []string{"Backup", "Storage cleanup"} {
		plan := &Plan{Config: PlanConfig{BackupLabel: "homes", StorageName: "onsite-usb"}, Request: PlanRequest{OperationMode: op, NeedsDuplicacySetup: true, DoBackup: op == "Backup", DoCleanupStore: op != "Backup"}, Paths: PlanPaths{WorkRoot: filepath.Join(t.TempDir(), "job")}}
		runner := execpkg.NewMockRunner(execpkg.MockResult{}, execpkg.MockResult{Stdout: "WARN CHUNK_DELETE Failed to remove the file aa: I/O error\n"})
		field := "failed_deletions"
		if op == "Backup" {
			field = "skipped_files"
			runner = execpkg.NewMockRunner(execpkg.MockResult{Stdout: "Backup for /homes at revision 228 completed\nWARN BACKUP_SKIPPED 1 directory and 2 files were not included due to access errors\n"})
		}
		e, dir := newPhaseExecutor(t, plan, runner)
		if code := e.Run(); code == 0 || e.Report().Result != "failed" {
			t.Fatalf("reported success: %+v", e.Report())
		}
		if body := readSingleLogFile(t, dir); strings.Contains(body, "completed successfully") || !strings.Contains(body, "Incomplete") {
			t.Fatal(body)
		}
		var json bytes.Buffer
		if err := WriteRunReport(&json, e.Report()); err != nil || !strings.Contains(json.String(), field) {
			t.Fatalf("missing %s: %v %s", field, err, json.String())
		}
		payload := buildRuntimeNotificationPayload(e.rt, plan, e.report, e.lastErr, true, nil)
		if payload == nil || payload.Details[field] == nil {
			t.Fatalf("alert %v", payload)
		}
		if _, err := os.Stat(plan.Paths.WorkRoot); !os.IsNotExist(err) {
			t.Fatalf("work root remains: %v", err)
		}
	}
}

func TestSnapshotAndWorkspaceOwnership(t *testing.T) {
	for _, scenario := range []string{"existing", "creation-error", "replaced", "busy", "delete-error", "work-collision", "work-replaced"} {
		t.Run(scenario, func(t *testing.T) {
			parent := t.TempDir()
			work := filepath.Join(parent, "work")
			snap := filepath.Join(parent, "snapshot")
			plan := &Plan{Request: PlanRequest{NeedsSnapshot: true}, Paths: PlanPaths{WorkRoot: work, SnapshotSource: parent, SnapshotTarget: snap}}
			runner := execpkg.NewMockRunner(execpkg.MockResult{}, execpkg.MockResult{Err: errors.New("not a subvolume")})
			if scenario == "creation-error" {
				runner = execpkg.NewMockRunner(execpkg.MockResult{Err: errors.New("snapshot failed")})
			}
			e, _ := newPhaseExecutor(t, plan, runner)
			defer e.log.Close()
			e.runner = &snapshotRunner{runner}
			path := snap
			if strings.HasPrefix(scenario, "work") {
				path = work
				plan.Request.NeedsSnapshot = false
			}
			if scenario == "existing" || scenario == "work-collision" {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			err := e.prepareDuplicacySetup()
			wantFailure := scenario == "existing" || scenario == "work-collision" || scenario == "creation-error"
			if (err != nil) != wantFailure {
				t.Fatalf("setup %v", err)
			}
			if scenario == "replaced" || scenario == "work-replaced" {
				if err := os.Rename(path, path+".moved"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "busy" {
				owner := lock.NewSource(parent, "homes")
				if err := owner.Acquire(); err != nil {
					t.Fatal(err)
				}
				defer owner.Release()
				e.sourceLock = lock.NewSource(parent, "homes")
			}
			marker := filepath.Join(path, "keep")
			if err := os.WriteFile(marker, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			e.cleanupSnapshot()
			e.cleanupWorkRoot()
			if _, err := os.Stat(marker); err != nil {
				t.Fatalf("sentinel lost: %v", err)
			}
			if scenario != "delete-error" && len(runner.Invocations) > 1 {
				t.Fatal("unowned deletion attempted")
			}
			if !wantFailure && e.exitCode == 0 {
				t.Fatal("cleanup failure should affect result")
			}
		})
	}
}

// The fixture waits after reaping the real child. Both lock and workspace
// must remain in place until control returns to the run owner.
type blockingRunner struct {
	*execpkg.MockRunner
	started chan int
	reaped  chan error
	proceed chan struct{}
}

func (r *blockingRunner) RunInDir(ctx context.Context, dir, cmd string, args ...string) (string, string, error) {
	if len(args) > 1 && args[1] == "list" {
		return "", "", nil
	}
	child := exec.CommandContext(ctx, "sleep", "10")
	if err := child.Start(); err != nil {
		return "", "", err
	}
	r.started <- child.Process.Pid
	err := child.Wait()
	r.reaped <- err
	<-r.proceed
	return "", "", err
}

func TestRunSignalsWaitForChild(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			work := filepath.Join(t.TempDir(), "job")
			plan := &Plan{Request: PlanRequest{DoPrune: true, DryRun: true, NeedsDuplicacySetup: true}, Paths: PlanPaths{WorkRoot: work}}
			e, _ := newPhaseExecutor(t, plan, nil)
			e.rt.SignalNotify = signal.Notify
			r := &blockingRunner{execpkg.NewMockRunner(), make(chan int, 1), make(chan error, 1), make(chan struct{})}
			e.runner = r
			result := make(chan int, 1)
			go func() { result <- e.Run() }()
			var pid int
			select {
			case pid = <-r.started:
			case <-time.After(4 * time.Second):
				t.Fatal("no child started")
			}
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-r.reaped:
				if err == nil || !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
					t.Error("child still running")
				}
			case <-time.After(4 * time.Second):
				t.Fatal("child did not stop")
			}
			if _, err := os.Stat(e.targetLock.PIDFile); err != nil {
				t.Error("early lock release")
			}
			if _, err := os.Stat(work); err != nil {
				t.Error("early workspace cleanup")
			}
			close(r.proceed)
			if <-result == 0 {
				t.Fatal("interrupted preview reported success")
			}
			if _, err := os.Stat(e.targetLock.Path); !os.IsNotExist(err) {
				t.Errorf("lock remained: %v", err)
			}
			if _, err := os.Stat(work); !os.IsNotExist(err) {
				t.Errorf("workspace remained: %v", err)
			}
		})
	}
}

func TestCollectionCopiesAreScopedAndDoNotFollowLinks(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	for _, p := range []string{"1", "preferences", "other"} {
		if err := os.WriteFile(filepath.Join(from, p), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(to, "2"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyCollections(Metadata{}, from, to, false); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(to); err != nil || len(entries) != 2 {
		t.Fatalf("lost previous collection/copied unrelated data: %v, %v", entries, err)
	}
	if err := copyCollections(Metadata{}, from, to, true); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(to); err != nil || len(entries) != 1 || entries[0].Name() != "1" {
		t.Fatalf("incomplete retirement: %v, %v", entries, err)
	}
	if err := os.Symlink(filepath.Join(from, "preferences"), filepath.Join(from, "3")); err != nil {
		t.Fatal(err)
	}
	if err := copyCollections(Metadata{}, from, to, true); err == nil {
		t.Fatal("source link accepted")
	}
	if err := copyCollections(Metadata{}, to, from, true); err == nil {
		t.Fatal("destination link accepted")
	}
	outside := filepath.Join(t.TempDir(), "shortcut")
	if err := os.Symlink(from, outside); err != nil {
		t.Fatal(err)
	}
	if err := copyCollections(Metadata{}, outside, to, true); err == nil {
		t.Fatal("directory link accepted")
	}
}

func TestCollectionGuardAndExclusiveSeparation(t *testing.T) {
	e, _ := newPhaseExecutor(t, &Plan{Paths: PlanPaths{WorkRoot: t.TempDir(), BackupTarget: "s3://garage@example.com/bucket/music"}}, execpkg.NewMockRunner())
	defer e.log.Close()
	records, err := e.loadPruneCollections()
	if err != nil {
		t.Fatal(err)
	}
	defer records.guard.Close()
	if strings.Contains(records.durable, "music") {
		t.Fatal("storage identifier disclosed")
	}
	if _, err := e.loadPruneCollections(); err == nil {
		t.Fatal("concurrent ordinary prune accepted")
	}
	e.plan.Config.PruneArgs = []string{"-keep", "0:1", "-exclusive"}
	if records, err := e.loadPruneCollections(); err != nil || records != nil {
		t.Fatalf("exclusive operation touched collection state %v %v", records, err)
	}
	if _, _, err := e.applyPrune(nil); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewFailureNeverApplies(t *testing.T) {
	for _, result := range []execpkg.MockResult{{Err: os.ErrPermission}, {Stdout: "unknown list format"}, {Stdout: "Snapshot data revision 2 created at 2026-12-22 13:00\n"}} {
		runner := execpkg.NewMockRunner(execpkg.MockResult{}, execpkg.MockResult{Stdout: "Deleting snapshot data at revision 1\n"}, result)
		plan := &Plan{Request: PlanRequest{DoPrune: true, NeedsDuplicacySetup: true, DryRun: true, ForcePrune: true}, Paths: PlanPaths{WorkRoot: filepath.Join(t.TempDir(), "job")}}
		e, _ := newPhaseExecutor(t, plan, runner)
		if code := e.Run(); code == 0 {
			t.Fatalf("preview reported success for %v", result)
		}
		if len(runner.Invocations) != 3 || strings.Join(runner.Invocations[1].Args, " ") != "-no-script prune -dry-run" {
			t.Fatalf("unexpected preview calls: %+v", runner.Invocations)
		}
	}
}
