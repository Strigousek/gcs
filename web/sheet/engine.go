// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package sheet

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"time"
)

const workerStartTimeout = 30 * time.Second

// Engine calculates sheets in a separate process, one at a time. A file holds scripts, which can neither be stopped
// nor kept from exhausting memory within a process, so the worker is killed when a file takes too much of either, and
// the next file gets a new one. It is safe for concurrent use.
type Engine struct {
	turn        chan struct{}
	worker      *worker
	dataDir     string
	timeout     time.Duration
	memoryLimit uint64
}

type worker struct {
	process *os.Process
	in      io.WriteCloser
	pipe    io.Closer
	out     *bufio.Reader
	done    chan struct{} // Closed once the process has ended
}

// NewEngine creates an Engine that keeps the GCS settings in dataDir and allows each file the given time and, on Linux
// only, a worker the given bytes of memory. A memoryLimit of 0 is none.
func NewEngine(dataDir string, timeout time.Duration, memoryLimit uint64) *Engine {
	return &Engine{turn: make(chan struct{}, 1), dataDir: dataDir, timeout: timeout, memoryLimit: memoryLimit}
}

// Load recalculates the character file in data and returns its sheet. It fails with an error that wraps ErrInvalid or
// ErrTooCostly if the file is to blame. The context only ends the wait for other files.
func (e *Engine) Load(ctx context.Context, data []byte) (*Sheet, error) {
	select {
	case e.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-e.turn }()
	if e.worker != nil && !e.worker.alive() {
		e.stop()
	}
	if e.worker == nil {
		if err := e.start(); err != nil {
			return nil, fmt.Errorf("unable to start the sheet worker: %w", err)
		}
	}
	kind, content, err := e.worker.exchange(e.timeout, func(w io.Writer) error { return writeContent(w, data) })
	if err != nil {
		e.stop()
		return nil, fmt.Errorf("%w: %w", ErrTooCostly, err)
	}
	if kind == replyInvalid {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, content)
	}
	var sheet Sheet
	if err = json.Unmarshal(content, &sheet); err != nil {
		return nil, err
	}
	return &sheet, nil
}

// Close ends the worker process. The Engine must not be in use.
func (e *Engine) Close() {
	if e.worker != nil {
		e.stop()
	}
}

func (e *Engine) start() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(path)
	cmd.Env = append(os.Environ(), workerDataDirEnv+"="+e.dataDir,
		workerMemoryLimitEnv+"="+strconv.FormatUint(e.memoryLimit, 10))
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	w := &worker{process: cmd.Process, in: in, pipe: out, out: bufio.NewReader(out), done: make(chan struct{})}
	go func() {
		// Not cmd.Wait, which would close the pipes while they may still be in use.
		if _, waitErr := cmd.Process.Wait(); waitErr != nil {
			slog.Error("unable to wait for the sheet worker", "error", waitErr)
		}
		close(w.done)
	}()
	e.worker = w
	kind, _, err := e.worker.exchange(workerStartTimeout, func(io.Writer) error { return nil })
	if err == nil && kind != replyReady {
		err = errors.New("unexpected reply")
	}
	if err != nil {
		e.stop()
	}
	return err
}

func (e *Engine) stop() {
	w := e.worker
	e.worker = nil
	w.kill()
	<-w.done
	if err := errors.Join(w.in.Close(), w.pipe.Close()); err != nil {
		slog.Debug("unable to close the sheet worker's pipes", "error", err)
	}
}

func (w *worker) kill() {
	if err := w.process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		slog.Error("unable to kill the sheet worker", "error", err)
	}
}

func (w *worker) alive() bool {
	select {
	case <-w.done:
		return false
	default:
		return true
	}
}

// exchange sends a request and returns the reply. It kills the process, which makes both fail, once the timeout ends.
func (w *worker) exchange(timeout time.Duration, send func(w io.Writer) error) (kind byte, content []byte, err error) {
	timer := time.AfterFunc(timeout, w.kill)
	defer timer.Stop()
	if err = send(w.in); err != nil {
		return 0, nil, err
	}
	return readMessage(w.out)
}
