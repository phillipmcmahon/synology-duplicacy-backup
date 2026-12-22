package exec

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestStreamInDir(t *testing.T) {
	r := NewCommandRunner(newTestLogger(t), false)
	dir := t.TempDir()
	var out strings.Builder
	read := func(in io.Reader) error {
		_, err := io.Copy(&out, in)
		return err
	}
	err := r.StreamInDir(t.Context(), dir, read, "sh", "-c", "pwd; echo private >&2")
	if err != nil || strings.TrimSpace(out.String()) != dir {
		t.Fatalf("StreamInDir: %v, output %q", err, out.String())
	}
	r.SetDebugCommands(false)
	err = r.StreamInDir(t.Context(), dir, read, "sh", "-c", "echo private >&2; exit 2")
	if err == nil || strings.Contains(err.Error(), "private") {
		t.Fatalf("expected a sanitised failure, got %v", err)
	}
	if err := r.StreamInDir(t.Context(), dir, read, "./absent"); err == nil {
		t.Fatal("missing executable succeeded")
	}
}

func TestStreamInDirDryRun(t *testing.T) {
	r := NewCommandRunner(newTestLogger(t), true)
	err := r.StreamInDir(t.Context(), "", func(io.Reader) error {
		t.Fatal("dry run invoked consumer")
		return nil
	}, "./absent")
	if err != nil {
		t.Fatal(err)
	}
}

func TestStreamInDirEarlyReturn(t *testing.T) {
	r := NewCommandRunner(newTestLogger(t), false)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	sentinel := errors.New("stop")
	err := r.StreamInDir(ctx, "", func(in io.Reader) error {
		if _, err := io.CopyN(io.Discard, in, 1); err != nil {
			return err
		}
		return sentinel
	}, "yes")
	if err != sentinel {
		t.Fatalf("consumer error was lost: %v", err)
	}
	// More than a pipe buffer of unread stdout must not block Wait.
	err = r.StreamInDir(ctx, "", func(in io.Reader) error {
		return nil
	}, "head", "-c", "1048576", "/dev/zero")
	if err != nil {
		t.Fatal(err)
	}
}

func TestStreamInDirCancellation(t *testing.T) {
	r := NewCommandRunner(newTestLogger(t), false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := r.StreamInDir(ctx, "", func(in io.Reader) error {
		cancel()
		_, err := io.Copy(io.Discard, in)
		return err
	}, "sleep", "10")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestStreamNativeFailureAndDiagnosticWriter(t *testing.T) {
	r := NewCommandRunner(newTestLogger(t), false)
	var stderr strings.Builder
	sentinel := errors.New("empty response")
	err := r.StreamInDirWithStderr(t.Context(), t.TempDir(), func(stdout io.Reader) error {
		if _, err := io.Copy(io.Discard, stdout); err != nil {
			t.Fatal(err)
		}
		return sentinel
	}, &stderr, "sh", "-c", "echo secret >&2; exit 23")
	if err == nil || errors.Is(err, sentinel) || !strings.Contains(err.Error(), "23") || strings.Contains(err.Error(), "secret") || stderr.String() != "secret\n" {
		t.Fatalf("err=%v, stderr=%q", err, stderr.String())
	}
}
