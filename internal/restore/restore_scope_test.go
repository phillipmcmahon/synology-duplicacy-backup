package restore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
)

func TestScopedMatchingAndAmbiguousNames(t *testing.T) {
	paths := []string{"Band\\?/*", "Band\\?/Track", "Band\\?/*", "Ålbum\\*/*", "A Band With Spaces/Live", "A Band With Spaces/*"}
	reduced := distinctPickerPaths(paths)
	if !reflect.DeepEqual(reduced, []string{"Band\\?/*", "Ålbum\\*/*", "A Band With Spaces/*"}) {
		t.Fatalf("scopes %q", reduced)
	}
	jobs, index, err := indexSelections(append(reduced, "A?/*.flac", "Solo", "Solo"))
	mustDrill(t, err)
	for _, name := range []string{"Band?/", "Band?/Track", "BandX/Track", "Ålbum*/Title", "A Band With Spaces/Live", "AB/1.flac", "AB/1.flac.bak", "Solo", "Solos", ".duplicacy/cache", "Bad�/track"} {
		mustDrill(t, index.add(duplicacy.RestoreEntry{Path: name}))
	}
	if len(jobs) != 5 {
		t.Fatalf("jobs=%d", len(jobs))
	}
	for path, s := range jobs {
		expected := 1
		if path == "Band\\?/*" {
			expected = 2
		}
		if len(s.entries) != expected {
			t.Fatalf("%q: %+v", path, s.entries)
		}
	}
	for _, e := range []duplicacy.RestoreEntry{{Path: "Band?/Bad�"}, {Path: "Solo", Link: "Bad�"}} {
		if err := index.add(e); err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("entry=%+v, err=%v", e, err)
		}
	}
	if _, err := cleanRestorePath("   "); err == nil {
		t.Fatal("blank scope accepted")
	}
}

func TestManifestPickerScope(t *testing.T) {
	mock := execpkg.NewMockRunner(pickerManifestResult(t, "Empty/", "Sibling", "Bad�/Track"))
	ctx := &restoreExecutionContext{dup: duplicacy.NewWorkspaceSetup(t.TempDir(), "store", false, mock)}
	paths, _, err := pickerManifest(ctx, 2403, "Empty", defaultRestoreDeps())
	mustDrill(t, err)
	root, isDir := restoreSelectionRoot(paths, "Empty")
	if root != "Empty" || !isDir || len(paths) != 1 {
		t.Fatalf("paths=%q, dir=%t", paths, isDir)
	}
	for _, prefix := range []string{"Missing", "", "Bad�"} {
		ctx.dup.Runner = execpkg.NewMockRunner(pickerManifestResult(t, "Bad�/Track"))
		if _, _, err := pickerManifest(ctx, 2403, prefix, defaultRestoreDeps()); err == nil {
			t.Fatalf("picker accepted prefix %q", prefix)
		}
	}
}

func TestReadOnlyWorkspaceIdentity(t *testing.T) {
	workspace := t.TempDir()
	file := filepath.Join(workspace, ".duplicacy", "preferences")
	mustDrill(t, writeRestoreWorkspacePreferences(workspace, "music", nil))
	mustDrill(t, os.Chmod(file, 0660))
	plan := &Plan{}
	req := &RestoreRequest{Workspace: workspace}
	for _, field := range []string{"storage", "name", "id", "repository", ""} {
		line := map[string]string{"storage": "music", "name": "default", "id": "data", "repository": workspace}
		if field != "" {
			line[field] = "unrelated"
		}
		data, err := json.Marshal([]map[string]string{line})
		mustDrill(t, err)
		mustDrill(t, os.WriteFile(file, data, 0600))
		_, _, _, err = restoreWorkspaceForRead(req, plan, "music", testRuntime(), true, defaultRestoreDeps())
		if (err == nil) != (field == "") {
			t.Fatalf("mismatch %q, error %v", field, err)
		}
		info, err := os.Stat(file)
		mustDrill(t, err)
		if info.Mode().Perm() != 0660 {
			t.Fatal("listing repaired permissions")
		}
	}
}

type partialRunner struct {
	*execpkg.MockRunner
	cancel context.CancelFunc
}

func (r *partialRunner) RunInDir(ctx context.Context, dir, command string, args ...string) (string, string, error) {
	if len(args) > 1 && args[1] == "restore" {
		for _, arg := range args {
			if strings.Contains(arg, "first/") {
				return "", "", os.WriteFile(filepath.Join(dir, "first", "track"), []byte("1234"), 0)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "second", "track"), []byte("1234"), 0); err != nil {
			return "", "", err
		}
		if r.cancel != nil {
			r.cancel()
			return "", "", ctx.Err()
		}
		return "", "Failed to download a chunk", errors.New("transfer failed")
	}
	return r.MockRunner.RunInDir(ctx, dir, command, args...)
}

func TestSecondPathInterruptedOrFailed(t *testing.T) {
	for _, interrupted := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		root, dir := drillRoot(t)
		mustDrill(t, root.Mkdir("second", 0700))
		mustDrill(t, os.WriteFile(filepath.Join(dir, "second", "old"), []byte("old"), 0400))
		r := &partialRunner{MockRunner: execpkg.NewMockRunner(pickerManifestResult(t, "first/track", "second/track", "second/old"))}
		if interrupted {
			r.cancel = cancel
		}
		dup := duplicacy.NewWorkspaceSetup(dir, "music", false, r)
		job := restoreRunContext{paths: []string{"first/*", "second/*"}}
		_, err := job.restoreDrill(ctx, dup, 2403, job.paths[0])
		mustDrill(t, err)
		output, err := job.restoreDrill(ctx, dup, 2403, job.paths[1])
		if err == nil || errors.Is(err, context.Canceled) != interrupted || (!interrupted && !strings.Contains(output, "Failed to download")) {
			t.Fatalf("err %v output=%q", err, output)
		}
		for name, want := range map[string]os.FileMode{"first/track": 0600, "second/track": 0600, "second/old": 0400} {
			info, err := root.Stat(name)
			mustDrill(t, err)
			if info.Mode().Perm() != want {
				t.Fatalf("mode %q=%o", name, info.Mode().Perm())
			}
		}
		if len(r.Invocations) != 1 {
			t.Fatalf("manifest read %d times", len(r.Invocations))
		}
	}
}

func TestFailureCleanupRefusesUnknownFiles(t *testing.T) {
	root, dir := drillRoot(t)
	job := drillSelection{}
	for _, name := range []string{"folder/song", "replacement", "hard", "link", "unchanged"} {
		job.entries = append(job.entries, duplicacy.RestoreEntry{Path: name, Size: 1})
	}
	for _, name := range []string{"replacement", "unchanged", "target"} {
		mustDrill(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0))
	}
	mustDrill(t, job.prepare(t.Context(), root))
	mustDrill(t, root.Rename("replacement", "moved"))
	mustDrill(t, os.WriteFile(filepath.Join(dir, "replacement"), []byte("y"), 0400))
	mustDrill(t, root.Link("target", "hard"))
	mustDrill(t, root.Symlink("target", "link"))
	mustDrill(t, root.Rename("folder", "old"))
	mustDrill(t, root.Mkdir("folder", 0700))
	mustDrill(t, os.WriteFile(filepath.Join(dir, "folder", "song"), []byte("z"), 0))
	if err := job.recoverPartial(root, true); err == nil {
		t.Fatal("unknown replacements were accepted")
	}
	for name, want := range map[string]os.FileMode{"replacement": 0400, "target": 0, "folder/song": 0, "unchanged": 0} {
		info, err := root.Stat(name)
		mustDrill(t, err)
		if info.Mode().Perm() != want {
			t.Fatalf("unexpected chmod on %q", name)
		}
	}
}

// Benchmark the index and one pass over pre-decoded manifest rows. Native
// storage, network and directory creation time are intentionally excluded.
func BenchmarkManifestSelection(b *testing.B) {
	entries := make([]duplicacy.RestoreEntry, 100000)
	var sparse []string
	for i := range entries {
		entries[i].Path = fmt.Sprintf("Artist %04d/Album %02d/Track %02d.flac", i/100, (i/10)%10, i%10)
		if i%100 == 0 {
			sparse = append(sparse, entries[i].Path)
		}
	}
	for _, tc := range []struct {
		name  string
		paths []string
		want  int
	}{
		{"file", []string{entries[50].Path}, 1},
		{"three-artists", []string{"Artist 0001/*", "Artist 0333/*", "Artist 0999/*"}, 300},
		{"sparse-1000", sparse, len(sparse)},
		{"revision", []string{""}, len(entries)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				jobs, index, err := indexSelections(tc.paths)
				if err != nil {
					b.Fatal(err)
				}
				for _, entry := range entries {
					if err := index.add(entry); err != nil {
						b.Fatal(err)
					}
				}
				n := 0
				for _, job := range jobs {
					n += len(job.entries)
				}
				if n != tc.want {
					b.Fatalf("matched %d", n)
				}
			}
		})
	}
}
