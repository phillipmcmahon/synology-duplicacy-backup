package exec

import (
	"context"
	"io"
	"os/exec"
	"time"
)

// StreamInDir passes stdout directly to consume. Neither output stream is
// captured or logged. A consumer error stops and reaps the child immediately.
func (r *CommandRunner) StreamInDir(ctx context.Context, dir string, consume func(io.Reader) error, cmd string, args ...string) error {
	return r.StreamInDirWithStderr(ctx, dir, consume, nil, cmd, args...)
}

// StreamInDirWithStderr passes stderr to a separate consumer. The writer
// must drain all bytes and bound its own storage. Never log either stream.
func (r *CommandRunner) StreamInDirWithStderr(ctx context.Context, dir string, consume func(io.Reader) error, stderr io.Writer, cmd string, args ...string) error {
	if r.dryRun {
		r.log.DryRun("%s", formatCommand(cmd, args))
		return nil
	}
	if r.debugCommands {
		r.log.Debug("exec: %s", formatCommand(cmd, args))
	}

	c := exec.CommandContext(ctx, cmd, args...)
	c.Dir = dir
	c.Stderr = stderr
	c.WaitDelay = time.Second
	stdout, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}

	// A descendant may still have the write end open after cancellation.
	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stop()

	err = consume(stdout)
	if err == nil {
		// Drain any output the consumer didn't need before waiting for exit.
		_, err = io.Copy(io.Discard, stdout)
	}
	if err != nil {
		_ = c.Process.Kill()
	}
	waitErr := c.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// A normal nonzero exit is distinct from a process killed by the
		// parser. Retain it for callers that collect redacted diagnostics.
		if stderr != nil && c.ProcessState != nil && c.ProcessState.ExitCode() > 0 {
			return waitErr
		}
		return err
	}
	return waitErr
}
