package duplicacy

import "testing"

func TestNativePartialOutcomeWarnings(t *testing.T) {
	for _, tc := range []struct {
		output string
		want   WarningCounts
	}{
		{"1 directory was not included due to access errors", WarningCounts{SkippedDirectories: 1}},
		{"2 files were not included due to access errors", WarningCounts{SkippedFiles: 2}},
		{"2026-12-22 09:00:00.000 WARN SKIP_FILE File /x cannot be opened\nWARN SKIP_DIRECTORY Subdirectory /y cannot be listed", WarningCounts{SkippedFiles: 1, SkippedDirectories: 1}},
		{"File /x cannot be opened\nWARN BACKUP_SKIPPED 2 directories and 3 files were not included due to access errors", WarningCounts{SkippedDirectories: 2, SkippedFiles: 3}},
		{"2026-12-22 09:00:00.000 WARN CHUNK_DELETE Failed to remove the file aa: I/O error\nFailed to remove the file bb: timeout", WarningCounts{FailedDeletions: 2}},
		{"Excluded file /x\nUnchanged /x\nINFO CHUNK_DELETE Deleted file aa from the storage", WarningCounts{}},
	} {
		if got := ParseWarnings("", tc.output); got != tc.want {
			t.Errorf("parse %q = %+v, want %+v", tc.output, got, tc.want)
		}
	}
}
