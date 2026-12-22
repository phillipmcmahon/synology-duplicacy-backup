package restore

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/config"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/secrets"
)

const defaultRestoreWorkspaceRoot = "/volume1/restore-drills"
const defaultRestoreWorkspaceTemplate = "{label}-{storage}-{snapshot_timestamp}-rev{revision}"
const defaultRestorePlanWorkspaceTemplate = "{label}-{storage}-{run_timestamp}"

var unsafeRestoreWorkspaceSegmentPattern = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func resolvedRestoreWorkspace(req *RestoreRequest, plan *Plan, deps RestoreDeps) string {
	workspace := req.Workspace
	if strings.TrimSpace(workspace) == "" {
		workspace = recommendedRestoreWorkspaceRoot(req.Label, req.Target(), restoreWorkspaceRootForRequest(req, deps), req.WorkspaceTemplate, deps)
	}
	return filepath.Clean(strings.TrimSpace(workspace))
}

func resolvedRestoreRunWorkspace(req *RestoreRequest, rt Env, plan *Plan, storage string, sec *secrets.Secrets, deps RestoreDeps) (string, error) {
	// Defence in depth: restore run normally enters through handleRestoreCommand,
	// but select-action handoffs also resolve a run workspace directly.
	if err := validateRestoreWorkspaceSelection(req); err != nil {
		return "", err
	}
	// Keep pure request-shape validation before filesystem checks so malformed
	// requests fail before we inspect operator-managed roots.
	if err := validateRestoreWorkspaceRoot(req); err != nil {
		return "", err
	}
	if strings.TrimSpace(req.Workspace) != "" {
		return resolvedRestoreWorkspace(req, plan, deps), nil
	}
	revision, err := findRestoreRevision(req, rt, plan, storage, sec, deps)
	if err != nil {
		return "", err
	}
	workspace, err := recommendedRestoreWorkspaceForRevisionRoot(req.Label, req.Target(), revision, restoreWorkspaceRootForRequest(req, deps), req.WorkspaceTemplate, deps)
	if err != nil {
		return "", err
	}
	return workspace, nil
}

func resolvedRestoreSelectWorkspace(req *RestoreRequest, plan *Plan, revision duplicacy.RevisionInfo, deps RestoreDeps) (string, error) {
	if strings.TrimSpace(req.Workspace) != "" {
		return resolvedRestoreWorkspace(req, plan, deps), nil
	}
	return recommendedRestoreWorkspaceForRevisionRoot(req.Label, req.Target(), revision, restoreWorkspaceRootForRequest(req, deps), req.WorkspaceTemplate, deps)
}

func recommendedRestoreWorkspaceRoot(label, target string, root string, workspaceTemplate string, deps RestoreDeps) string {
	now := deps.Now()
	template := strings.TrimSpace(workspaceTemplate)
	if template == "" {
		template = defaultRestorePlanWorkspaceTemplate
	}
	name, err := renderRestoreWorkspaceTemplate(template, restoreWorkspaceTemplateValues{
		Label:             label,
		Storage:           target,
		SnapshotTimestamp: "<restore-point-timestamp>",
		Revision:          "<revision>",
		RunTimestamp:      restoreWorkspaceTimestamp(now),
	})
	if err != nil {
		// Plan output should remain advisory even if a configured template is invalid;
		// execution paths validate templates and return the actionable error.
		name = fmt.Sprintf("%s-%s-%s", safeRestoreWorkspaceSegment(label), safeRestoreWorkspaceSegment(target), restoreWorkspaceTimestamp(now))
	}
	return filepath.Join(root, name)
}

func recommendedRestoreWorkspaceForRevisionRoot(label, target string, revision duplicacy.RevisionInfo, root string, workspaceTemplate string, deps RestoreDeps) (string, error) {
	now := deps.Now()
	snapshotTimestamp := restoreWorkspaceTimestamp(now)
	if !revision.CreatedAt.IsZero() {
		snapshotTimestamp = restoreWorkspaceTimestamp(revision.CreatedAt)
	}
	template := strings.TrimSpace(workspaceTemplate)
	if template == "" {
		template = defaultRestoreWorkspaceTemplate
	}
	name, err := renderRestoreWorkspaceTemplate(template, restoreWorkspaceTemplateValues{
		Label:             label,
		Storage:           target,
		SnapshotTimestamp: snapshotTimestamp,
		Revision:          fmt.Sprintf("%d", revision.Revision),
		RunTimestamp:      restoreWorkspaceTimestamp(now),
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(root, name), nil
}

func restoreWorkspaceRoot(deps RestoreDeps) string {
	// This is the deps fallback half of restoreWorkspaceRootForRequest; request
	// values win when the operator supplies --workspace-root.
	if strings.TrimSpace(deps.RestoreWorkspaceRoot) == "" {
		return defaultRestoreWorkspaceRoot
	}
	return filepath.Clean(strings.TrimSpace(deps.RestoreWorkspaceRoot))
}

func restoreWorkspaceRootForRequest(req *RestoreRequest, deps RestoreDeps) string {
	if req != nil && strings.TrimSpace(req.WorkspaceRoot) != "" {
		return filepath.Clean(strings.TrimSpace(req.WorkspaceRoot))
	}
	return restoreWorkspaceRoot(deps)
}

func validateRestoreWorkspaceSelection(req *RestoreRequest) error {
	if req == nil {
		return nil
	}
	if strings.TrimSpace(req.Workspace) != "" {
		if strings.TrimSpace(req.WorkspaceRoot) != "" {
			return NewRequestError("--workspace and --workspace-root cannot be used together")
		}
		if strings.TrimSpace(req.WorkspaceTemplate) != "" {
			return NewRequestError("--workspace and --workspace-template cannot be used together")
		}
	}
	if strings.TrimSpace(req.WorkspaceRoot) != "" && !filepath.IsAbs(filepath.Clean(strings.TrimSpace(req.WorkspaceRoot))) {
		return NewRequestError("--workspace-root must be an absolute path: %s", req.WorkspaceRoot)
	}
	if err := validateRestoreWorkspaceTemplate(req.WorkspaceTemplate); err != nil {
		return err
	}
	return nil
}

func applyRestoreConfigDefaults(req *RestoreRequest, cfg *config.Config) {
	if req == nil || cfg == nil {
		return
	}
	if strings.TrimSpace(req.Workspace) != "" {
		return
	}
	if strings.TrimSpace(req.WorkspaceRoot) == "" {
		req.WorkspaceRoot = cfg.RestoreWorkspaceRoot
	}
	if strings.TrimSpace(req.WorkspaceTemplate) == "" {
		req.WorkspaceTemplate = cfg.RestoreWorkspaceTemplate
	}
}

type restoreWorkspaceTemplateValues struct {
	Label             string
	Storage           string
	SnapshotTimestamp string
	Revision          string
	RunTimestamp      string
}

func restoreWorkspaceTimestamp(value time.Time) string {
	return value.Local().Format("20060102-150405")
}

func validateRestoreWorkspaceTemplate(template string) error {
	template = strings.TrimSpace(template)
	if template == "" {
		return nil
	}
	_, err := renderRestoreWorkspaceTemplate(template, restoreWorkspaceTemplateValues{
		Label:             "label",
		Storage:           "storage",
		SnapshotTimestamp: "20260424-070000",
		Revision:          "2403",
		RunTimestamp:      "20260428-120000",
	})
	return err
}

func renderRestoreWorkspaceTemplate(template string, values restoreWorkspaceTemplateValues) (string, error) {
	template = strings.TrimSpace(template)
	if template == "" {
		return "", NewRequestError("restore workspace template must not be empty")
	}
	replacements := map[string]string{
		"label":              safeRestoreWorkspaceSegment(values.Label),
		"storage":            safeRestoreWorkspaceSegment(values.Storage),
		"snapshot_timestamp": safeRestoreWorkspaceSegment(values.SnapshotTimestamp),
		"revision":           safeRestoreWorkspaceSegment(values.Revision),
		"run_timestamp":      safeRestoreWorkspaceSegment(values.RunTimestamp),
	}

	var out strings.Builder
	for i := 0; i < len(template); {
		if template[i] != '{' {
			out.WriteByte(template[i])
			i++
			continue
		}
		end := strings.IndexByte(template[i+1:], '}')
		if end < 0 {
			return "", NewRequestError("restore workspace template has an unclosed variable: %s", template)
		}
		name := template[i+1 : i+1+end]
		value, ok := replacements[name]
		if !ok {
			return "", NewRequestError("restore workspace template uses unsupported variable {%s}; supported variables are {label}, {storage}, {snapshot_timestamp}, {revision}, and {run_timestamp}", name)
		}
		out.WriteString(value)
		i += end + 2
	}

	name := strings.TrimSpace(out.String())
	if name == "" || name == "." || name == ".." {
		return "", NewRequestError("restore workspace template must produce a folder name")
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return "", NewRequestError("restore workspace template must produce one folder name, not a path: %s", template)
	}
	return name, nil
}

func safeRestoreWorkspaceSegment(value string) string {
	value = strings.TrimSpace(value)
	value = unsafeRestoreWorkspaceSegmentPattern.ReplaceAllString(value, "_")
	value = strings.Trim(value, "_")
	if value == "" {
		return "unknown"
	}
	return value
}

func validateRestoreWorkspaceRoot(req *RestoreRequest) error {
	if req == nil || strings.TrimSpace(req.WorkspaceRoot) == "" {
		return nil
	}
	root := filepath.Clean(strings.TrimSpace(req.WorkspaceRoot))
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return NewRequestError("--workspace-root does not exist: %s\nhint: create it via DSM as a shared folder or with mkdir -p", root)
		}
		return fmt.Errorf("restore workspace root is not accessible: %w", err)
	}
	if !info.IsDir() {
		return NewRequestError("--workspace-root must be a directory: %s", root)
	}
	return nil
}

func validateRestoreWorkspace(workspace, sourcePath string) error {
	workspace = filepath.Clean(strings.TrimSpace(workspace))
	if workspace == "" || workspace == "." {
		return NewRequestError("--workspace must be an absolute path")
	}
	if !filepath.IsAbs(workspace) {
		return NewRequestError("--workspace must be an absolute path: %s", workspace)
	}
	if info, err := os.Lstat(workspace); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return NewRequestError("restore workspace must not be a symbolic link: %s", workspace)
	}
	if strings.TrimSpace(sourcePath) == "" {
		return nil
	}
	source, err := resolveRestorePath(filepath.Clean(sourcePath))
	if err != nil {
		return fmt.Errorf("resolve live source path: %w", err)
	}
	resolved, err := resolveRestorePath(workspace)
	if err != nil {
		return fmt.Errorf("resolve restore workspace: %w", err)
	}
	switch {
	case resolved == source:
		return NewRequestError("restore workspace must not be the live source path: %s", workspace)
	case isPathWithin(source, resolved):
		return NewRequestError("restore workspace must not be inside the live source path: %s", workspace)
	case isPathWithin(resolved, source):
		return NewRequestError("restore workspace must not contain the live source path: %s", workspace)
	}
	return nil
}

// A new job directory, or the source during disaster recovery, may not yet
// exist. Resolve the longest existing prefix before checking for overlap.
func resolveRestorePath(name string) (string, error) {
	prefix := name
	for {
		_, err := os.Lstat(prefix)
		if !os.IsNotExist(err) || filepath.Dir(prefix) == prefix {
			resolved, err := filepath.EvalSymlinks(prefix)
			if err != nil {
				return "", err
			}
			return filepath.Join(resolved, strings.TrimPrefix(name, prefix)), nil
		}
		prefix = filepath.Dir(prefix)
	}
}

func isPathWithin(parent, child string) bool {
	if parent == "" || child == "" || !filepath.IsAbs(parent) || !filepath.IsAbs(child) {
		return false
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func ensureRestoreWorkspaceReady(workspace string) error {
	info, err := os.Stat(workspace)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(workspace, 0700)
		}
		return fmt.Errorf("restore workspace is not accessible: %w", err)
	}
	if !info.IsDir() {
		return NewRequestError("restore workspace must be a directory: %s", workspace)
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return fmt.Errorf("restore workspace cannot be read: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() == ".duplicacy" && entry.IsDir() {
			continue
		}
		return NewRequestError("restore workspace must be empty before preparation: %s", workspace)
	}
	return nil
}

func restoreWorkspaceForRead(req *RestoreRequest, plan *Plan, storage string, rt Env, allowTemporary bool, deps RestoreDeps) (string, string, func(), error) {
	if strings.TrimSpace(req.Workspace) != "" {
		workspace := resolvedRestoreWorkspace(req, plan, deps)
		if err := validateRestoreWorkspace(workspace, plan.Paths.SnapshotSource); err != nil {
			return "", "", func() {}, err
		}
		if !restoreWorkspacePrepared(workspace) {
			return "", "", func() {}, NewRequestError("restore listing with --workspace requires a workspace containing .duplicacy/preferences; omit --workspace to use a temporary read-only listing workspace")
		}
		if err := checkPreparedWorkspace(workspace, storage, false, nil); err != nil {
			return "", "", func() {}, err
		}
		return workspace, "prepared", func() {}, nil
	}
	if !allowTemporary {
		return "", "", func() {}, NewRequestError("--workspace is required")
	}
	workspace, cleanup, err := temporaryRestoreWorkspace(plan, rt)
	if err != nil {
		return "", "", func() {}, err
	}
	return workspace, "temporary", cleanup, nil
}

func temporaryRestoreWorkspace(plan *Plan, rt Env) (string, func(), error) {
	base := rt.TempDir
	tempParent := os.TempDir()
	if base != nil && strings.TrimSpace(base()) != "" {
		tempParent = base()
	}
	workspace, err := os.MkdirTemp(tempParent, "duplicacy-restore-*")
	if err != nil {
		return "", func() {}, fmt.Errorf("restore temporary workspace cannot be created: %w", err)
	}
	if err := validateRestoreWorkspace(workspace, plan.Paths.SnapshotSource); err != nil {
		_ = os.RemoveAll(workspace)
		return "", func() {}, err
	}
	return workspace, func() { _ = os.RemoveAll(workspace) }, nil
}

func findRestoreRevision(req *RestoreRequest, rt Env, plan *Plan, storage string, sec *secrets.Secrets, deps RestoreDeps) (duplicacy.RevisionInfo, error) {
	workspace, cleanup, err := temporaryRestoreWorkspace(plan, rt)
	if err != nil {
		return duplicacy.RevisionInfo{}, err
	}
	defer cleanup()
	if err := writeRestoreWorkspacePreferences(workspace, storage, sec); err != nil {
		return duplicacy.RevisionInfo{}, err
	}
	dup := duplicacy.NewWorkspaceSetup(workspace, storage, false, deps.NewRunner())
	revisions, _, err := dup.ListVisibleRevisions()
	if err != nil {
		return duplicacy.RevisionInfo{}, err
	}
	for _, revision := range revisions {
		if revision.Revision == req.Revision {
			return revision, nil
		}
	}
	return duplicacy.RevisionInfo{}, NewRequestError("revision %d was not found in the visible revision list", req.Revision)
}

func prepareRestoreWorkspace(workspace, storage string, sec *secrets.Secrets) error {
	return checkPreparedWorkspace(workspace, storage, true, sec)
}

// Read-only listing and confirmed restores share all identity and link checks.
func checkPreparedWorkspace(workspace, storage string, prepare bool, sec *secrets.Secrets) error {
	admin := filepath.Join(workspace, ".duplicacy")
	names := [...]string{workspace, admin, filepath.Join(admin, "preferences")}
	var existing [3]os.FileInfo
	for i, name := range names {
		info, err := os.Lstat(name)
		if prepare && os.IsNotExist(err) {
			if err := ensureRestoreWorkspaceReady(workspace); err != nil {
				return err
			}
			return writeRestoreWorkspacePreferences(workspace, storage, sec)
		}
		if err != nil {
			return err
		}
		wantDir := i < len(names)-1
		if (wantDir && !info.IsDir()) || (!wantDir && (!info.Mode().IsRegular() || multipleLinks(info))) {
			return NewRequestError("unsafe restore workspace entry: %s", name)
		}
		existing[i] = info
	}

	// Older drills could have group-readable credentials. Open and check
	// all three entries before changing anything. Use the same descriptors
	// for validation and chmod so a replaced pathname cannot redirect it.
	var files [3]*os.File
	for i, name := range names {
		f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(existing[i], info) || (!info.IsDir() && multipleLinks(info)) {
			return NewRequestError("restore workspace entry changed during preparation: %s", name)
		}
		files[i] = f
	}
	if err := checkRestorePreferences(files[2], workspace, storage); err != nil {
		return err
	}
	if !prepare {
		return nil
	}
	for i, mode := range [...]os.FileMode{0700, 0700, 0600} {
		if err := files[i].Chmod(mode); err != nil {
			return fmt.Errorf("secure restore workspace: %w", err)
		}
	}
	return nil
}

// The CLI honours an explicit repository path even when run in a different
// directory. A reused job must still target this workspace and storage.
func checkRestorePreferences(file io.Reader, workspace, storage string) error {
	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	var prefs []struct{ Name, ID, Repository, Storage string }
	if json.Unmarshal(data, &prefs) == nil && len(prefs) == 1 {
		p := prefs[0]
		if p.Name == "default" && p.ID == duplicacy.DefaultSnapshotID && p.Storage == storage &&
			(p.Repository == "" || p.Repository == workspace) {
			return nil
		}
	}
	return NewRequestError("restore preferences do not match this drill workspace and storage, use a fresh workspace")
}

func writeRestoreWorkspacePreferences(workspace, storage string, sec *secrets.Secrets) error {
	dup := duplicacy.NewWorkspaceSetup(workspace, storage, false, nil)
	if err := dup.CreateDirs(); err != nil {
		return err
	}
	// Never recursively chmod a workspace. Only these three paths belong
	// to the wrapper, and the preferences may contain storage credentials.
	for _, dir := range []string{workspace, dup.DuplicacyDir} {
		if err := os.Chmod(dir, 0700); err != nil {
			return err
		}
	}
	if err := dup.WritePreferences(sec); err != nil {
		return err
	}
	return os.Chmod(dup.PrefsFile, 0600)
}

func restoreWorkspacePrepared(workspace string) bool {
	admin := filepath.Join(workspace, ".duplicacy")
	for _, dir := range []string{workspace, admin} {
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
			return false
		}
	}
	info, err := os.Lstat(filepath.Join(admin, "preferences"))
	return err == nil && info.Mode().IsRegular() && !multipleLinks(info)
}

func restoreWorkspaceProfileOwnership(meta Metadata, workspace string) error {
	if !meta.HasProfileOwner || strings.TrimSpace(workspace) == "" {
		return nil
	}
	return filepath.WalkDir(workspace, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("restore workspace ownership walk failed at %s: %w", path, err)
		}
		if !entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if multipleLinks(info) {
				return fmt.Errorf("refusing to change ownership of a hard link at %s", path)
			}
		}
		return ChownProfilePath(meta, path)
	})
}
