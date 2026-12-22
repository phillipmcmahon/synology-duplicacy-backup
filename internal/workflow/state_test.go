package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunStateRoundTrip(t *testing.T) {
	meta := MetadataForLogDir("duplicacy-backup", "2.1.3", "now", t.TempDir())
	meta.StateDir = t.TempDir()

	state := &RunState{
		Label:                        "homes",
		LastRunResult:                "success",
		LastSuccessfulRunAt:          "2026-04-10T17:00:00Z",
		LastSuccessfulOperation:      "Backup",
		LastSuccessfulBackupRevision: 42,
		LastSuccessfulBackupAt:       "2026-04-10T17:00:00Z",
	}
	if err := saveRunState(meta, "homes", "onsite-usb", state); err != nil {
		t.Fatalf("saveRunState() error = %v", err)
	}

	loaded, err := loadRunState(meta, "homes", "onsite-usb")
	if err != nil {
		t.Fatalf("loadRunState() error = %v", err)
	}
	if loaded.LastSuccessfulBackupRevision != 42 || loaded.LastSuccessfulOperation != "Backup" {
		t.Fatalf("loaded = %+v", loaded)
	}

	dirInfo, err := os.Stat(meta.StateDir)
	if err != nil {
		t.Fatalf("Stat(state dir) error = %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0700 {
		t.Fatalf("state dir perms = %04o, want 0700", got)
	}

	fileInfo, err := os.Stat(stateFilePath(meta, "homes", "onsite-usb"))
	if err != nil {
		t.Fatalf("Stat(state file) error = %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != 0600 {
		t.Fatalf("state file perms = %04o, want 0600", got)
	}
}

func TestRunStateExportedSubsystemWrappers(t *testing.T) {
	// TODO(#292): remove this wrapper-only coverage once workflow's
	// compatibility exports dissolve into their owning packages.
	meta := MetadataForLogDir("duplicacy-backup", "2.1.3", "now", t.TempDir())
	meta.StateDir = t.TempDir()

	wantPath := filepath.Join(meta.StateDir, "homes.onsite-usb.json")
	if got := StateFilePath(meta, "homes", "onsite-usb"); got != wantPath {
		t.Fatalf("StateFilePath() = %q, want %q", got, wantPath)
	}
	if _, err := LoadRunState(meta, "homes", "onsite-usb"); !os.IsNotExist(err) {
		t.Fatalf("LoadRunState() error = %v, want IsNotExist", err)
	}

	checkedAt := time.Date(2026, 4, 30, 10, 15, 0, 0, time.UTC)
	if err := UpdateHealthCheckState(meta, "homes", "onsite-usb", "verify", checkedAt); err != nil {
		t.Fatalf("UpdateHealthCheckState() error = %v", err)
	}
	loaded, err := LoadRunState(meta, "homes", "onsite-usb")
	if err != nil {
		t.Fatalf("LoadRunState() after update error = %v", err)
	}
	if loaded.LastVerifyAt != "2026-04-30T10:15:00Z" {
		t.Fatalf("LastVerifyAt = %q", loaded.LastVerifyAt)
	}
}

func TestSaveRunStateRestoresSudoOperatorOwnership(t *testing.T) {
	meta := MetadataForLogDir("duplicacy-backup", "9.1.0", "now", t.TempDir())
	meta.StateDir = t.TempDir()
	meta.HasProfileOwner = true
	meta.ProfileOwnerUID = 1026
	meta.ProfileOwnerGID = 100

	var calls []string
	previous := profileChown
	profileChown = func(path string, uid, gid int) error {
		calls = append(calls, filepath.Base(path))
		if uid != 1026 || gid != 100 {
			t.Fatalf("profileChown(%q, %d, %d), want uid 1026 gid 100", path, uid, gid)
		}
		return nil
	}
	t.Cleanup(func() { profileChown = previous })

	if err := saveRunState(meta, "homes", "onsite-usb", &RunState{LastRunResult: "success"}); err != nil {
		t.Fatalf("saveRunState() error = %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("profileChown calls = %v, want state dir and state file", calls)
	}
	if calls[0] != filepath.Base(meta.StateDir) || !strings.HasPrefix(calls[1], ".homes.onsite-usb.json.") {
		t.Fatalf("profileChown calls = %v", calls)
	}
}

func TestLoadRunState_DoesNotFallbackToLegacyLabelState(t *testing.T) {
	meta := MetadataForLogDir("duplicacy-backup", "2.1.3", "now", t.TempDir())
	meta.StateDir = t.TempDir()

	legacyPath := filepath.Join(meta.StateDir, "homes.json")
	if err := os.WriteFile(legacyPath, []byte(`{"label":"homes","last_successful_backup_revision":9}`), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := loadRunState(meta, "homes", "offsite-storj")
	if err == nil {
		t.Fatal("expected missing target state error")
	}
	if !os.IsNotExist(err) {
		t.Fatalf("error = %v, want IsNotExist", err)
	}
}

func TestMutateRunStateLoadsMutatesAndSaves(t *testing.T) {
	meta := MetadataForLogDir("duplicacy-backup", "2.1.3", "now", t.TempDir())
	meta.StateDir = t.TempDir()

	if err := mutateRunState(meta, "homes", "onsite-usb", func(state *RunState) error {
		state.LastRunResult = "success"
		state.LastSuccessfulOperation = "Backup"
		return nil
	}); err != nil {
		t.Fatalf("mutateRunState() error = %v", err)
	}
	if err := mutateRunState(meta, "homes", "onsite-usb", func(state *RunState) error {
		state.LastDoctorAt = "2026-04-20T12:00:00Z"
		return nil
	}); err != nil {
		t.Fatalf("mutateRunState() second error = %v", err)
	}

	loaded, err := loadRunState(meta, "homes", "onsite-usb")
	if err != nil {
		t.Fatalf("loadRunState() error = %v", err)
	}
	if loaded.LastSuccessfulOperation != "Backup" || loaded.LastDoctorAt != "2026-04-20T12:00:00Z" {
		t.Fatalf("loaded = %+v", loaded)
	}
}

func TestConcurrentStateUpdates(t *testing.T) {
	meta := MetadataForLogDir("tool", "", "", t.TempDir())
	meta.StateDir = t.TempDir()
	now := time.Now()
	events := make(chan error, 3)
	go func() { events <- UpdateHealthCheckState(meta, "homes", "s3", "chunks_success", now) }()
	go func() { events <- UpdateHealthCheckState(meta, "homes", "s3", "doctor", now) }()
	go func() {
		events <- mutateRunState(meta, "homes", "s3", func(s *RunState) error {
			s.LastSuccessfulBackupRevision = 30
			return nil
		})
	}()
	for range 3 {
		if err := <-events; err != nil {
			t.Fatal(err)
		}
	}
	later := now.Add(time.Hour)
	if err := UpdateHealthCheckState(meta, "homes", "s3", "verify_success", later); err != nil {
		t.Fatal(err)
	}
	if err := UpdateHealthCheckState(meta, "homes", "s3", "verify", later.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	state, err := loadRunState(meta, "homes", "s3")
	if err != nil || state.LastSuccessfulBackupRevision != 30 || state.LastDoctorAt == "" || state.LastSuccessfulChunkVerifyAt != formatReportTime(now) || state.LastSuccessfulVerifyAt != formatReportTime(later) || state.LastVerifyAt != formatReportTime(later.Add(time.Hour)) {
		t.Fatalf("state %+v: %v", state, err)
	}
}

func TestInterruptedStateWritePreservesOldJSON(t *testing.T) {
	meta := MetadataForLogDir("tool", "", "", t.TempDir())
	meta.StateDir = t.TempDir()
	if err := saveRunState(meta, "homes", "s3", &RunState{LastRunResult: "success"}); err != nil {
		t.Fatal(err)
	}
	orig := profileChown
	t.Cleanup(func() { profileChown = orig })
	meta.HasProfileOwner = true
	profileChown = func(path string, _, _ int) error {
		if path != meta.StateDir {
			return os.ErrPermission
		}
		return nil
	}
	if err := saveRunState(meta, "homes", "s3", &RunState{LastRunResult: "failed"}); err == nil {
		t.Fatal("expected failed temporary file ownership")
	}
	state, err := loadRunState(meta, "homes", "s3")
	if err != nil || state.LastRunResult != "success" {
		t.Fatalf("%+v %v", state, err)
	}
	entries, err := os.ReadDir(meta.StateDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("residual temp files: %v %v", entries, err)
	}
	if err := os.Mkdir(stateFilePath(meta, "homes", "s3")+".guard", 0700); err != nil {
		t.Fatal(err)
	}
	if err := UpdateHealthCheckState(meta, "homes", "s3", "verify", time.Now()); err == nil {
		t.Fatal("must not write without state lock")
	}
}
