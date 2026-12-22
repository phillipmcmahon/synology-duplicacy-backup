package restore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
)

const restoreArchivePath = "phillipmcmahon/code/duplicacy-backup/archive/v5.0.0/duplicacy-backup_5.0.0_linux_armv7.tar.gz"

// Model directory entries with no owner traversal bits, as in a DSM snapshot.
// Only the wrapper can create the empty directory when native restore skips dirs.
var restoreFixturePaths = []string{
	"docs/", "music/", "phillipmcmahon/",
	"docs/manual.pdf", "docs/readme.md", "docs/empty/",
	"music/song.flac",
	"phillipmcmahon/code/", "phillipmcmahon/code/duplicacy-backup/",
	"phillipmcmahon/code/duplicacy-backup/archive/",
	"phillipmcmahon/code/duplicacy-backup/archive/v5.0.0/",
	restoreArchivePath,
}

func restoreManifestResult(t *testing.T) execpkg.MockResult {
	t.Helper()
	return pickerManifestResult(t, restoreFixturePaths...)
}

func pickerManifestResult(t *testing.T, paths ...string) execpkg.MockResult {
	t.Helper()
	var entries []map[string]any
	for _, path := range paths {
		mode, size := os.FileMode(0600), 4
		if strings.HasSuffix(path, "/") {
			mode, size = os.ModeDir, 0
		}
		entries = append(entries, map[string]any{
			"path": path, "mode": mode, "size": size, "time": 1700000000,
		})
	}
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return execpkg.MockResult{Stdout: `{"id":"data","revision":2403,"files":` + string(data) + "}"}
}

type restoreJobRunner struct{ *execpkg.MockRunner }

func newRestoreJobRunner(results ...execpkg.MockResult) *restoreJobRunner {
	return &restoreJobRunner{execpkg.NewMockRunner(results...)}
}

// Replay Duplicacy's first-match regex rules independently of the wrapper.
// Require the wrapper to have prepared each parent before the simulated write.
func (r *restoreJobRunner) RunInDir(ctx context.Context, dir, cmd string, args ...string) (string, string, error) {
	out, stderr, err := r.MockRunner.RunInDir(ctx, dir, cmd, args...)
	if err != nil || len(args) < 2 || args[0] != "-no-script" || args[1] != "restore" {
		return out, stderr, err
	}
	separator := slices.Index(args, "--")
	if separator < 0 {
		return "", "", fmt.Errorf("missing restore filters in %q", args)
	}
	for _, path := range restoreFixturePaths {
		include := true
		for _, rule := range args[separator+1:] {
			if !strings.HasPrefix(rule, "i:") && !strings.HasPrefix(rule, "e:") {
				return "", "", fmt.Errorf("unexpected restore filter %q", rule)
			}
			match, err := regexp.MatchString(rule[2:], path)
			if err != nil {
				return "", "", err
			}
			if match {
				include = rule[0] == 'i'
				break
			}
		}
		if !include {
			continue
		}
		if strings.HasSuffix(path, "/") {
			return "", "", fmt.Errorf("native restore would replay directory metadata on %q", path)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte("data"), 0600); err != nil {
			return "", "", err
		}
	}
	return out, stderr, nil
}

func assertRestoreJob(t *testing.T, r *restoreJobRunner, workspace string, prefix []string, scopes ...string) {
	t.Helper()
	calls := r.Invocations
	if len(calls) != len(prefix)+1+len(scopes) {
		t.Fatalf("expected %d listing commands, one manifest and %d restore commands, got %#v", len(prefix), len(scopes), calls)
	}
	for i, want := range prefix {
		if calls[i].Cmd != "duplicacy" || strings.Join(calls[i].Args, " ") != want {
			t.Fatalf("listing call %d = %#v, want %q", i, calls[i], want)
		}
	}
	expected := [][]string{{"-no-script", "cat", "-r", "2403"}}
	for _, scope := range scopes {
		args := []string{"-no-script", "restore", "-r", "2403", "-stats", "-ignore-owner", "-hash", "--", "e:/$", `e:^\.duplicacy(/|$)`}
		if scope != "" {
			args = append(args, "i:(?s)^"+scope+"$", "e:.*")
		}
		expected = append(expected, args)
	}
	for i, want := range expected {
		call := calls[len(prefix)+i]
		if call.Ctx == nil || call.Cmd != "duplicacy" || call.Dir != workspace || !slices.Equal(call.Args, want) {
			t.Fatalf("job call %d = %#v, want duplicacy %q in %q with a context", i, call, want, workspace)
		}
	}
}
