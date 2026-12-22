package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRollbackCheckOnlySelectsNewestPreviousRetainedVersion(t *testing.T) {
	executablePath, _ := managedExecutableLayout(t, "6.0.0")
	installRoot := filepath.Dir(mustEvalSymlinks(t, executablePath))
	writeFile(t, filepath.Join(installRoot, "duplicacy-backup_5.1.1_linux_amd64"), "#!/bin/sh\n", 0755)
	writeFile(t, filepath.Join(installRoot, "duplicacy-backup_4.9.0_linux_amd64"), "#!/bin/sh\n", 0755)

	updater := New("duplicacy-backup", "6.0.0", testRuntime(executablePath))
	result, err := updater.RollbackResult(RollbackOptions{CheckOnly: true})
	if err != nil {
		t.Fatalf("RollbackResult() error = %v", err)
	}
	if !strings.Contains(result.Output, "Current Version") ||
		!strings.Contains(result.Output, "v6.0.0") ||
		!strings.Contains(result.Output, "Target Version") ||
		!strings.Contains(result.Output, "v5.1.1") ||
		!strings.Contains(result.Output, "Ready to rollback") {
		t.Fatalf("output = %q", result.Output)
	}
}

func TestRollbackActivatesExplicitRetainedVersion(t *testing.T) {
	executablePath, _ := managedExecutableLayout(t, "6.0.0")
	installRoot := filepath.Dir(mustEvalSymlinks(t, executablePath))
	targetName := "duplicacy-backup_5.1.1_linux_amd64"
	writeFile(t, filepath.Join(installRoot, targetName), "#!/bin/sh\n", 0755)

	updater := New("duplicacy-backup", "6.0.0", testRuntime(executablePath))
	result, err := updater.RollbackResult(RollbackOptions{RequestedVersion: "v5.1.1", Yes: true})
	if err != nil {
		t.Fatalf("RollbackResult() error = %v", err)
	}
	currentTarget, err := os.Readlink(filepath.Join(installRoot, "current"))
	if err != nil {
		t.Fatalf("Readlink(current) error = %v", err)
	}
	if currentTarget != targetName {
		t.Fatalf("current target = %q, want %q", currentTarget, targetName)
	}
	if !strings.Contains(result.Output, "Rolled back") ||
		!strings.Contains(result.Output, "Activated:") {
		t.Fatalf("output = %q", result.Output)
	}
}

func TestRollbackActivationRequiresYesWhenNonInteractive(t *testing.T) {
	executablePath, _ := managedExecutableLayout(t, "6.0.0")
	installRoot := filepath.Dir(mustEvalSymlinks(t, executablePath))
	writeFile(t, filepath.Join(installRoot, "duplicacy-backup_5.1.1_linux_amd64"), "#!/bin/sh\n", 0755)

	updater := New("duplicacy-backup", "6.0.0", testRuntime(executablePath))
	_, err := updater.RollbackResult(RollbackOptions{})
	if err == nil || !strings.Contains(err.Error(), "requires --yes") {
		t.Fatalf("RollbackResult() err = %v", err)
	}
}

func TestRollbackFailsWhenNoPreviousVersionRetained(t *testing.T) {
	executablePath, _ := managedExecutableLayout(t, "6.0.0")
	updater := New("duplicacy-backup", "6.0.0", testRuntime(executablePath))
	_, err := updater.RollbackResult(RollbackOptions{CheckOnly: true})
	if err == nil || !strings.Contains(err.Error(), "no previous retained version") {
		t.Fatalf("RollbackResult() err = %v", err)
	}
}

func TestRollbackRejectsActiveExplicitVersion(t *testing.T) {
	executablePath, _ := managedExecutableLayout(t, "6.0.0")
	updater := New("duplicacy-backup", "6.0.0", testRuntime(executablePath))
	_, err := updater.RollbackResult(RollbackOptions{CheckOnly: true, RequestedVersion: "v6.0.0"})
	if err == nil || !strings.Contains(err.Error(), "already active") {
		t.Fatalf("RollbackResult() err = %v", err)
	}
}

func mustEvalSymlinks(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q) error = %v", path, err)
	}
	return resolved
}

func TestRollbackRequiresManagedLinkChain(t *testing.T) {
	stable, active := managedExecutableLayout(t, "11.0.6")
	if err := os.Remove(stable); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(active, stable); err != nil {
		t.Fatal(err)
	}
	u := New("duplicacy-backup", "11.0.6", testRuntime(stable))
	if _, err := u.detectManagedLayout(); err == nil {
		t.Fatal("accepted direct link")
	}
	if _, err := u.RollbackResult(RollbackOptions{CheckOnly: true}); err == nil || !strings.Contains(err.Error(), "through current") {
		t.Fatalf("accepted direct rollback: %v", err)
	}
	if linksDirectlyTo(active, active) {
		t.Error("accepted regular file as a link")
	}
}

func TestRollbackFiltersTargetsAndComparesReleaseVersions(t *testing.T) {
	stable, active := managedExecutableLayout(t, "11.0.6")
	dir := filepath.Dir(active)
	installed := func(version, arch string) string {
		return filepath.Join(dir, "duplicacy-backup_"+version+"_linux_"+arch)
	}
	u := New("duplicacy-backup", "11.0.6", testRuntime(stable))
	writeFile(t, installed("11.0.7", "amd64"), "staged", 0755)
	writeFile(t, installed("11.0.5", "arm64"), "foreign", 0755)
	writeFile(t, installed("11.0.4", "amd64"), "not executable", 0644)
	writeFile(t, installed("11.0.3", "amd64"), "", 0755)
	if err := os.Symlink(active, installed("11.0.2", "amd64")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(installed("11.0.1", "amd64"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := u.RollbackResult(RollbackOptions{Yes: true}); err == nil || !strings.Contains(err.Error(), "no previous") {
		t.Fatalf("unexpected activation: %v", err)
	}
	for _, version := range []string{"11.0.5", "11.0.4", "11.0.3", "11.0.2", "11.0.1", "v"} {
		if _, err := u.RollbackResult(RollbackOptions{RequestedVersion: version, Yes: true}); err == nil {
			t.Errorf("accepted %s", version)
		}
	}
	if got := mustEvalSymlinks(t, stable); got != active {
		t.Fatalf("stable moved: %s", got)
	}
	for _, version := range []string{"11.0.6-rc.10", "11.0.6-rc.2", "11.0.0", "10.99.9"} {
		writeFile(t, installed(version, "amd64"), "release", 0755)
	}
	if _, err := u.RollbackResult(RollbackOptions{Yes: true}); err != nil {
		t.Fatal(err)
	}
	if got := mustEvalSymlinks(t, stable); got != installed("11.0.6-rc.10", "amd64") {
		t.Errorf("wrong previous version: %s", got)
	}
	if _, err := u.RollbackResult(RollbackOptions{RequestedVersion: "v11.0.0", Yes: true}); err != nil {
		t.Fatal(err)
	}
	if got := mustEvalSymlinks(t, stable); got != installed("11.0.0", "amd64") {
		t.Errorf("wrong explicit selection: %s", got)
	}
}

func TestRollbackRechecksTargetBeforeActivation(t *testing.T) {
	stable, active := managedExecutableLayout(t, "11.0.6")
	target := filepath.Join(filepath.Dir(active), "duplicacy-backup_11.0.5_linux_amd64")
	writeFile(t, target, "previous", 0755)
	u := New("duplicacy-backup", "11.0.6", testRuntime(stable))
	plan, err := u.buildRollbackPlan(RollbackOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := activateRollback(plan); err == nil {
		t.Fatal("accepted stale plan")
	}
	if got := mustEvalSymlinks(t, stable); got != active {
		t.Fatalf("stable moved: %s", got)
	}
}

func TestSwitchCurrentLeavesNoTemporaryLinksOnFailure(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "current")
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	if err := switchCurrent(blocker, "previous"); err == nil {
		t.Fatal("overwrote directory")
	}
	if err := switchCurrent(filepath.Join(root, "absent", "current"), "previous"); err == nil {
		t.Fatal("missing parent accepted")
	}
	if err := switchCurrent(blocker, ""); err == nil {
		t.Fatal("empty target accepted")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("left temporary links: %v, %v", entries, err)
	}
}

func TestRollbackChecksPlatform(t *testing.T) {
	stable, _ := managedExecutableLayout(t, "11.0.6")
	rt := testRuntime(stable)
	for _, arch := range []string{"arm", "arm64", "unknown"} {
		rt.GOARCH = arch
		if _, err := New("duplicacy-backup", "11.0.6", rt).detectManagedLayout(); err == nil {
			t.Errorf("amd64 active on %s", arch)
		}
	}
}
