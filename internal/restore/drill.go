package restore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/restorepicker"
)

// The CLI restores directory modes parent first. A Synology directory can
// have mode 000 and grant access only through an inherited DSM ACL. Replaying
// that mode in a plain workspace locks the operator out before the CLI can
// even stat the child. Manage directories here and let Duplicacy restore data.
type drillSelection struct {
	pattern     *regexp.Regexp
	entries     []duplicacy.RestoreEntry
	before      map[string]os.FileInfo
	directories map[string]os.FileInfo
}

func drillPattern(selection string) string {
	// Pass the same anchored expression to Duplicacy and the manifest walker.
	// A path is a glob, never a list of filter directives or an @include file.
	return restorepicker.ParseScope(selection).Pattern
}

func drillFilters(selection string) []string {
	filters := []string{"e:/$", "e:^\\.duplicacy(/|$)"}
	if selection != "" {
		// Once any exclusion exists Duplicacy includes unmatched paths.
		// This final exclusion keeps a selective restore inside its scope.
		filters = append(filters, "i:"+drillPattern(selection), "e:.*")
	}
	return filters
}

type selectionIndex struct {
	exact, prefixes map[string]*drillSelection
	patterns        []*drillSelection
	full            *drillSelection
}

func indexSelections(paths []string) (map[string]*drillSelection, *selectionIndex, error) {
	jobs := make(map[string]*drillSelection, len(paths))
	index := &selectionIndex{exact: make(map[string]*drillSelection), prefixes: make(map[string]*drillSelection)}
	for _, name := range paths {
		if jobs[name] != nil {
			continue
		}
		s := &drillSelection{}
		jobs[name] = s
		scope := restorepicker.ParseScope(name)
		switch scope.Kind {
		case restorepicker.File:
			index.exact[scope.Path] = s
		case restorepicker.Subtree:
			index.prefixes[scope.Path] = s
		case restorepicker.Revision:
			index.full = s
		case restorepicker.Glob:
			re, err := regexp.Compile(scope.Pattern)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid restore path: %w", err)
			}
			s.pattern = re
			index.patterns = append(index.patterns, s)
		}
	}
	return jobs, index, nil
}

func reservedPath(name string) bool {
	return name == ".duplicacy" || strings.HasPrefix(name, ".duplicacy/")
}

func checkEncoding(entry duplicacy.RestoreEntry) error {
	// Go regular expressions decode invalid UTF-8 as U+FFFD, just like
	// Duplicacy's JSON encoder. Neither can distinguish the original bytes.
	if strings.ContainsRune(entry.Path, '\uFFFD') || strings.ContainsRune(entry.Link, '\uFFFD') {
		return fmt.Errorf("ambiguous filename or link encoding at %q, select an unaffected path or rename the source and back up again", entry.Path)
	}
	return nil
}

func (index *selectionIndex) add(entry duplicacy.RestoreEntry) error {
	if reservedPath(entry.Path) {
		return nil
	}
	matched := false
	add := func(s *drillSelection) {
		if s != nil {
			s.entries = append(s.entries, entry)
			matched = true
		}
	}
	add(index.full)
	add(index.exact[entry.Path])
	if len(index.prefixes) > 0 {
		for i, c := range entry.Path {
			if c == '/' {
				add(index.prefixes[entry.Path[:i+1]])
			}
		}
	}
	for _, s := range index.patterns {
		if s.pattern.MatchString(entry.Path) {
			add(s)
		}
	}
	if matched {
		return checkEncoding(entry)
	}
	return nil
}

func readDrillSelections(ctx context.Context, dup *duplicacy.Setup, revision int, paths []string) (map[string]*drillSelection, error) {
	selections, index, err := indexSelections(paths)
	if err != nil {
		return nil, err
	}
	err = dup.WalkRestoreManifest(ctx, revision, index.add)
	if err != nil {
		return nil, fmt.Errorf("read restore manifest for revision %d: %w", revision, err)
	}
	for _, name := range paths {
		if name != "" && len(selections[name].entries) == 0 {
			return nil, fmt.Errorf("no entries matched %q in revision %d", name, revision)
		}
	}
	return selections, nil
}

func (job *restoreRunContext) restoreDrill(ctx context.Context, dup *duplicacy.Setup, revision int, name string) (output string, err error) {
	if job.selections == nil {
		paths := job.paths
		if len(paths) == 0 {
			paths = []string{name}
		}
		var err error
		job.selections, err = readDrillSelections(ctx, dup, revision, paths)
		if err != nil {
			return "", err
		}
	}
	s := job.selections[name]
	root, err := os.OpenRoot(dup.DuplicacyRoot)
	if err != nil {
		return "", err
	}
	defer root.Close()
	started := false
	defer func() {
		// Native restore may have applied archived permissions to a prefix
		// of this path even if the process exits with a non-zero status.
		if err != nil {
			if cleanupErr := s.recoverPartial(root, started); cleanupErr != nil {
				err = errors.Join(err, cleanupErr)
				if output != "" {
					output += "\n" + cleanupErr.Error()
				}
			}
		}
	}()
	if err := s.prepare(ctx, root); err != nil {
		return "", fmt.Errorf("prepare drill permissions: %w", err)
	}
	started = true
	output, err = dup.RestoreDrillContext(ctx, revision, drillFilters(name)...)
	if err != nil {
		return output, err
	}
	if err := s.finish(ctx, root); err != nil {
		return "", fmt.Errorf("check restored workspace: %w", err)
	}
	return output, nil
}

// Reject links at directory boundaries, even if they point back inside the
// job. A prepared workspace can contain a partial previous restore.
func (s *drillSelection) prepare(ctx context.Context, root *os.Root) error {
	s.before = make(map[string]os.FileInfo)
	s.directories = make(map[string]os.FileInfo)
	leaves := make(map[string]bool)
	for _, e := range s.entries {
		if !os.FileMode(e.Mode).IsDir() {
			if leaves[e.Path] {
				return fmt.Errorf("duplicate file entry at %q", e.Path)
			}
			leaves[e.Path] = true
		}
	}
	var ensureDir func(string) error
	ensureDir = func(name string) error {
		if name == "." || s.directories[name] != nil {
			return nil
		}
		if leaves[name] {
			return fmt.Errorf("non-directory used as a parent: %q", name)
		}
		if err := ensureDir(path.Dir(name)); err != nil {
			return err
		}
		st, err := root.Lstat(name)
		switch {
		case os.IsNotExist(err):
			if err := root.Mkdir(name, 0700); err != nil {
				return err
			}
		case err != nil:
			return err
		case !st.IsDir():
			return fmt.Errorf("expected real directory at %q", name)
		}
		if err := root.Chmod(name, 0700); err != nil {
			return err
		}
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("cannot identify prepared directory %q", name)
		}
		s.directories[name] = info
		return nil
	}
	for _, e := range s.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		// path.Dir("album/") is "album", including empty directories.
		if err := ensureDir(path.Dir(e.Path)); err != nil {
			return err
		}
		if !os.FileMode(e.Mode).IsDir() {
			if err := s.checkLeaf(root, e, true); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func multipleLinks(st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink > 1
}

func (s *drillSelection) checkLeaf(root *os.Root, e duplicacy.RestoreEntry, preparing bool) error {
	info, err := root.Lstat(e.Path)
	if preparing && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if e.Link != "" {
		target, err := root.Readlink(e.Path)
		if err != nil || target != e.Link {
			return fmt.Errorf("unexpected symbolic link at %q", e.Path)
		}
		return nil
	}
	if !info.Mode().IsRegular() || multipleLinks(info) {
		return fmt.Errorf("expected a regular file with one link at %q", e.Path)
	}
	// Native restore may truncate a pre-existing destination for an
	// empty snapshot file, even without -overwrite.
	if preparing && e.Size == 0 && info.Size() != 0 {
		return fmt.Errorf("refusing to truncate an existing file at %q", e.Path)
	}
	if preparing {
		// Track only pre-existing regular files. The manifest already
		// records all absent leaves, even for a large initial restore.
		s.before[e.Path] = info
	} else if previous := s.before[e.Path]; previous != nil && !os.SameFile(previous, info) {
		return fmt.Errorf("existing file replaced at %q", e.Path)
	}
	mode := 0600 | os.FileMode(e.Mode)&0100
	// Hashing needs read permission only. Avoid gratuitous chmod of
	// operator files before native conflict detection.
	if preparing && info.Mode().Perm()&0400 != 0 {
		return nil
	}
	if info.Mode() != mode {
		if err := root.Chmod(e.Path, mode); err != nil {
			return err
		}
	}
	if !preparing {
		if info.Size() != e.Size {
			return fmt.Errorf("unexpected restored file size at %q", e.Path)
		}
		f, err := root.Open(e.Path)
		if err != nil {
			return err
		}
		return f.Close()
	}
	return nil
}

func (s *drillSelection) finish(ctx context.Context, root *os.Root) error {
	for _, e := range s.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if os.FileMode(e.Mode).IsDir() {
			name := strings.TrimSuffix(e.Path, "/")
			info, err := root.Lstat(name)
			if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
				return fmt.Errorf("expected private directory at %q", name)
			}
			stamp := time.Unix(e.Time, 0)
			if err := root.Chtimes(name, stamp, stamp); err != nil {
				return err
			}
		} else if err := s.checkLeaf(root, e, false); err != nil {
			return err
		}
	}
	return nil
}

// After an interrupted transfer never descend through a replaced directory or
// chmod a symlink, a hard link or a different inode at an existing filename.
// An absent leaf is eligible only once native restore has actually started.
func (s *drillSelection) recoverPartial(root *os.Root, started bool) error {
	var first error
	for _, e := range s.entries {
		if !os.FileMode(e.Mode).IsRegular() {
			continue
		}
		name := e.Path
		before := s.before[name]
		if before == nil && !started {
			continue
		}
		if err := s.recoverLeaf(root, e, before); err != nil && first == nil {
			first = fmt.Errorf("incomplete drill, could not repair %q: %w", name, err)
		}
	}
	return first
}

func (s *drillSelection) recoverLeaf(root *os.Root, e duplicacy.RestoreEntry, before os.FileInfo) error {
	name := e.Path
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		st, err := root.Lstat(parent)
		if err != nil || !st.IsDir() || !os.SameFile(st, s.directories[parent]) {
			return fmt.Errorf("parent %q changed", parent)
		}
	}
	info, err := root.Lstat(name)
	if os.IsNotExist(err) && before == nil {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || multipleLinks(info) || (before != nil && !os.SameFile(info, before)) || (before == nil && info.Size() > e.Size) {
		return errors.New("unsafe or replaced file")
	}
	mode := os.FileMode(0600)
	if before != nil {
		mode = before.Mode().Perm()
	}
	if info.Mode() == mode {
		return nil
	}
	return root.Chmod(name, mode)
}
