package workflow

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
)

// Opt in with DUPLICACY_NATIVE_TEST=1. This uses only a fresh, unencrypted
// local fixture and needs Duplicacy 3.3.1, Python 3 and liblz4 on Linux.
func TestNativeTwoPruneCycles(t *testing.T) {
	if os.Getenv("DUPLICACY_NATIVE_TEST") != "1" {
		t.Skip("native Duplicacy fixture disabled")
	}
	t.Setenv("HOME", t.TempDir())
	src, store := t.TempDir(), t.TempDir()
	native := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("duplicacy", args...)
		cmd.Dir = src
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("duplicacy %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	native("init", "data", store)
	track := filepath.Join(src, "track")
	backup := func(n int) {
		t.Helper()
		if err := os.WriteFile(track, []byte(fmt.Sprintf("track-%d", n)), 0600); err != nil {
			t.Fatal(err)
		}
		native("backup", "-hash")
	}
	backup(1)
	backup(2)
	// Advance only the age of the first test revision beyond -keep 0:1.
	// Leave its file and chunk references unchanged.
	age := exec.Command("python3", "-c", ageTestRevision, filepath.Join(store, "snapshots", "data", "1"))
	if out, err := age.CombinedOutput(); err != nil {
		t.Fatalf("age test revision: %v %s", err, out)
	}
	meta := MetadataForLogDir("tool", "", "", t.TempDir())
	meta.StateDir = t.TempDir()
	run := func(preview, interrupt bool) *Executor {
		t.Helper()
		plan := &Plan{
			Request: PlanRequest{DoPrune: true, DryRun: preview, NeedsDuplicacySetup: true, OperationMode: "Prune", Verbose: true},
			Config:  PlanConfig{BackupLabel: "music", StorageName: "test", PruneArgs: []string{"-keep", "0:1"}, PruneArgsDisplay: "-keep 0:1", SafePruneMaxDeleteCount: 10, SafePruneMaxDeletePercent: 100},
			Paths:   PlanPaths{WorkRoot: filepath.Join(t.TempDir(), "job"), RepositoryPath: src, BackupTarget: store}}
		log := testLogger(t)
		var runner execpkg.Runner = execpkg.NewCommandRunner(log, false)
		if interrupt {
			runner = &interruptPrune{runner}
		}
		e := NewExecutor(meta, testRuntime(), log, runner, plan)
		if code := e.Run(); (code == 0) == interrupt {
			t.Fatalf("job code %d, report %+v", code, e.Report())
		}
		if _, err := os.Stat(plan.Paths.WorkRoot); !os.IsNotExist(err) {
			t.Fatalf("workspace remained: %v", err)
		}
		return e
	}
	fossilCount := func() int {
		count := 0
		if err := filepath.WalkDir(store, func(path string, d fs.DirEntry, err error) error {
			if strings.HasSuffix(path, ".fsl") {
				count++
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if p := run(true, false).lastPrunePreview; p.DeleteCount != 1 || p.TotalRevisions != 2 || fossilCount() != 0 {
		t.Fatalf("bad first preview: %+v", p)
	}
	run(false, false)
	initial := fossilCount()
	if initial == 0 {
		t.Fatal("expected fossils after first prune")
	}
	// Duplicacy compares whole-second end times and requires a later backup.
	time.Sleep(time.Second)
	backup(3)
	preview := run(true, false).lastPrunePreview
	if !strings.Contains(preview.Output, "Fossil collection 1 found") || fossilCount() != initial {
		t.Fatalf("lost/mutated fossils on preview: %+v", preview)
	}
	run(false, true)
	if fossilCount() != initial {
		t.Fatal("interrupted apply changed fossils")
	}
	run(false, false)
	if n := fossilCount(); n != 0 {
		t.Fatalf("%d fossils remain", n)
	}
	for _, n := range []int{2, 3} {
		if err := os.Remove(track); err != nil {
			t.Fatal(err)
		}
		native("restore", "-hash", "-r", fmt.Sprint(n))
		if data, err := os.ReadFile(track); err != nil || string(data) != fmt.Sprintf("track-%d", n) {
			t.Fatalf("restore %d: %q %v", n, data, err)
		}
	}
}

type interruptPrune struct{ execpkg.Runner }

func (r *interruptPrune) RunInDir(ctx context.Context, dir, cmd string, args ...string) (string, string, error) {
	if len(args) > 1 && args[0] == "-log" && args[1] == "prune" {
		return "", "", errors.New("interrupted before applying")
	}
	return r.Runner.RunInDir(ctx, dir, cmd, args...)
}

const ageTestRevision = `
import ctypes, json, pathlib, struct, sys
path = pathlib.Path(sys.argv[1])
raw = path.read_bytes()
assert raw[:4] == b'LZ4 '
size = struct.unpack('<I', raw[4:8])[0]
assert 0 < size < 1024 * 1024
lz4 = ctypes.CDLL('liblz4.so.1')
buf = ctypes.create_string_buffer(size)
assert lz4.LZ4_decompress_safe(raw[8:], buf, len(raw)-8, size) == size
snapshot = json.loads(buf.raw)
assert snapshot['revision'] == 1 and snapshot['id'] == 'data'
for key in ('start_time', 'end_time'):
    snapshot[key] -= 3 * 86400
body = json.dumps(snapshot, separators=(',', ':')).encode()
buf = ctypes.create_string_buffer(lz4.LZ4_compressBound(len(body)))
n = lz4.LZ4_compress_default(body, buf, len(body), len(buf))
assert n > 0
path.write_bytes(b'LZ4 ' + struct.pack('<I',len(body)) + buf.raw[:n])
`
