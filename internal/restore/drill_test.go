package restore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
)

func mustDrill(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func drillRoot(t *testing.T) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	mustDrill(t, err)
	t.Cleanup(func() { _ = r.Close() })
	return r, dir
}

func TestRestoreDSMModeZeroParents(t *testing.T) {
	root, workspace := drillRoot(t)
	const artist = "music/2Band"
	const album = artist + "/Greatest Hits"
	const track = album + "/Disc 1/01.flac"
	stamp := time.Date(1977, 11, 4, 4, 12, 17, 0, time.UTC).Unix()
	directory := uint32(os.ModeDir)
	s := drillSelection{entries: []duplicacy.RestoreEntry{
		{Path: artist + "/", Mode: directory, Time: stamp},
		{Path: album + "/", Mode: directory, Time: stamp},
		{Path: album + "/Empty/", Mode: directory, Time: stamp},
		{Path: track, Mode: 0, Size: 4, Time: stamp},
		{Path: album + "/play", Mode: 0755, Size: 0, Time: stamp},
	}}
	// A failed legacy restore can leave both parent and child at 000.
	mustDrill(t, os.MkdirAll(filepath.Join(workspace, album), 0700))
	mustDrill(t, root.Chmod(album, 0))
	mustDrill(t, root.Chmod(artist, 0))
	mustDrill(t, root.Mkdir("music/Other", 0750))
	mustDrill(t, root.Chmod("music/Other", 0750))
	mustDrill(t, s.prepare(t.Context(), root))
	mustDrill(t, os.WriteFile(filepath.Join(workspace, track), []byte("song"), 0))
	mustDrill(t, os.WriteFile(filepath.Join(workspace, album, "play"), nil, 0755))
	mustDrill(t, s.finish(t.Context(), root))
	for name, want := range map[string]os.FileMode{
		artist: 0700, album: 0700, album + "/Disc 1": 0700, album + "/Empty": 0700,
		track: 0600, album + "/play": 0700, "music/Other": 0750,
	} {
		info, err := root.Stat(name)
		mustDrill(t, err)
		if info.Mode().Perm() != want {
			t.Fatalf("%s mode = %o, want %o", name, info.Mode().Perm(), want)
		}
		if (name == artist || name == album) && info.ModTime().Unix() != stamp {
			t.Fatalf("lost original directory time for %s", name)
		}
	}
	body, err := os.ReadFile(filepath.Join(workspace, track))
	mustDrill(t, err)
	if string(body) != "song" {
		t.Fatal("track data changed")
	}
}

func TestRestoreDrillRefusesUnverifiedOutput(t *testing.T) {
	root, workspace := drillRoot(t)
	leaf := duplicacy.RestoreEntry{Path: "track", Size: 4}
	s := drillSelection{entries: []duplicacy.RestoreEntry{leaf}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(s.prepare(ctx, root), context.Canceled) || !errors.Is(s.finish(ctx, root), context.Canceled) {
		t.Fatal("cancellation ignored")
	}
	if s.finish(t.Context(), root) == nil {
		t.Fatal("missing track accepted")
	}
	mustDrill(t, os.WriteFile(filepath.Join(workspace, "track"), []byte("abc"), 0600))
	if s.finish(t.Context(), root) == nil {
		t.Fatal("truncated track accepted")
	}
	leaf.Size = 0
	if s.checkLeaf(root, leaf, true) == nil {
		t.Fatal("nonempty file would be truncated")
	}
	s.entries = []duplicacy.RestoreEntry{{Path: "track/", Mode: uint32(os.ModeDir)}}
	if s.finish(t.Context(), root) == nil {
		t.Fatal("file accepted as directory")
	}
}

func TestDrillRefusesLinkRedirection(t *testing.T) {
	root, workspace := drillRoot(t)
	outside := t.TempDir()
	file := filepath.Join(outside, "track")
	mustDrill(t, os.WriteFile(file, []byte("data"), 0400))
	mustDrill(t, os.Symlink(outside, filepath.Join(workspace, "artist")))
	mustDrill(t, os.Symlink(file, filepath.Join(workspace, "shortcut")))
	mustDrill(t, os.Link(file, filepath.Join(workspace, "hardlink")))
	for _, name := range []string{"artist/track", "shortcut", "hardlink"} {
		s := drillSelection{entries: []duplicacy.RestoreEntry{{Path: name, Size: 4}}}
		if s.prepare(t.Context(), root) == nil {
			t.Fatalf("unsafe preparation of %s", name)
		}
	}
	link := duplicacy.RestoreEntry{Path: "shortcut", Link: file, Mode: uint32(os.ModeSymlink)}
	s := drillSelection{entries: []duplicacy.RestoreEntry{link}}
	mustDrill(t, s.prepare(t.Context(), root))
	mustDrill(t, s.finish(t.Context(), root))
	duplicate := drillSelection{entries: []duplicacy.RestoreEntry{link, link}}
	if duplicate.prepare(t.Context(), root) == nil {
		t.Fatal("duplicate link path accepted")
	}
	s.entries[0].Link = "unexpected"
	if s.finish(t.Context(), root) == nil {
		t.Fatal("accepted wrong link target")
	}
	s.entries = append(s.entries, duplicacy.RestoreEntry{Path: "shortcut/file"})
	if s.prepare(t.Context(), root) == nil {
		t.Fatal("accepted link as parent")
	}
	old := profileChown
	profileChown = func(name string, _, _ int) error {
		if name == filepath.Join(workspace, "hardlink") {
			t.Fatal("attempted hardlink chown")
		}
		return nil
	}
	t.Cleanup(func() { profileChown = old })
	if err := restoreWorkspaceProfileOwnership(Metadata{HasProfileOwner: true}, workspace); err == nil || !strings.Contains(err.Error(), "hard link") {
		t.Fatalf("unexpected ownership outcome: %v", err)
	}
	st, err := os.Stat(file)
	mustDrill(t, err)
	if st.Mode().Perm() != 0400 {
		t.Fatal("changed external file permissions")
	}
}

func TestRestoreDrillScopesAndFailures(t *testing.T) {
	for _, name := range []string{"[Mix] (1977)+$/01.flac", "@songs/#1", "-all", "e:.hidden", "A Band With Spaces/O'Brien"} {
		re := regexp.MustCompile(drillPattern(name))
		if !re.MatchString(name) || re.MatchString("other/"+name) || re.MatchString(name+"/x") {
			t.Fatalf("scope changed: %s", name)
		}
	}
	pattern := regexp.MustCompile(drillPattern("music/2Band/*"))
	if !pattern.MatchString("music/2Band/") || !pattern.MatchString("music/2Band/Album/01") || pattern.MatchString("music/2BandX/01") {
		t.Fatal("wrong artist selection")
	}
	if !regexp.MustCompile(drillPattern("track?.flac")).MatchString("track1.flac") {
		t.Fatal("single wildcard failed")
	}
	dir := t.TempDir()
	valid := execpkg.MockResult{Stdout: `{"id":"data","revision":1,"files":[{"path":".duplicacy/preferences","size":1,"time":1,"mode":0},{"path":"song","size":3,"time":1,"mode":0}]}`}
	for _, tc := range []struct {
		name, scope, diagnostic string
		manifest, restore       execpkg.MockResult
		calls                   int
	}{
		{"reserved", ".duplicacy/*", "no entries matched", valid, execpkg.MockResult{}, 1},
		{"missing", "album/*", "no entries matched", valid, execpkg.MockResult{}, 1},
		{"incomplete", "", "read restore manifest", execpkg.MockResult{Stdout: `{"id":"data","revision":1,"files":[`}, execpkg.MockResult{}, 1},
		{"false success", "song", "check restored workspace", valid, execpkg.MockResult{}, 2},
		{"data error", "", "failed to restore", valid, execpkg.MockResult{Err: errors.New("read"), Stderr: "Failed to download the chunk: unexpected EOF"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := execpkg.NewMockRunner(tc.manifest, tc.restore)
			job := restoreRunContext{}
			out, err := job.restoreDrill(t.Context(), duplicacy.NewWorkspaceSetup(dir, "store", false, mock), 1, tc.scope)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) || len(mock.Invocations) != tc.calls || out != tc.restore.Stderr {
				t.Fatalf("output %q, err %v, calls %d", out, err, len(mock.Invocations))
			}
		})
	}
}

func TestRestoreWorkspaceRejectsAliasesAndRedirectedPreferences(t *testing.T) {
	base := t.TempDir()
	source, alias := filepath.Join(base, "music"), filepath.Join(base, "alias")
	mustDrill(t, os.Mkdir(source, 0700))
	mustDrill(t, os.Symlink(source, alias))
	for _, workspace := range []string{alias, filepath.Join(alias, "sub", "job"), base} {
		if err := validateRestoreWorkspace(workspace, source); err == nil {
			t.Fatalf("accepted %s", workspace)
		}
	}
	job := filepath.Join(base, "job")
	mustDrill(t, os.Mkdir(job, 0700))
	admin := filepath.Join(job, ".duplicacy")
	mustDrill(t, os.Symlink(source, admin))
	if prepareRestoreWorkspace(job, "store", nil) == nil {
		t.Fatal("accepted symlinked .duplicacy")
	}
	mustDrill(t, os.Remove(admin))
	mustDrill(t, os.Mkdir(admin, 0700))
	prefs := filepath.Join(admin, "preferences")
	mustDrill(t, os.Symlink(filepath.Join(source, "preferences"), prefs))
	if prepareRestoreWorkspace(job, "store", nil) == nil {
		t.Fatal("accepted symlinked preferences")
	}
	mustDrill(t, os.Remove(prefs))
	for _, repository := range []string{source, job, ""} {
		body, err := json.Marshal([]map[string]string{{"name": "default", "id": "data", "repository": repository, "storage": "store"}})
		mustDrill(t, err)
		mustDrill(t, os.WriteFile(prefs, body, 0600))
		if (prepareRestoreWorkspace(job, "store", nil) == nil) != (repository != source) {
			t.Fatalf("wrong preference validation for %q", repository)
		}
		if prepareRestoreWorkspace(job, "other", nil) == nil {
			t.Fatal("accepted wrong storage")
		}
	}
	children, err := os.ReadDir(source)
	mustDrill(t, err)
	if len(children) > 0 {
		t.Fatal("live source was modified")
	}
}
