package workflow

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"

	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/duplicacy"
	"github.com/phillipmcmahon/synology-duplicacy-backup/internal/lock"
)

// Duplicacy's ordinary two-step prune stores its next collection locally.
// Isolate the numeric records by storage URL, including the bucket and prefix.
// Never persist the disposable preferences, keys or other cached metadata.
type pruneCollections struct {
	guard   *os.File
	durable string
	cache   string
}

func (e *Executor) loadPruneCollections() (*pruneCollections, error) {
	args := e.plan.Config.PruneArgs
	if slices.Contains(args, "-exclusive") {
		return nil, nil
	}
	durable := filepath.Join(e.meta.StateDir, fmt.Sprintf("fossils-%x", sha256.Sum256([]byte(e.plan.Paths.BackupTarget))))
	for _, dir := range []string{e.meta.StateDir, durable} {
		if err := preparePrivateDirectory(e.meta, dir); err != nil {
			return nil, err
		}
	}
	guard, err := lock.Guard(durable+".guard", e.meta.ProfileOwnerUID, e.meta.ProfileOwnerGID, e.meta.HasProfileOwner, false)
	if err != nil {
		return nil, fmt.Errorf("lock prune collections: %w", err)
	}

	cache := filepath.Join(e.dup.DuplicacyDir, "cache", "default", "fossils")
	if err := os.MkdirAll(cache, 0700); err != nil {
		_ = guard.Close()
		return nil, err
	}
	if err := copyCollections(Metadata{}, durable, cache, false); err != nil {
		_ = guard.Close()
		return nil, fmt.Errorf("load prune collections: %w", err)
	}
	return &pruneCollections{guard: guard, durable: durable, cache: cache}, nil
}

func (e *Executor) applyPrune(collections *pruneCollections) (string, string, error) {
	stdout, stderr, runErr := e.dup.RunPrune(e.plan.Config.PruneArgs)
	if collections == nil {
		return stdout, stderr, runErr
	}
	// An interrupted prune may already have committed a new collection.
	// Do not discard previous records unless Duplicacy completed successfully.
	complete := runErr == nil && duplicacy.ParseWarnings(stdout, stderr).FailedDeletions == 0
	if err := copyCollections(e.meta, collections.cache, collections.durable, complete); err != nil {
		return stdout, stderr, errors.Join(runErr, fmt.Errorf("save prune collections: %w", err))
	}
	return stdout, stderr, runErr
}

func collectionNames(path string) (map[string]bool, error) {
	dir, err := openOwnedDirectory(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if _, err := strconv.ParseUint(name, 10, 64); err != nil {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("invalid collection %q in %s", name, path)
		}
		names[name] = true
	}
	return names, nil
}

func copyCollections(meta Metadata, from, to string, retire bool) error {
	sources, err := collectionNames(from)
	if err != nil {
		return err
	}
	destinations, err := collectionNames(to)
	if err != nil {
		return err
	}
	for name := range sources {
		source, err := os.OpenFile(filepath.Join(from, name), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		err = writePrivateFile(meta, filepath.Join(to, name), source)
		_ = source.Close()
		if err != nil {
			return err
		}
		delete(destinations, name)
	}
	if retire {
		for name := range destinations {
			if err := os.Remove(filepath.Join(to, name)); err != nil {
				return err
			}
		}
	}
	return nil
}
