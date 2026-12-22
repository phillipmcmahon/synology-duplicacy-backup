package duplicacy

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	execpkg "github.com/phillipmcmahon/synology-duplicacy-backup/internal/exec"
)

type checkFixture struct {
	*execpkg.MockRunner
	body string
	err  error
}

func (f *checkFixture) StreamInDir(ctx context.Context, _ string, read func(io.Reader) error, _ string, args ...string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := read(strings.NewReader(f.body)); err != nil {
		return err
	}
	return f.err
}

func TestChunkCheckEvidence(t *testing.T) {
	const pass = "All chunks referenced by snapshot data at revision 7 exist\n"
	const progress = "Verified chunk 123abc (3/3), 12345KB/s\n"
	const done = "All 3 chunks have been successfully verified\n"
	for _, tc := range []struct {
		name, body string
		bad, fail  bool
	}{
		{"success", pass + progress + done, false, false},
		{"native failure after summary", pass + done, true, true},
		{"native warning despite clean exit", pass + "1 out of 3 chunks are corrupted\n" + done, false, true},
		{"zero size", pass + "1 chunks have a size of 0\n" + done, false, true},
		{"incomplete", pass, false, true},
		{"cached", pass + "Skipped 3 chunks that have already been verified before\n" + done, false, true},
		{"oversize", strings.Repeat("a", 70000), false, true},
		{"invalid count", "All 999999999999999999999999 chunks have been successfully verified\n", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &checkFixture{MockRunner: execpkg.NewMockRunner(), body: tc.body}
			if tc.bad {
				f.err = errors.New("exit 100")
			}
			s := NewSetup(t.TempDir(), "source", "target", false, f)
			s.Context = context.Background()
			var got string
			outcome, err := s.CheckReferences(true, func(m string) { got = m })
			if (err != nil) != tc.fail {
				t.Fatalf("%+v %v", outcome, err)
			}
			if !tc.fail && (outcome.Chunks != 3 || got != "3/3" || len(outcome.Rows) != 1 || outcome.Summary != pass) {
				t.Fatalf("%+v, progress %s", outcome, got)
			}
		})
	}
	s, m := newTestSetup(t, false, execpkg.MockResult{Stdout: strings.Repeat("z", 70000)})
	if _, err := s.CheckReferences(true, nil); err == nil || strings.Join(m.Invocations[0].Args, " ") != "-no-script check -persist -chunks" {
		t.Fatalf("expected real uncached chunk request: %v", err)
	}
	s.DryRun = true
	if _, _, err := s.CheckVisibleRevisions(); err != nil || len(m.Invocations) != 1 {
		t.Fatal("dry run called CLI")
	}
}

func TestPruneKeyedScope(t *testing.T) {
	const one = "Snapshot data revision 1 created at 2026-11-04 12:31\n"
	const del = "Deleting snapshot data at revision 1\n"
	for _, tc := range []struct {
		name, p, l string
		all, fail  bool
		total      int
	}{
		{"IDs", del, one + "Snapshot other revision 1 created at 2026-11-04 12:31\n", true, false, 2},
		{"empty", "No snapshot to delete\n", "Storage set to test\n", false, false, 0},
		{"unknown", "unrecognised output", one, false, true, 0},
		{"changed format", del, "unrecognised output", false, true, 0},
		{"wrong revision", del, "revision 2\n", false, true, 0},
		{"wrong snapshot", del, "Snapshot other revision 1", false, true, 0},
		{"missing IDs", del, "revision 1", true, true, 0},
		{"duplicated deletion", del + del, one, false, true, 0},
		{"duplicated listing", del, one + one, false, true, 0},
		{"contradiction", del + "No snapshot to delete", one, false, true, 0},
		{"malformed", "Deleting snapshot data at revision ?\n", one, false, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, m := newTestSetup(t, false, execpkg.MockResult{Stdout: tc.p}, execpkg.MockResult{Stdout: tc.l})
			args := []string{"-keep", "1:28"}
			if tc.all {
				args = append(args, "-all")
			}
			p, err := s.SafePrunePreview(args, 1)
			if (err != nil) != tc.fail {
				t.Fatalf("got %+v, %v", p, err)
			}
			if !tc.fail && (p.TotalRevisions != tc.total || tc.all && (!p.PercentEnforced || p.DeletePercent != 50 || strings.Join(m.Invocations[1].Args, " ") != "-no-script list -all")) {
				t.Fatalf("scope not enforced: %+v", p)
			}
		})
	}
	s, _ := newTestSetup(t, false, execpkg.MockResult{Stdout: del}, execpkg.MockResult{Err: errors.New("offline")})
	p, err := s.SafePrunePreview(nil, 1)
	if err != nil || !p.RevisionCountFailed {
		t.Fatal("list failure lost")
	}
}
