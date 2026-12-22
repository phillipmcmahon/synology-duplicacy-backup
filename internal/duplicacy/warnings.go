package duplicacy

import (
	"regexp"
	"strconv"
	"strings"
)

// WarningCounts holds native warnings that indicate incomplete work despite
// a successful process exit. Excluded files and retries are not omissions.
type WarningCounts struct {
	SkippedFiles       int
	SkippedDirectories int
	FailedDeletions    int
}

var (
	skippedSummary = regexp.MustCompile("^([0-9]+) (files?|director(?:y|ies))(?: and ([0-9]+) files?)? (?:was|were) not included due to access errors$")
	warningPrefix  = regexp.MustCompile("^(?:[0-9-]+ [0-9:.]+ )?WARN +(SKIP_FILE|SKIP_DIRECTORY|CHUNK_DELETE|BACKUP_SKIPPED|FOSSIL_FILE) +")
)

// ParseWarnings accepts Duplicacy 3.3.1 tagged output and plain diagnostics.
// The final summary repeats individual warnings, so use the larger count.
func ParseWarnings(outputs ...string) WarningCounts {
	var w, summary WarningCounts
	for _, output := range outputs {
		for line := range strings.SplitSeq(output, "\n") {
			line = strings.TrimSpace(line)
			if tag := warningPrefix.FindString(line); tag != "" {
				line = line[len(tag):]
			}
			switch {
			case strings.HasPrefix(line, "Subdirectory ") && strings.HasSuffix(line, " cannot be listed"):
				w.SkippedDirectories++
			case strings.HasPrefix(line, "File ") && strings.HasSuffix(line, " cannot be opened"):
				w.SkippedFiles++
			case strings.HasPrefix(line, "Failed to remove the file "), strings.HasPrefix(line, "Failed to remove the fossil collection file "):
				w.FailedDeletions++
			case strings.HasSuffix(line, "not included due to access errors"):
				if m := skippedSummary.FindStringSubmatch(line); m != nil {
					n, _ := strconv.Atoi(m[1])
					if strings.HasPrefix(m[2], "dir") {
						summary.SkippedDirectories = n
						summary.SkippedFiles, _ = strconv.Atoi(m[3])
					} else {
						summary.SkippedFiles = n
					}
				}
			}
		}
	}
	w.SkippedFiles = max(w.SkippedFiles, summary.SkippedFiles)
	w.SkippedDirectories = max(w.SkippedDirectories, summary.SkippedDirectories)
	return w
}
