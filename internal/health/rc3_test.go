package health

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/logger"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/workflow"
)

func TestVerifyDoesNotConfusePassingReferencesWithCommandCompletion(t *testing.T) {
	now := time.Date(2026, 12, 22, 14, 45, 0, 0, time.UTC)
	meta := workflow.MetadataForLogDir("duplicacy-backup", "dev", "now", t.TempDir())
	meta.StateDir = t.TempDir()
	tmp := t.TempDir()
	rt := newHealthRuntime(now, tmp)
	configDir := t.TempDir()
	writeHealthConfig(t, configDir, "homes", "[common]\nthreads = 4\n")
	log, err := logger.New(t.TempDir(), "duplicacy-backup", false)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	prior := now.Add(-time.Hour).Format(time.RFC3339)
	if err := saveRunState(meta, "homes", "onsite-usb", &RunState{LastVerifyAt: prior}); err != nil {
		t.Fatal(err)
	}
	const rows = "All chunks referenced by snapshot data at revision 8 exist\n"
	for _, tc := range []struct {
		name, tail string
		deep, bad  bool
		want       int
	}{
		{"zero size", "1 chunks have a size of 0", false, true, 2},
		{"no completion", "", true, false, 2},
		{"shallow", "", false, false, 0},
		{"deep", "Verified chunk e4aa (2/2), done\nAll 2 chunks have been successfully verified", true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			last := execpkg.MockResult{Stdout: rows + tc.tail}
			if tc.bad {
				last.Err = errors.New("exit status 100")
			}
			runner := execpkg.NewMockRunner(execpkg.MockResult{Stdout: "Snapshot data revision 8 created at 2026-12-22 14:00\n"}, last)
			report, code := NewHealthRunner(meta, rt, log, runner).Run(&Request{HealthCommand: "verify", HealthChunks: tc.deep, RequestedTarget: "onsite-usb", Source: "homes", ConfigDir: configDir})
			if code != tc.want || report.CheckedRevisionCount != 1 || report.PassedRevisionCount != 1 || report.VerificationPassed != (code == 0) {
				t.Fatalf("code %d %+v", code, report)
			}
			if len(runner.Invocations) != 2 || strings.Join(runner.Invocations[0].Args, " ") != "-no-script list" {
				t.Fatalf("expected one metadata listing, one check: %+v", runner.Invocations)
			}
			if code != 0 && (!report.HasVerifyFailureCode(VerifyFailureIncomplete) || report.LastSuccessfulVerifyAt != "") {
				t.Fatalf("failed command credited as successful: %+v", report)
			}
			var buf bytes.Buffer
			if err := WriteReport(&buf, report); err != nil {
				t.Fatal(err)
			}
			var data map[string]any
			if err := json.Unmarshal(buf.Bytes(), &data); err != nil || data["verification_passed"] != (code == 0) || data["verification_started"] != true {
				t.Fatalf("incorrect JSON %v %s", err, buf.String())
			}
			if tc.deep && code == 0 && (report.VerifiedChunks != 2 || data["verification_cache"] != "fresh" || report.LastSuccessfulChunkVerifyAt == "") {
				t.Fatalf("%+v", report)
			}
			if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
				t.Fatalf("leaked preferences or cache: %v %v", left, err)
			}
		})
	}
}
