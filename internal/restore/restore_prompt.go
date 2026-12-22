package restore

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/logger"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/restorepicker"
)

func newRestoreSelectContext(req *RestoreRequest, meta Metadata, rt Env, deps RestoreDeps) (*restoreExecutionContext, func(), error) {
	planner := NewConfigPlanner(meta, rt)
	plan := planner.DeriveConfigPlan(req.PlanRequest())
	cfg, err := planner.LoadConfig(plan)
	if err != nil {
		return nil, func() {}, err
	}
	plan.ApplyConfig(cfg, rt)
	applyRestoreConfigDefaults(req, cfg)
	if err := validateRestoreWorkspaceSelection(req); err != nil {
		return nil, func() {}, err
	}

	listingReq := *req
	if strings.TrimSpace(req.Workspace) != "" && restoreWorkspacePrepared(resolvedRestoreWorkspace(req, plan, deps)) {
		listingReq.Workspace = resolvedRestoreWorkspace(req, plan, deps)
	} else {
		listingReq.Workspace = ""
	}
	ctx, err := newRestoreExecutionContext(&listingReq, meta, rt, true, deps)
	if err != nil {
		return nil, func() {}, err
	}
	return ctx, ctx.cleanup, nil
}

func cleanRestorePath(value string) (string, error) {
	if value != "" && strings.TrimSpace(value) == "" {
		return "", NewRequestError("restore path cannot be blank")
	}
	if value == "" {
		return "", nil
	}
	if strings.ContainsRune(value, 0) {
		return "", NewRequestError("--path must not contain NUL characters")
	}
	if filepath.IsAbs(value) {
		return "", NewRequestError("--path must be relative to the backup snapshot: %s", value)
	}
	cleaned := filepath.Clean(value)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", NewRequestError("--path must stay inside the backup snapshot: %s", value)
	}
	return filepath.ToSlash(cleaned), nil
}

func promptRestoreRevision(reader *bufio.Reader, revisions []duplicacy.RevisionInfo, limit int, deps RestoreDeps) (duplicacy.RevisionInfo, error) {
	shown := revisions
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	fmt.Fprintln(deps.PromptOutput, "Available restore points:")
	fmt.Fprintln(deps.PromptOutput)
	writeRestorePointChoices(deps.PromptOutput, shown)
	fmt.Fprintln(deps.PromptOutput)
	answer, err := promptRestoreLine(reader, "Select choice number, or revision as r<id> (q to cancel): ", deps)
	if err != nil {
		return duplicacy.RevisionInfo{}, err
	}
	if restoreAnswerCancels(answer) {
		return duplicacy.RevisionInfo{}, ErrRestoreCancelled
	}
	choice, revisionID, err := parseRestoreRevisionSelection(answer)
	if err != nil || choice <= 0 {
		return duplicacy.RevisionInfo{}, NewRequestError("restore select requires a positive choice number or revision as r<id>")
	}
	if revisionID {
		for _, revision := range revisions {
			if revision.Revision == choice {
				return revision, nil
			}
		}
		return duplicacy.RevisionInfo{}, NewRequestError("revision %d was not found", choice)
	}
	if choice <= len(shown) {
		return shown[choice-1], nil
	}
	return duplicacy.RevisionInfo{}, NewRequestError("restore point choice %d was not found in the visible list", choice)
}

func writeRestorePointChoices(output io.Writer, revisions []duplicacy.RevisionInfo) {
	choiceWidth := max(8, len(strconv.Itoa(len(revisions))))
	revisionWidth := len("Revision")
	for _, revision := range revisions {
		revisionWidth = max(revisionWidth, len(formatRestorePointRevision(revision)))
	}
	fmt.Fprintf(output, "  %*s  %-19s  %-*s\n", choiceWidth, "#", "Created", revisionWidth, "Revision")
	fmt.Fprintf(output, "  %*s  %-19s  %-*s\n", choiceWidth, strings.Repeat("-", choiceWidth), strings.Repeat("-", 19), revisionWidth, strings.Repeat("-", revisionWidth))
	for i, revision := range revisions {
		fmt.Fprintf(output, "  %*d  %-19s  %-*s\n", choiceWidth, i+1, formatRestorePointCreatedAt(revision), revisionWidth, formatRestorePointRevision(revision))
	}
}

func formatRestorePointCreatedAt(revision duplicacy.RevisionInfo) string {
	if createdAt := formatRevisionCreatedAt(revision); createdAt != "" {
		return createdAt
	}
	return "-"
}

func formatRestorePointChoice(revision duplicacy.RevisionInfo) string {
	if createdAt := formatRevisionCreatedAt(revision); createdAt != "" {
		return fmt.Sprintf("%s | rev %d", createdAt, revision.Revision)
	}
	return fmt.Sprintf("rev %d", revision.Revision)
}

func formatRestorePointRevision(revision duplicacy.RevisionInfo) string {
	return fmt.Sprintf("rev %d", revision.Revision)
}

func parseRestoreRevisionSelection(answer string) (int, bool, error) {
	answer = strings.ToLower(strings.TrimSpace(answer))
	if strings.HasPrefix(answer, "rev ") {
		answer = strings.TrimSpace(strings.TrimPrefix(answer, "rev "))
	} else if strings.HasPrefix(answer, "rev") {
		answer = strings.TrimSpace(strings.TrimPrefix(answer, "rev"))
	} else if strings.HasPrefix(answer, "r ") {
		answer = strings.TrimSpace(strings.TrimPrefix(answer, "r "))
	} else if strings.HasPrefix(answer, "r") {
		answer = strings.TrimSpace(strings.TrimPrefix(answer, "r"))
	} else {
		choice, err := strconv.Atoi(answer)
		return choice, false, err
	}
	revision, err := strconv.Atoi(answer)
	return revision, true, err
}

func promptRestoreSelectIntent(reader *bufio.Reader, pathPrefix string, deps RestoreDeps) (restoreSelectIntent, error) {
	fmt.Fprintln(deps.PromptOutput, "Choose what you want to do next:")
	fmt.Fprintln(deps.PromptOutput, "  1. Inspect revision contents only")
	if strings.TrimSpace(pathPrefix) == "" {
		fmt.Fprintln(deps.PromptOutput, "  2. Restore the full revision into the drill workspace")
	} else {
		fmt.Fprintf(deps.PromptOutput, "  2. Restore the full subtree under %q into the drill workspace\n", pathPrefix)
	}
	fmt.Fprintln(deps.PromptOutput, "  3. Restore selected files or directories into the drill workspace")
	fmt.Fprintln(deps.PromptOutput, "  q. Cancel and exit without restoring")
	answer, err := promptRestoreLine(reader, "Choose action [1-3, q to cancel]: ", deps)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "q", "quit", "cancel", "exit":
		return "", ErrRestoreCancelled
	case "1", "inspect", "i":
		return restoreSelectIntentInspect, nil
	case "2", "full", "f":
		return restoreSelectIntentFull, nil
	case "3", "select", "selective", "s":
		return restoreSelectIntentSelective, nil
	default:
		return "", NewRequestError("restore select requires action 1, 2, or 3")
	}
}

// Use the same snapshot metadata as the drill. The native list -files
// command omits empty directories and symbolic links.
func pickerManifest(ctx *restoreExecutionContext, revision int, prefix string, deps RestoreDeps) ([]string, map[string]bool, error) {
	stop := deps.Progress.StartActivity("Loading revision file tree")
	defer stop()
	links := make(map[string]bool)
	var paths []string
	err := ctx.dup.WalkRestoreManifest(context.Background(), revision, func(e duplicacy.RestoreEntry) error {
		if reservedPath(e.Path) || (prefix != "" && e.Path != prefix && !strings.HasPrefix(e.Path, prefix+"/")) {
			return nil
		}
		if err := checkEncoding(e); err != nil {
			return err
		}
		if e.Link != "" {
			links[e.Path] = true
		}
		paths = append(paths, e.Path)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("load revision %d for the picker: %w", revision, err)
	}
	if len(paths) == 0 {
		if prefix != "" {
			return nil, nil, NewRequestError("restore select found no paths under prefix %q in revision %d", prefix, revision)
		}
		return nil, nil, NewRequestError("restore select found no restorable paths in revision %d", revision)
	}
	return paths, links, nil
}

func promptRestoreInspect(ctx *restoreExecutionContext, req *RestoreRequest, meta Metadata, revision int, deps RestoreDeps) error {
	pathPrefix, err := cleanRestorePath(req.PathPrefix)
	if err != nil {
		return err
	}
	paths, links, err := pickerManifest(ctx, revision, pathPrefix, deps)
	if err != nil {
		return err
	}
	if err := deps.RunInspectPicker(paths, restorepicker.AppOptions{
		Title:      fmt.Sprintf("Restore inspection for %s/%s", req.Label, req.Target()),
		PathPrefix: pathPrefix,
		Links:      links,
		Primitive: restorepicker.PrimitiveOptions{
			ScriptName:    meta.ScriptName,
			Source:        req.Label,
			Target:        req.Target(),
			Revision:      strconv.Itoa(revision),
			DeferCommands: true,
			RequiresSudo:  restoreStorageRequiresSudo(ctx.plan, ctx.cfg.Storage),
		},
	}); err != nil {
		if errors.Is(err, restorepicker.ErrPickerCancelled) {
			return ErrRestoreCancelled
		}
		return err
	}
	return nil
}

func promptRestorePath(ctx *restoreExecutionContext, req *RestoreRequest, meta Metadata, revision int, deps RestoreDeps) ([]string, error) {
	pathPrefix, err := cleanRestorePath(req.PathPrefix)
	if err != nil {
		return nil, err
	}
	paths, links, err := pickerManifest(ctx, revision, pathPrefix, deps)
	if err != nil {
		return nil, err
	}
	rootPath, rootIsDir := restoreSelectionRoot(paths, pathPrefix)
	restorePaths, err := deps.RunSelectPicker(paths, restorepicker.AppOptions{
		Title:      fmt.Sprintf("Restore selection for %s/%s", req.Label, req.Target()),
		PathPrefix: pathPrefix,
		Links:      links,
		Primitive: restorepicker.PrimitiveOptions{
			ScriptName:    meta.ScriptName,
			Source:        req.Label,
			Target:        req.Target(),
			Revision:      strconv.Itoa(revision),
			DeferCommands: true,
			RootPath:      rootPath,
			RootIsDir:     rootIsDir,
			RequiresSudo:  restoreStorageRequiresSudo(ctx.plan, ctx.cfg.Storage),
		},
	})
	if err != nil {
		if errors.Is(err, restorepicker.ErrPickerCancelled) {
			return nil, ErrRestoreCancelled
		}
		return nil, err
	}
	if len(restorePaths) == 0 {
		return nil, NewRequestError("restore select requires at least one restore path")
	}
	// Never allow a cancellation or empty picker row to become a full job.
	for _, name := range restorePaths {
		if strings.TrimSpace(name) == "" {
			return nil, NewRequestError("the selection contains a blank path")
		}
	}
	return distinctPickerPaths(restorePaths), nil
}

func restoreSelectionRoot(paths []string, pathPrefix string) (string, bool) {
	pathPrefix = strings.Trim(pathPrefix, "/")
	if pathPrefix == "" {
		return "", false
	}
	for _, path := range paths {
		directory := strings.HasSuffix(path, "/")
		path = strings.Trim(filepath.ToSlash(path), "/")
		if path == pathPrefix {
			return pathPrefix, directory
		}
		if strings.HasPrefix(path, pathPrefix+"/") {
			return pathPrefix, true
		}
	}
	return pathPrefix, true
}

func restoreScopedDirectoryPattern(path string) string {
	path = strings.Trim(path, "/")
	if path == "" {
		return ""
	}
	return restorepicker.LiteralPath(path) + "/*"
}

func restorePathPrefixHasMatches(paths []string, prefix string) bool {
	prefix = strings.Trim(prefix, "/")
	for _, path := range paths {
		path = strings.Trim(filepath.ToSlash(path), "/")
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func promptRestoreYesNo(reader restoreLineReader, prompt string, deps RestoreDeps) (bool, error) {
	answer, err := promptRestoreLine(reader, prompt, deps)
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	if restoreAnswerCancels(answer) {
		return false, ErrRestoreCancelled
	}
	return answer == "y" || answer == "yes", nil
}

func confirmRestoreSelectExecution(reader restoreLineReader, report *restoreSelectReport, deps RestoreDeps) (bool, error) {
	fmt.Fprintln(deps.PromptOutput, "Review the generated restore command(s):")
	fmt.Fprintf(deps.PromptOutput, "  Revision : %d\n", report.Revision)
	fmt.Fprintf(deps.PromptOutput, "  Workspace: %s\n", report.Workspace)
	for _, path := range restoreDisplayPaths(report.RestorePaths) {
		fmt.Fprintf(deps.PromptOutput, "  Path     : %s\n", path)
	}
	commandCount := len(report.RestoreCommands)
	switch {
	case commandCount == 0:
	case commandCount == 1:
		fmt.Fprintf(deps.PromptOutput, "  Command  : %s\n", report.RestoreCommands[0])
	default:
		fmt.Fprintf(deps.PromptOutput, "  Commands : %d restore run commands will execute into the same workspace\n", commandCount)
		fmt.Fprintf(deps.PromptOutput, "  First    : %s\n", report.RestoreCommands[0])
		fmt.Fprintf(deps.PromptOutput, "  Last     : %s\n", report.RestoreCommands[commandCount-1])
	}
	if report.WorkspacePrepared {
		return promptRestoreYesNo(reader, "Restore into this drill workspace now? [y/N]: ", deps)
	}
	return promptRestoreYesNo(reader, "Prepare this drill workspace and restore now? [y/N]: ", deps)
}

func promptRestoreLine(reader restoreLineReader, prompt string, deps RestoreDeps) (string, error) {
	fmt.Fprint(deps.PromptOutput, prompt)
	answer, err := reader.ReadString('\n')
	if err != nil && strings.TrimSpace(answer) == "" {
		return "", fmt.Errorf("failed to read restore selection: %w", err)
	}
	if !restorePromptOutputIsTerminal(deps.PromptOutput) {
		fmt.Fprintln(deps.PromptOutput)
	}
	return strings.TrimSpace(answer), nil
}

func restorePromptOutputIsTerminal(output any) bool {
	file, ok := output.(*os.File)
	return ok && logger.IsTerminal(file)
}

func restoreAnswerCancels(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "q", "quit", "cancel", "exit":
		return true
	default:
		return false
	}
}

func buildRestoreRunCommand(scriptName string, req *RestoreRequest, revision int, restorePath string, workspace string, requiresSudo bool) string {
	args := []string{}
	if requiresSudo {
		args = append(args, "sudo")
	}
	args = append(args,
		shellQuote(scriptName),
		"restore",
		"run",
		"--storage",
		shellQuote(req.Target()),
		"--revision",
		strconv.Itoa(revision),
		"--workspace",
		shellQuote(workspace),
		"--yes",
	)
	if restorePath != "" {
		args = append(args, "--path", shellQuote(restorePath))
	}
	args = appendRestoreConfigFlags(args, req)
	args = append(args, shellQuote(req.Label))
	return strings.Join(args, " ")
}

func buildRestoreRunCommands(scriptName string, req *RestoreRequest, revision int, restorePaths []string, workspace string, requiresSudo bool) []string {
	restorePaths = normaliseRestoreSelection(restorePaths)
	commands := make([]string, 0, len(restorePaths))
	for _, restorePath := range restorePaths {
		commands = append(commands, buildRestoreRunCommand(scriptName, req, revision, restorePath, workspace, requiresSudo))
	}
	return commands
}

func normaliseRestoreSelection(restorePaths []string) []string {
	if len(restorePaths) == 0 {
		return []string{""}
	}
	return append([]string(nil), restorePaths...)
}

func appendRestoreConfigFlags(args []string, req *RestoreRequest) []string {
	if strings.TrimSpace(req.ConfigDir) != "" {
		args = append(args, "--config-dir", shellQuote(req.ConfigDir))
	}
	if strings.TrimSpace(req.SecretsDir) != "" {
		args = append(args, "--secrets-dir", shellQuote(req.SecretsDir))
	}
	return args
}

// Picker paths are literal files and subtrees. Remove duplicates and paths
// covered by an ancestor without reordering independent jobs.
func distinctPickerPaths(paths []string) []string {
	dirs := map[string]bool{}
	for _, name := range paths {
		if strings.HasSuffix(name, "/*") {
			dirs[strings.TrimSuffix(name, "*")] = true
		}
	}
	seen := map[string]bool{}
	var result []string
	for _, name := range paths {
		if seen[name] {
			continue
		}
		seen[name] = true
		covered := false
		for i, c := range name {
			if c == '/' && dirs[name[:i+1]] && name[i+1:] != "*" {
				covered = true
				break
			}
		}
		if !covered {
			result = append(result, name)
		}
	}
	return result
}
