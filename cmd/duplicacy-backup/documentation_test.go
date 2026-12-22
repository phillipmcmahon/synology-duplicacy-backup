package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/command"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflow"
)

func readGuide(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDocumentedSnapshotID(t *testing.T) {
	initCommand := regexp.MustCompile(`(?m)^[ \t]*duplicacy init (\S+) (\S+)`)
	for _, path := range []string{"docs/quickstart.md", "docs/restore-drills.md"} {
		doc := readGuide(t, path)
		matches := initCommand.FindAllStringSubmatch(doc, -1)
		if len(matches) == 0 {
			t.Errorf("%s has no Duplicacy init example", path)
		}
		for _, m := range matches {
			if m[1] != duplicacy.DefaultSnapshotID {
				t.Errorf("%s uses snapshot ID %q, want %q", path, m[1], duplicacy.DefaultSnapshotID)
			}
			if path == "docs/quickstart.md" && !strings.Contains(doc, `storage = "`+m[2]+`"`) {
				t.Errorf("%s init URL %q differs from the TOML example", path, m[2])
			}
		}
	}
}

func TestDocumentedVerificationCommands(t *testing.T) {
	// Parse the copyable commands, without starting Duplicacy or invoking sudo.
	meta := workflow.MetadataForLogDir("duplicacy-backup", "dev", "now", t.TempDir())
	rt := workflow.DefaultEnv()
	example := regexp.MustCompile(`(?m)^(sudo (?:-n )?)?((?:/usr/local/bin/)?duplicacy-backup health verify .+)$`)
	policy := readGuide(t, "docs/privilege-model.md")
	for _, path := range []string{"docs/cheatsheet.md", "docs/workflow-scheduling.md"} {
		scheduled := path == "docs/workflow-scheduling.md"
		type check struct {
			storage string
			chunks  bool
		}
		seen := map[check]bool{}
		for _, m := range example.FindAllStringSubmatch(readGuide(t, path), -1) {
			args := strings.Fields(m[2])[1:]
			parsed, err := command.ParseRequest(args, meta, rt)
			if err != nil || parsed == nil || parsed.Request == nil {
				t.Errorf("%s: invalid command %q: %v", path, m[0], err)
				continue
			}
			req := parsed.Request
			local := req.Target() == "onsite-usb"
			usesSudo := m[1] != ""
			if req.Source != "homes" || req.HealthCommand != "verify" || usesSudo != local {
				t.Errorf("%s: check label, operation and privileges in %q", path, m[0])
			}
			if scheduled && local {
				// Match a complete sudoers entry, including the order of the arguments.
				entry := regexp.MustCompile(`(?m)^[ \t]+` + regexp.QuoteMeta(m[2]) + `(, \\)?$`)
				if m[1] != "sudo -n " || !entry.MatchString(policy) {
					t.Errorf("%s: expected sudo -n and an exact sudoers entry for %q", path, m[2])
				}
			}
			seen[check{req.Target(), req.HealthChunks}] = true
		}
		for _, want := range []check{{"onsite-usb", false}, {"onsite-usb", true}, {"offsite-storj", false}, {"offsite-storj", true}} {
			if !seen[want] {
				t.Errorf("%s: missing %s verification example (chunks=%t)", path, want.storage, want.chunks)
			}
		}
	}
}

func TestDocumentedSudoersSyntax(t *testing.T) {
	doc := readGuide(t, "docs/privilege-model.md")
	_, rest, start := strings.Cut(doc, "```sudoers\n")
	policy, _, end := strings.Cut(rest, "\n```")
	if !start || !end || strings.TrimSpace(policy) == "" {
		t.Fatal("missing sudoers example")
	}
	visudo, err := exec.LookPath("visudo")
	if err != nil {
		t.Skip("visudo is unavailable")
	}
	// Check only the example in a temporary file. This does not install a rule.
	path := filepath.Join(t.TempDir(), "sudoers")
	if err := os.WriteFile(path, []byte(policy+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(visudo, "-c", "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("invalid sudoers example: %v\n%s", err, out)
	}
}

func TestDocumentedReleaseFinalisation(t *testing.T) {
	// The real script requires both arguments. The shell tests cover execution with a fake mirror.
	examples := regexp.MustCompile(`(?m)scripts/finalize-release\.sh --[^\n]+`)
	for _, path := range []string{"TESTING.md", "docs/release-playbook.md", "docs/release-mirror.md"} {
		lines := examples.FindAllString(readGuide(t, path), -1)
		if len(lines) == 0 {
			t.Errorf("%s has no release finalisation example", path)
		}
		for _, line := range lines {
			if !strings.Contains(line, `--tag "$tag"`) || !strings.Contains(line, `--issue "$issue"`) {
				t.Errorf("%s: expected a tag and release issue in %q", path, line)
			}
		}
	}
}
