package duplicacy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	apperrors "github.com/phillipmcmahon/synology-duplicacy-backup/internal/errors"
)

// CheckOutcome keeps command completion separate from individual reference
// rows. A chunk error may be reported after every snapshot passed its HEADs.
type CheckOutcome struct {
	Rows    []RevisionCheckResult
	Chunks  int
	Summary string
	Problem string // Fixed diagnostic with counts only. Never forward a raw native line.
}

var zeroSizeSummary = regexp.MustCompile("^([0-9]+) chunks have a size of 0$")
var corruptionSummary = regexp.MustCompile("^([0-9]+) out of ([0-9]+) chunks are corrupted$")
var verifiedSummary = regexp.MustCompile(`^All ([0-9]+) chunks have been successfully verified$`)
var verifiedProgress = regexp.MustCompile(`^Verified chunk [0-9a-f]+ \(([0-9]+)/([0-9]+)\)`)

type checkStream interface {
	StreamInDir(context.Context, string, func(io.Reader) error, string, ...string) error
}

func (s *Setup) CheckVisibleRevisions() ([]RevisionCheckResult, string, error) {
	out, err := s.CheckReferences(false, nil)
	return out.Rows, out.Summary, err
}

// CheckReferences streams potentially millions of progress lines. Only
// revision evidence is retained. A deep check requires an explicit native
// completion count, and never accepts a partial result or cached check.
func (s *Setup) CheckReferences(chunks bool, progress func(string)) (CheckOutcome, error) {
	var result CheckOutcome
	if s.DryRun {
		return result, nil
	}
	args := []string{"-no-script", "check", "-persist"}
	if chunks {
		args = append(args, "-chunks")
	}
	var rows strings.Builder
	var completed, skipped bool
	consume := func(r io.Reader) error {
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Verified chunk ") {
				if progress != nil {
					if m := verifiedProgress.FindStringSubmatch(line); m != nil {
						progress(m[1] + "/" + m[2])
					}
				}
				continue
			}
			if strings.Contains(line, " at revision ") && (checkRevisionPassRegex.MatchString(line) || checkRevisionFailRegex.MatchString(line) || checkChunkMissingRegex.MatchString(line)) {
				rows.WriteString(line)
				rows.WriteByte('\n')
			}
			if m := zeroSizeSummary.FindStringSubmatch(line); m != nil {
				result.Problem = "Zero-byte chunks reported by Duplicacy: " + m[1]
			}
			if m := corruptionSummary.FindStringSubmatch(line); m != nil {
				result.Problem = "Chunks reported corrupt by Duplicacy: " + m[1] + " of " + m[2]
			}
			if m := verifiedSummary.FindStringSubmatch(line); m != nil {
				n, err := strconv.Atoi(m[1])
				if err != nil {
					return err
				}
				result.Chunks = n
				completed = true
			}
			if strings.Contains(line, "chunks that have already been verified") {
				skipped = true
			}
		}
		return scanner.Err()
	}
	var err error
	if stream, ok := s.Runner.(checkStream); ok {
		err = stream.StreamInDir(s.commandContext(), s.DuplicacyRoot, consume, "duplicacy", args...)
	} else {
		var stdout, stderr string
		stdout, stderr, err = s.Runner.RunInDir(s.commandContext(), s.DuplicacyRoot, "duplicacy", args...)
		if scanErr := consume(strings.NewReader(stdout + "\n" + stderr)); err == nil {
			err = scanErr
		}
	}
	result.Summary = rows.String()
	result.Rows = parseRevisionCheckResults(result.Summary)
	if err != nil || result.Problem != "" || (chunks && (!completed || skipped)) {
		return result, apperrors.NewPruneError("revision-check", fmt.Errorf("storage check did not complete successfully"))
	}
	return result, nil
}
