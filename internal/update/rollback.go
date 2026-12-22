package update

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/semver"
)

type rollbackCandidate struct {
	Version string
	Name    string
	Active  bool
}

type rollbackPlan struct {
	CurrentVersion string
	ActivePath     string
	StablePath     string
	TargetVersion  string
	TargetName     string
	InstallRoot    string
	BinDir         string
	CheckOnly      bool
	Explicit       bool
	Candidates     []rollbackCandidate
}

func (u *Updater) RollbackResult(options RollbackOptions) (RollbackResult, error) {
	planned, err := u.buildRollbackPlan(options)
	if err != nil {
		return RollbackResult{}, err
	}
	if planned.CheckOnly {
		return RollbackResult{Output: renderRollbackReport(planned, "Ready to rollback", "")}, nil
	}
	if err := u.confirmRollback(planned, options); err != nil {
		return RollbackResult{}, err
	}
	activation, err := activateRollback(planned)
	if err != nil {
		return RollbackResult{}, err
	}
	return RollbackResult{Output: renderRollbackReport(planned, "Rolled back", activation)}, nil
}

func (u *Updater) buildRollbackPlan(options RollbackOptions) (*rollbackPlan, error) {
	layout, err := u.detectManagedLayoutFor("rollback")
	if err != nil {
		return nil, err
	}
	candidates, err := installedRollbackCandidates(layout.InstallRoot, layout.ResolvedPath)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("rollback found no retained versioned binaries in %s", layout.InstallRoot)
	}
	current := installedVersionFromPath(layout.ResolvedPath)
	target, explicit, err := selectRollbackTarget(candidates, current, options.RequestedVersion)
	if err != nil {
		return nil, err
	}
	return &rollbackPlan{
		CurrentVersion: current,
		ActivePath:     layout.ResolvedPath,
		StablePath:     layout.ExecutablePath,
		TargetVersion:  target.Version,
		TargetName:     target.Name,
		InstallRoot:    layout.InstallRoot,
		BinDir:         layout.BinDir,
		CheckOnly:      options.CheckOnly,
		Explicit:       explicit,
		Candidates:     candidates,
	}, nil
}

func installedRollbackCandidates(installRoot, activePath string) ([]rollbackCandidate, error) {
	entries, err := os.ReadDir(installRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect install root %s: %w", installRoot, err)
	}
	// detectManagedLayoutFor has already checked the active platform.
	active := versionedBinaryPattern.FindStringSubmatch(filepath.Base(activePath))
	if len(active) != 3 {
		return nil, fmt.Errorf("invalid active binary %s", activePath)
	}
	var candidates []rollbackCandidate
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matches := versionedBinaryPattern.FindStringSubmatch(entry.Name())
		path := filepath.Join(installRoot, entry.Name())
		if len(matches) != 3 || matches[2] != active[2] || !executableBinary(path) {
			continue
		}
		candidates = append(candidates, rollbackCandidate{
			Version: matches[1],
			Name:    entry.Name(),
			Active:  path == activePath,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return semver.Compare(ensureTagPrefix(candidates[i].Version), ensureTagPrefix(candidates[j].Version)) > 0
	})
	return candidates, nil
}

func selectRollbackTarget(candidates []rollbackCandidate, currentVersion, requestedVersion string) (rollbackCandidate, bool, error) {
	if requestedVersion != "" {
		requestedVersion = strings.TrimPrefix(strings.TrimSpace(requestedVersion), "v")
		for _, candidate := range candidates {
			if candidate.Version == requestedVersion {
				if candidate.Active {
					return rollbackCandidate{}, true, fmt.Errorf("rollback target %s is already active", ensureTagPrefix(requestedVersion))
				}
				return candidate, true, nil
			}
		}
		return rollbackCandidate{}, true, fmt.Errorf("rollback target %s is not retained in the managed install root", ensureTagPrefix(requestedVersion))
	}
	// Staged versions may be newer than the one currently in use.
	current := ensureTagPrefix(currentVersion)
	for _, candidate := range candidates {
		tag := ensureTagPrefix(candidate.Version)
		if !candidate.Active && semver.IsValid(tag) && semver.Compare(tag, current) < 0 {
			return candidate, false, nil
		}
	}
	return rollbackCandidate{}, false, errors.New("rollback found no previous retained version; update retention may have kept only the active binary")
}

func activateRollback(planned *rollbackPlan) (string, error) {
	currentLink := filepath.Join(planned.InstallRoot, "current")
	target := filepath.Join(planned.InstallRoot, planned.TargetName)
	// Recheck after the interactive prompt, before changing the only pointer.
	if !managedCommandMatches(planned.StablePath, planned.ActivePath) || !executableBinary(target) {
		return "", errors.New("managed install or rollback target changed, run rollback --check-only again")
	}
	if err := switchCurrent(currentLink, planned.TargetName); err != nil {
		return "", fmt.Errorf("failed to activate rollback target %s: %w", planned.TargetName, err)
	}
	if !managedCommandMatches(planned.StablePath, target) {
		// Avoid overwriting another activation if the link has moved again.
		if linksDirectlyTo(currentLink, target) {
			if err := switchCurrent(currentLink, filepath.Base(planned.ActivePath)); err != nil {
				return "", fmt.Errorf("rollback verification failed and could not restore previous link: %w", err)
			}
		}
		return "", errors.New("rollback verification failed, inspect the managed command and current symlink")
	}
	return fmt.Sprintf("Activated: %s -> %s\nStable command path: %s", currentLink, planned.TargetName, planned.StablePath), nil
}

func switchCurrent(currentLink, targetName string) error {
	dir, err := os.MkdirTemp(filepath.Dir(currentLink), ".rollback-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tempLink := filepath.Join(dir, "current")
	if err := os.Symlink(targetName, tempLink); err != nil {
		return err
	}
	return os.Rename(tempLink, currentLink)
}

func (u *Updater) confirmRollback(planned *rollbackPlan, options RollbackOptions) error {
	if options.Yes {
		return nil
	}
	if !u.Runtime.StdinIsTTY() {
		return errors.New("rollback activation requires --yes when not attached to a terminal; use --check-only to inspect the rollback plan first")
	}
	fmt.Print(renderRollbackReport(planned, "Ready to rollback", ""))
	fmt.Print("Proceed with rollback? [y/N]: ")
	reader := bufio.NewReader(u.Runtime.Stdin())
	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("failed to read rollback confirmation: %w", err)
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	if answer != "y" && answer != "yes" {
		return errors.New("rollback cancelled at the interactive confirmation prompt")
	}
	return nil
}

func renderRollbackReport(planned *rollbackPlan, result string, activation string) string {
	var b strings.Builder
	b.WriteString("Rollback\n")
	fmt.Fprintf(&b, "  Current Version      : %s\n", formatVersion(planned.CurrentVersion))
	fmt.Fprintf(&b, "  Target Version       : %s\n", formatVersion(planned.TargetVersion))
	fmt.Fprintf(&b, "  Install Root         : %s\n", planned.InstallRoot)
	fmt.Fprintf(&b, "  Bin Dir              : %s\n", planned.BinDir)
	fmt.Fprintf(&b, "  Check Only           : %t\n", planned.CheckOnly)
	fmt.Fprintf(&b, "  Explicit Version     : %t\n", planned.Explicit)
	fmt.Fprintf(&b, "  Result               : %s\n", result)
	if len(planned.Candidates) > 0 {
		b.WriteString("  Section: Retained Versions\n")
		for _, candidate := range planned.Candidates {
			marker := "available"
			if candidate.Active {
				marker = "current"
			}
			fmt.Fprintf(&b, "    %-18s : %s\n", formatVersion(candidate.Version), marker)
		}
	}
	if strings.TrimSpace(activation) != "" {
		b.WriteString("  Section: Activation\n")
		scanner := bufio.NewScanner(strings.NewReader(activation))
		for scanner.Scan() {
			fmt.Fprintf(&b, "    %s\n", scanner.Text())
		}
	}
	return b.String()
}

func installedVersionFromPath(path string) string {
	matches := versionedBinaryPattern.FindStringSubmatch(filepath.Base(path))
	if len(matches) == 3 {
		return matches[1]
	}
	return ""
}
