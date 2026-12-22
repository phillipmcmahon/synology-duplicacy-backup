package duplicacy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
)

const (
	emptyManifest = `{"id":"data","revision":2403,"files":[]}`
	oneManifest   = `{"id":"data","revision":2403,"files":[{"path":"album/song","mode":420,"size":41,"time":42}]}`
)

func TestWalkRestoreManifest(t *testing.T) {
	const input = `Repository set to /test/{workspace}
Storage set to /test/storage

  {
  "chunks": ["aa","bb"], "lengths": [1234,5678],
  "end_time": 0, "extra": {"nested":[null,true,{"z":"hi"}]},
  "id":"data", "revision":2403, "tag":"",
  "files": [
    {"path":"album/","size":0,"mode":2147484141,"time":-5},
    {"path":"album/ö tab\tline\n","size":9876543210,"mode":0,"time":0,
     "attributes":{"key":"private"},"hash":"abc","content":"0:0:0:4"},
    {"path":"album/latest","mode":134218239,"link":"../original","time":50,"size":0}
  ]
}
`
	s, mock := newTestSetup(t, false, execpkg.MockResult{Stdout: input}, execpkg.MockResult{Stdout: emptyManifest})
	var entries []RestoreEntry
	visit := func(e RestoreEntry) error {
		entries = append(entries, e)
		return nil
	}
	ctx := t.Context()
	if err := s.WalkRestoreManifest(ctx, 2403, visit); err != nil {
		t.Fatal(err)
	}
	if err := s.WalkRestoreManifest(ctx, 2403, visit); err != nil {
		t.Fatal(err)
	}
	want := []RestoreEntry{
		{Path: "album/", Mode: 2147484141, Time: -5},
		{Path: "album/ö tab\tline\n", Size: 9876543210},
		{Path: "album/latest", Mode: 134218239, Link: "../original", Time: 50},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("unexpected entries: %#v", entries)
	}
	call := mock.Invocations[0]
	if call.Ctx != ctx || call.Dir != s.DuplicacyRoot || call.Cmd != "duplicacy" ||
		!reflect.DeepEqual(call.Args, []string{"-no-script", "cat", "-r", "2403"}) {
		t.Fatalf("unexpected invocation: %+v", call)
	}
}

func TestWalkRestoreManifestInvalid(t *testing.T) {
	tests := []string{
		"", "private", "preamble\n", "{1", `{"x":[1,`, `{"id":"data","revision":2403}`,
		`{"id":"other","revision":2403,"files":[]}`,
		`{"id":"data","revision":99,"files":[]}`,
		`{"files":[],"id":"data","revision":2403}`,
		`{"id":"data","id":"data","revision":2403,"files":[]}`,
		`{"id":"data","revision":2403,"revision":2403,"files":[]}`,
		`{"id":"data","revision":2403,"files":[],"files":[]}`,
		strings.TrimSuffix(emptyManifest, "}"), strings.TrimSuffix(emptyManifest, "]}"),
		emptyManifest + " private",
	}
	for _, files := range []string{
		"null", "{}", "[null]", `["private"]`, `[{}]`, `[{"mode":123,"path":"file"}]`,
		`[{"mode":null,"size":0,"time":0,"path":"file"}]`,
		`[{"mode":-1,"size":0,"time":0,"path":"file"}]`,
		`[{"mode":2281701376,"size":0,"time":0,"path":"dir/", "link":"target"}]`,
		`[{"mode":0,"size":-1,"time":0,"path":"file"}]`,
		`[{"mode":0,"size":0,"time":0,"path":"dir/"}]`,
		`[{"mode":134218239,"size":0,"time":0,"path":"sym"}]`,
		`[{"mode":0,"size":0,"time":0,"path":"file","link":"bad"}]`,
	} {
		tests = append(tests, strings.Replace(emptyManifest, "[]", files, 1))
	}
	for _, path := range []string{"", ".", "../file", "/absolute", "dir/../escape", "a//b", `a\u0000b`} {
		tests = append(tests, strings.Replace(oneManifest, "album/song", path, 1))
	}
	for _, input := range tests {
		s, _ := newTestSetup(t, false, execpkg.MockResult{Stdout: input})
		err := s.WalkRestoreManifest(t.Context(), 2403, func(RestoreEntry) error {
			t.Fatalf("visited entry in invalid input %q", input)
			return nil
		})
		if err != errInvalidManifest {
			t.Errorf("input %q: got %v, expected a sanitised error", input, err)
		}
	}
}

func TestWalkRestoreManifestFailure(t *testing.T) {
	s, mock := newTestSetup(t, true, execpkg.MockResult{Stdout: oneManifest, Stderr: "private", Err: errors.New("private")})
	never := func(RestoreEntry) error {
		t.Fatal("unexpected entry")
		return nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.WalkRestoreManifest(t.Context(), 2403, never); err != nil {
		t.Fatal(err)
	}
	s.DryRun = false
	if err := s.WalkRestoreManifest(ctx, 2403, never); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if err := s.WalkRestoreManifest(t.Context(), 0, never); err == nil || len(mock.Invocations) != 0 {
		t.Fatalf("invalid revision or unexpected command: %v", err)
	}
	if err := s.WalkRestoreManifest(t.Context(), 2403, never); err == nil || strings.Contains(err.Error(), "private") {
		t.Errorf("command error was lost or leaked: %v", err)
	}
}

func TestWalkRestoreManifestCancellation(t *testing.T) {
	input := strings.Replace(oneManifest, "}]}", `},{"path":"second","mode":0,"time":0,"size":0}]}`, 1)
	s, _ := newTestSetup(t, false, execpkg.MockResult{Stdout: input})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	err := s.WalkRestoreManifest(ctx, 2403, func(RestoreEntry) error {
		count++
		cancel()
		return nil
	})
	if count != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("visited %d entries, got %v", count, err)
	}
}

func TestWalkRestoreManifestStreamsBeforeExit(t *testing.T) {
	// The child never completes the array. Buffering until exit would time out.
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s' '" + strings.TrimSuffix(oneManifest, "]}") + "'\nexec sleep 10\n"
	if err := os.WriteFile(filepath.Join(dir, "duplicacy"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := execpkg.NewCommandRunner(nil, false)
	r.SetDebugCommands(false)
	s := NewWorkspaceSetup(dir, "test", false, r)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	sentinel := errors.New("stop")
	err := s.WalkRestoreManifest(ctx, 2403, func(e RestoreEntry) error { return sentinel })
	if err != sentinel {
		t.Fatalf("visitor error lost: %v", err)
	}
}

func TestManifestCommandCategoriesAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tc := range []struct{ name, script, want string }{
		{"missing", "echo 'Snapshot data at revision 2403 does not exist'; exit 100", "snapshot does not exist"},
		{"denied", "echo 'private: AccessDenied' >&2; exit 2", "storage access denied"},
		{"network", "echo 'Failed to download private' >&2; exit 1", "storage unavailable"},
		{"malformed", "echo '{\"id\":\"data\",\"revision\":2403,\"files\":['", "incomplete Duplicacy"},
		{"unknown", "echo private; exit 3", "native command failed"},
		{"after valid", "echo '" + emptyManifest + "'; exit 22", "native command failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "duplicacy"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			r := execpkg.NewCommandRunner(nil, false)
			r.SetDebugCommands(false)
			s := NewWorkspaceSetup(dir, "test", false, r)
			err := s.WalkRestoreManifest(t.Context(), 2403, func(RestoreEntry) error { t.Fatal("unexpected row"); return nil })
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("err=%v", err)
			}
		})
	}
	var diagnostic manifestDiagnostic
	data := make([]byte, 64*1024)
	for range 2 {
		n, err := diagnostic.Write(data)
		if err != nil || n != len(data) || len(diagnostic) != 4096 {
			t.Fatalf("reported %d, retained %d: %v", n, len(diagnostic), err)
		}
	}
	for _, name := range []string{"Bad�/file", "Bad\xff/file"} {
		s, _ := newTestSetup(t, false, execpkg.MockResult{Stdout: strings.Replace(oneManifest, "album/song", name, 1)})
		err := s.WalkRestoreManifest(t.Context(), 2403, func(e RestoreEntry) error {
			if e.Path != "Bad�/file" {
				t.Fatalf("path=%q", e.Path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
