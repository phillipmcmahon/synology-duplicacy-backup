package workflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/lock"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflowcore"
)

var profileChown = os.Chown

type RunState = workflowcore.RunState

func stateFilePath(meta Metadata, label string, storageName string) string {
	return workflowcore.StateFilePath(meta, label, storageName)
}

// StateFilePath returns the profile state file path for report-only command
// subsystems.
func StateFilePath(meta Metadata, label string, storageName string) string {
	return stateFilePath(meta, label, storageName)
}

func loadRunState(meta Metadata, label, storageName string) (*RunState, error) {
	return workflowcore.LoadRunState(meta, label, storageName)
}

// LoadRunState reads prior run state for report-only command subsystems.
func LoadRunState(meta Metadata, label, storageName string) (*RunState, error) {
	return loadRunState(meta, label, storageName)
}

func saveRunState(meta Metadata, label, storageName string, state *RunState) error {
	if state == nil {
		return nil
	}
	if err := preparePrivateDirectory(meta, meta.StateDir); err != nil {
		return err
	}
	state.Label = label
	state.Storage = storageName
	body, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode state file: %w", err)
	}
	body = append(body, '\n')
	path := stateFilePath(meta, label, storageName)
	return writePrivateFile(meta, path, bytes.NewReader(body))
}

func preparePrivateDirectory(meta Metadata, path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	if st, err := os.Lstat(path); err != nil || !st.IsDir() {
		return fmt.Errorf("not a private directory: %s", path)
	}
	if err := os.Chmod(path, 0700); err != nil {
		return err
	}
	return chownProfilePath(meta, path)
}

// writePrivateFile publishes only complete files. The temporary file is
// created on the destination filesystem to keep rename atomic.
func writePrivateFile(meta Metadata, path string, body io.Reader) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = io.Copy(tmp, body); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := chownProfilePath(meta, tmp.Name()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func chownProfilePath(meta Metadata, path string) error {
	if !meta.HasProfileOwner {
		return nil
	}
	if err := profileChown(path, meta.ProfileOwnerUID, meta.ProfileOwnerGID); err != nil {
		return fmt.Errorf("failed to set profile ownership on %s to %d:%d: %w", path, meta.ProfileOwnerUID, meta.ProfileOwnerGID, err)
	}
	return nil
}

func updateRunState(meta Metadata, plan *Plan, report *RunReport, backupRevision int) error {
	if plan == nil || report == nil || plan.Config.BackupLabel == "" {
		return nil
	}

	return mutateRunState(meta, plan.Config.BackupLabel, plan.TargetName(), func(state *RunState) error {
		state.LastRunStartedAt = report.StartedAt
		state.LastRunCompletedAt = report.CompletedAt
		state.LastRunResult = report.Result
		if report.Result == "success" {
			state.LastSuccessfulRunAt = report.CompletedAt
			state.LastSuccessfulOperation = report.Operation
			state.LastFailureSummary = ""
			if backupRevision > 0 {
				state.LastSuccessfulBackupRevision = backupRevision
				state.LastSuccessfulBackupAt = report.CompletedAt
			}
		} else if report.FailureMessage != "" {
			state.LastFailureSummary = report.FailureMessage
		}
		return nil
	})
}

func updateHealthCheckState(meta Metadata, label, target string, checkType string, checkedAt time.Time) error {
	if label == "" {
		return nil
	}
	return mutateRunState(meta, label, target, func(state *RunState) error {
		formatted := formatReportTime(checkedAt)
		switch checkType {
		case "status":
			state.LastStatusAt = formatted
		case "doctor":
			state.LastDoctorAt = formatted
		case "verify", "verify_success", "chunks_success":
			state.LastVerifyAt = formatted
			if checkType != "verify" {
				state.LastSuccessfulVerifyAt = formatted
			}
			if checkType == "chunks_success" {
				state.LastSuccessfulChunkVerifyAt = formatted
			}
		}
		return nil
	})
}

// UpdateHealthCheckState records health command recency for the extracted
// health subsystem while keeping state mutation ownership in workflow.
func UpdateHealthCheckState(meta Metadata, label, target string, checkType string, checkedAt time.Time) error {
	return updateHealthCheckState(meta, label, target, checkType, checkedAt)
}

func mutateRunState(meta Metadata, label, target string, mutate func(*RunState) error) error {
	if err := preparePrivateDirectory(meta, meta.StateDir); err != nil {
		return err
	}
	guard, err := lock.Guard(stateFilePath(meta, label, target)+".guard", meta.ProfileOwnerUID, meta.ProfileOwnerGID, meta.HasProfileOwner, true)
	if err != nil {
		return fmt.Errorf("lock run state: %w", err)
	}
	defer guard.Close()
	state := &RunState{}
	if existing, err := loadRunState(meta, label, target); err == nil {
		state = existing
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if mutate != nil {
		if err := mutate(state); err != nil {
			return err
		}
	}
	return saveRunState(meta, label, target, state)
}
