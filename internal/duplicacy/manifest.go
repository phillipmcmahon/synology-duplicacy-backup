package duplicacy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
)

// RestoreEntry contains the metadata printed by duplicacy cat. Directories
// retain their trailing slash. Mode uses Go's fs.FileMode bits, Time is Unix
// seconds, and Link is the symlink target verbatim.
type RestoreEntry struct {
	Path string
	Mode uint32
	Size int64
	Time int64
	Link string
}

type manifestStreamer interface {
	StreamInDirWithStderr(context.Context, string, func(io.Reader) error, io.Writer, string, ...string) error
}

var errInvalidManifest = errors.New("invalid or incomplete Duplicacy restore manifest")

// cat diagnostics can appear on either stream. Retain a small prefix
// only until process exit and release only fixed, non-sensitive categories.
type manifestDiagnostic []byte

func (d *manifestDiagnostic) Write(p []byte) (int, error) {
	*d = append(*d, p[:min(len(p), 4096-len(*d))]...)
	return len(p), nil
}

func manifestFailure(revision int, stdout, stderr manifestDiagnostic) error {
	preamble, _, _ := strings.Cut(string(stdout), "{")
	text := strings.ToLower(preamble + "\n" + string(stderr))
	reason := "native command failed"
	switch {
	case strings.Contains(text, fmt.Sprintf("snapshot %s at revision %d does not exist", DefaultSnapshotID, revision)):
		reason = "snapshot does not exist, check restore list-revisions"
	case strings.Contains(text, "permission denied"), strings.Contains(text, "accessdenied"), strings.Contains(text, "access denied"), strings.Contains(text, "forbidden"):
		reason = "storage access denied, check credentials and permissions"
	case strings.Contains(text, "failed to download"), strings.Contains(text, "failed to load"), strings.Contains(text, "failed to connect"), strings.Contains(text, "connection refused"), strings.Contains(text, "timeout"):
		reason = "storage unavailable or unreadable"
	}
	return fmt.Errorf("duplicacy cat failed for revision %d: %s", revision, reason)
}

// WalkRestoreManifest reads a single snapshot without retaining its file or
// chunk lists. Callers must discard any partial results if the walk fails.
func (s *Setup) WalkRestoreManifest(ctx context.Context, revision int, visit func(RestoreEntry) error) error {
	if s.DryRun {
		return nil
	}
	if revision < 1 || visit == nil || s.Runner == nil || s.DuplicacyRoot == "" {
		return errors.New("restore manifest requires a workspace, runner, positive revision and visitor")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	args := []string{"-no-script", "cat", "-r", strconv.Itoa(revision)}
	var parseErr, runErr error
	var stdout, stderr manifestDiagnostic
	if stream, ok := s.Runner.(manifestStreamer); ok {
		read := func(r io.Reader) error {
			parseErr = decodeManifest(ctx, io.TeeReader(r, &stdout), revision, visit)
			return parseErr
		}
		runErr = stream.StreamInDirWithStderr(ctx, s.DuplicacyRoot, read, &stderr, "duplicacy", args...)
	} else {
		// Keep older Runner implementations and in-memory test doubles usable.
		var out, diag string
		out, diag, runErr = s.Runner.RunInDir(ctx, s.DuplicacyRoot, "duplicacy", args...)
		if runErr == nil {
			parseErr = decodeManifest(ctx, strings.NewReader(out), revision, visit)
		} else {
			_, _ = io.WriteString(&stdout, out[:min(len(out), 4096)])
			_, _ = io.WriteString(&stderr, diag[:min(len(diag), 4096)])
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if runErr != nil && (parseErr == nil || (errors.Is(parseErr, errInvalidManifest) && !errors.Is(runErr, errInvalidManifest))) {
		return manifestFailure(revision, stdout, stderr)
	}
	return parseErr
}

func decodeManifest(ctx context.Context, r io.Reader, revision int, visit func(RestoreEntry) error) error {
	// Some CLI versions print status lines before the JSON object. Avoid
	// scanning the first JSON line, which may itself contain a large array.
	br := bufio.NewReader(r)
	for {
		b, err := br.ReadByte()
		if err != nil {
			return errInvalidManifest
		}
		if b == '{' {
			_ = br.UnreadByte()
			break
		}
		if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
			if _, err := br.ReadSlice('\n'); err != nil {
				return errInvalidManifest
			}
		}
	}
	d := json.NewDecoder(br)
	_, _ = d.Token() // opening brace checked above
	var idSeen, revisionSeen, filesSeen bool
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return errInvalidManifest
		}
		switch key {
		case "id":
			var id string
			if idSeen || d.Decode(&id) != nil || id != DefaultSnapshotID {
				return errInvalidManifest
			}
			idSeen = true
		case "revision":
			var n int
			if revisionSeen || d.Decode(&n) != nil || n != revision {
				return errInvalidManifest
			}
			revisionSeen = true
		case "files":
			// Duplicacy 3.3.1 prints files after the snapshot header. Verify
			// identity before allowing any entry through to the visitor.
			if filesSeen || !idSeen || !revisionSeen {
				return errInvalidManifest
			}
			if err := walkManifestFiles(ctx, d, visit); err != nil {
				return err
			}
			filesSeen = true
		default:
			if !skipManifestValue(ctx, d) {
				return errInvalidManifest
			}
		}
	}
	if end, err := d.Token(); !filesSeen || err != nil || end != json.Delim('}') {
		return errInvalidManifest
	}
	if _, err := d.Token(); err != io.EOF {
		return errInvalidManifest
	}
	return nil
}

// Skip arrays such as chunks and lengths one token at a time. Decoding into
// json.RawMessage would still buffer the entire array.
func skipManifestValue(ctx context.Context, d *json.Decoder) bool {
	depth := 0
	for {
		tok, err := d.Token()
		if err != nil || ctx.Err() != nil {
			return false
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth == 0 {
			return true
		}
	}
}

func walkManifestFiles(ctx context.Context, d *json.Decoder, visit func(RestoreEntry) error) error {
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return errInvalidManifest
	}
	for d.More() {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Distinguish missing or null metadata from legitimate zero values.
		var item struct {
			Path string
			Mode *uint32
			Size *int64
			Time *int64
			Link string
		}
		if err := d.Decode(&item); err != nil || item.Mode == nil || item.Size == nil || item.Time == nil || *item.Size < 0 {
			return errInvalidManifest
		}
		kind := fs.FileMode(*item.Mode).Type()
		// U+FFFD is ambiguous in cat output. Let the caller reject it
		// inside the requested scope without blocking disjoint paths.
		path := strings.TrimSuffix(item.Path, "/")
		if path == "." || !fs.ValidPath(path) || strings.ContainsRune(path, 0) ||
			(kind != 0 && kind != fs.ModeDir && kind != fs.ModeSymlink) ||
			(kind == fs.ModeDir) != strings.HasSuffix(item.Path, "/") ||
			(kind == fs.ModeSymlink) != (item.Link != "") || strings.ContainsRune(item.Link, 0) {
			return errInvalidManifest
		}
		if err := visit(RestoreEntry{Path: item.Path, Mode: *item.Mode, Size: *item.Size, Time: *item.Time, Link: item.Link}); err != nil {
			return err
		}
	}
	if t, err := d.Token(); err != nil || t != json.Delim(']') {
		return errInvalidManifest
	}
	return nil
}
