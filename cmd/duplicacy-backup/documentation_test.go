package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/command"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/config"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/secrets"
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

func TestDocumentedAPIStorage(t *testing.T) {
	path := filepath.Join(repoRoot(t), "examples", "homes-backup.toml")
	file, err := config.ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const keys = "examples/homes-secrets.toml"
	body := readGuide(t, keys)
	for name, location := range map[string]string{"onsite-garage": "local", "offsite-storj": "remote"} {
		values, err := file.ResolveValues(name, path)
		if err != nil {
			t.Fatal(err)
		}
		spec := duplicacy.NewStorageSpec(values["STORAGE"])
		if values["LOCATION"] != location || spec.IsLocalPath() || !spec.NeedsSecrets() {
			t.Errorf("%s: expected a %s API endpoint with credentials", name, location)
		}
		sec, err := secrets.ParseSecrets(strings.NewReader(body), keys, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := spec.ValidateSecrets(sec); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDocumentedStorageCommands(t *testing.T) {
	// Parse the copyable commands, without starting Duplicacy or invoking sudo.
	meta := workflow.MetadataForLogDir("duplicacy-backup", "dev", "now", t.TempDir())
	rt := workflow.DefaultEnv()
	example := regexp.MustCompile(`(?m)^(sudo (?:-n )?)?((?:/usr/local/bin/)?duplicacy-backup .*--storage \S+.*)$`)
	policy := readGuide(t, "docs/privilege-model.md")
	guides := []string{
		"README.md", "docs/quickstart.md", "docs/cheatsheet.md", "docs/cli.md",
		"docs/configuration.md", "docs/operations.md", "docs/privilege-model.md",
		"docs/restore-drills.md", "docs/troubleshooting.md", "docs/workflow-scheduling.md",
	}
	for _, path := range guides {
		scheduled := path == "docs/workflow-scheduling.md"
		seen := map[string]bool{}
		for _, m := range example.FindAllStringSubmatch(readGuide(t, path), -1) {
			if strings.Contains(m[2], "--storage <") {
				continue // A command template, not a configured destination.
			}
			args := strings.Fields(m[2])[1:]
			parsed, err := command.ParseRequest(args, meta, rt)
			if err != nil || parsed == nil || parsed.Request == nil || parsed.Command == nil {
				t.Errorf("%s: invalid command %q: %v", path, m[0], err)
				continue
			}
			req := parsed.Request
			needsSudo := req.DoBackup
			if req.Target() == "onsite-usb" {
				needsSudo = needsSudo || req.ConfigCommand == "validate" || req.HealthCommand != "" ||
					(req.RestoreCommand != "" && req.RestoreCommand != "plan") ||
					req.DoPrune || (req.DoCleanupStore && !req.DryRun)
			}
			usesSudo := m[1] != ""
			if req.Source != "homes" || usesSudo != needsSudo {
				t.Errorf("%s: check label, operation and privileges in %q", path, m[0])
			}
			if scheduled && needsSudo && !req.ForcePrune && !req.DoCleanupStore {
				// Match a complete sudoers entry, including the order of the arguments.
				entry := regexp.MustCompile(`(?m)^[ \t]+` + regexp.QuoteMeta(m[2]) + `(, \\)?$`)
				if m[1] != "sudo -n " || !entry.MatchString(policy) {
					t.Errorf("%s: expected sudo -n and an exact sudoers entry for %q", path, m[2])
				}
			}
			op := parsed.Command.DisplayName()
			if req.HealthChunks {
				op += " --chunks"
			}
			if req.DryRun {
				op += " --dry-run"
			}
			if req.ForcePrune {
				op += " --force"
			}
			seen[req.Target()+" "+op] = true
		}
		require := func(storage string, commands ...string) {
			t.Helper()
			for _, op := range commands {
				if !seen[storage+" "+op] {
					t.Errorf("%s: missing %s example for %s", path, op, storage)
				}
			}
		}
		switch path {
		case "README.md":
			require("onsite-garage", "config validate", "health verify", "restore select", "backup --dry-run", "backup")
			require("offsite-storj", "health verify", "prune --dry-run")
		case "docs/restore-drills.md":
			require("onsite-garage", "restore list-revisions", "restore select", "restore run --dry-run", "restore run")
		case "docs/cheatsheet.md", "docs/workflow-scheduling.md":
			require("onsite-usb", "health verify", "health verify --chunks")
			for _, storage := range []string{"onsite-garage", "offsite-storj"} {
				require(storage, "health status", "health doctor", "health verify", "health verify --chunks", "prune")
				if scheduled {
					require(storage, "backup")
				} else {
					require(storage, "config validate", "prune --dry-run", "cleanup-storage",
						"diagnostics", "restore list-revisions", "restore select")
				}
			}
			if !scheduled {
				require("onsite-garage", "backup", "backup --dry-run", "cleanup-storage --dry-run", "restore plan", "restore run")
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
