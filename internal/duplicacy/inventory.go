package duplicacy

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	apperrors "github.com/phillipmcmahon/synology-duplicacy-backup/internal/errors"
)

// Revision numbers are unique only within a snapshot ID. Both sides of a
// percentage check must use the same ID scope, particularly for -all.
type revisionKey struct {
	id       string
	revision int
}

var (
	errPruneInventory = errors.New("cannot establish the revision inventory for safe prune")
	inventoryLine     = regexp.MustCompile(`(?i)^(?:snapshot (\S+) )?revision ([0-9]+)(?: created at .+)?$`)
	deletionLine      = regexp.MustCompile(`(?i)^deleting snapshot (\S+) at revision ([0-9]+)$`)
)

func revisionFromLine(match []string, all bool) (revisionKey, error) {
	if match == nil {
		return revisionKey{}, errPruneInventory
	}
	id := match[1]
	if id == "" && !all {
		id = DefaultSnapshotID
	}
	number, err := strconv.Atoi(match[2])
	if err != nil || number < 1 || id == "" || (!all && id != DefaultSnapshotID) {
		return revisionKey{}, errPruneInventory
	}
	return revisionKey{id, number}, nil
}

func (s *Setup) pruneInventory(all bool) (map[revisionKey]bool, string, error) {
	args := []string{"-no-script", "list"}
	if all {
		args = append(args, "-all")
	}
	stdout, stderr, err := s.Runner.RunInDir(s.commandContext(), s.DuplicacyRoot, "duplicacy", args...)
	output := stdout + stderr
	if err != nil {
		return nil, output, apperrors.NewPruneError("revision-count", fmt.Errorf("failed to list revisions for percentage calculation (fail-closed)"))
	}
	seen := make(map[revisionKey]bool)
	for line := range strings.SplitSeq(stdout+"\n"+stderr, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Storage set to ") || strings.HasPrefix(line, "Repository set to ") || strings.HasPrefix(line, "Listing all revisions for storage ") {
			continue
		}
		key, err := revisionFromLine(inventoryLine.FindStringSubmatch(line), all)
		if err != nil || seen[key] {
			return nil, output, errPruneInventory
		}
		seen[key] = true
	}
	return seen, output, nil
}

func previewDeletes(output string, all bool) (map[revisionKey]bool, error) {
	deletes := make(map[revisionKey]bool)
	none := false
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "No snapshot to delete" {
			none = true
			continue
		}
		if !(deleteRegex.MatchString(line) || strings.HasPrefix(strings.ToLower(line), "deleting snapshot")) {
			continue
		}
		key, err := revisionFromLine(deletionLine.FindStringSubmatch(line), all)
		if err != nil || deletes[key] {
			return nil, errors.New("ambiguous deletion in prune preview")
		}
		deletes[key] = true
	}
	if none != (len(deletes) == 0) {
		return nil, errors.New("prune preview is missing or contradicts the deletion summary")
	}
	return deletes, nil
}
