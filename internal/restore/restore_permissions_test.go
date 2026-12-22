package restore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Simulate a pre-11.0.7 workspace. The parent is an operator-managed share.
// Neither its permissions nor the content of the credentials may change.
func TestDrillReusesPrivatePreferences(t *testing.T) {
	parent := t.TempDir()
	job := filepath.Join(parent, "job")
	admin := filepath.Join(job, ".duplicacy")
	prefs := filepath.Join(admin, "preferences")
	other := filepath.Join(job, "unrelated")
	mustDrill(t, os.MkdirAll(admin, 0755))
	raw := []byte("[{\"name\":\"default\",\"id\":\"data\",\"repository\":\"\",\"storage\":\"store\",\"keys\":{\"token\":\"test-only\"}}]\n")
	mustDrill(t, os.WriteFile(prefs, raw, 0600))
	mustDrill(t, os.WriteFile(other, []byte("unrelated"), 0600))
	legacy := map[string]os.FileMode{parent: 0750, job: 0755, admin: 0770, prefs: 0660, other: 0640}
	for name, mode := range legacy {
		mustDrill(t, os.Chmod(name, mode))
	}
	assertModes := func(want map[string]os.FileMode) {
		t.Helper()
		for name, mode := range want {
			st, err := os.Lstat(name)
			mustDrill(t, err)
			if st.Mode().Perm() != mode {
				t.Errorf("%s mode %o, want %o", name, st.Mode().Perm(), mode)
			}
		}
		got, err := os.ReadFile(prefs)
		mustDrill(t, err)
		if !bytes.Equal(got, raw) {
			t.Fatal("reused credentials changed")
		}
	}
	if !restoreWorkspacePrepared(job) {
		t.Fatal("prepared job was not recognised")
	}
	assertModes(legacy)
	if err := prepareRestoreWorkspace(job, "different", nil); err == nil || strings.Contains(err.Error(), "test-only") {
		t.Fatalf("mismatched storage accepted or credentials disclosed: %v", err)
	}
	assertModes(legacy)
	alias := filepath.Join(parent, "linked-prefs")
	mustDrill(t, os.Link(prefs, alias))
	if err := prepareRestoreWorkspace(job, "store", nil); err == nil {
		t.Fatal("hard-linked credentials accepted")
	}
	assertModes(legacy)
	mustDrill(t, os.Remove(alias))
	for range 2 {
		mustDrill(t, prepareRestoreWorkspace(job, "store", nil))
		assertModes(map[string]os.FileMode{parent: 0750, job: 0700, admin: 0700, prefs: 0600, other: 0640})
	}
}

func TestDrillRejectsInvalidWorkspaceBeforeChangingModes(t *testing.T) {
	for _, bad := range []string{"malformed", "directory", "symlink", "wrong-id"} {
		t.Run(bad, func(t *testing.T) {
			parent := t.TempDir()
			job := filepath.Join(parent, "job")
			admin := filepath.Join(job, ".duplicacy")
			prefs := filepath.Join(admin, "preferences")
			mustDrill(t, os.MkdirAll(admin, 0755))
			mustDrill(t, os.Chmod(job, 0755))
			mustDrill(t, os.Chmod(admin, 0770))
			target := filepath.Join(parent, "external")
			mustDrill(t, os.WriteFile(target, []byte("unchanged"), 0400))
			switch bad {
			case "malformed":
				mustDrill(t, os.WriteFile(prefs, []byte("["), 0600))
			case "directory":
				mustDrill(t, os.Mkdir(prefs, 0700))
			case "symlink":
				mustDrill(t, os.Symlink(target, prefs))
			case "wrong-id":
				mustDrill(t, os.WriteFile(prefs, []byte(`[{"name":"default","id":"other","storage":"store"}]`), 0600))
			}
			if err := prepareRestoreWorkspace(job, "store", nil); err == nil {
				t.Fatal("accepted invalid job")
			}
			for name, mode := range map[string]os.FileMode{job: 0755, admin: 0770, target: 0400} {
				info, err := os.Lstat(name)
				mustDrill(t, err)
				if info.Mode().Perm() != mode {
					t.Errorf("unexpected chmod of %s", name)
				}
			}
		})
	}
}
