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
	libraryDir  string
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

// NewEngine creates an Engine that keeps the GCS settings in dataDir, takes library items from libraryDir and allows
// each file the given time and, on Linux only, a worker the given bytes of memory. A memoryLimit of 0 is none.
func NewEngine(dataDir, libraryDir string, timeout time.Duration, memoryLimit uint64) *Engine {
	return &Engine{
		turn:        make(chan struct{}, 1),
		dataDir:     dataDir,
		libraryDir:  libraryDir,
		timeout:     timeout,
		memoryLimit: memoryLimit,
	}
}

// Load recalculates the character file in data and returns its sheet. It fails with an error that wraps ErrInvalid or
// ErrTooCostly if the file is to blame. The context only ends the wait for other files.
func (e *Engine) Load(ctx context.Context, data []byte) (*Sheet, error) {
	sheet, _, err := e.exchange(ctx, &message{kind: requestLoad, body: data})
	return sheet, err
}

// Edit makes a change, in the JSON form the client sends it in, to the character file in data and returns the new sheet
// and file, the latter nil if the change makes no difference. Besides those of Load, it fails with an *EditError if
// the change can't be made.
func (e *Engine) Edit(ctx context.Context, data, change []byte) (*Sheet, []byte, error) {
	return e.exchange(ctx, &message{kind: requestEdit, head: change, body: data})
}

// New creates a character with the points, whose record gives the reason for them, and returns its sheet and file.
func (e *Engine) New(ctx context.Context, name, player, points, reason string) (*Sheet, []byte, error) {
	head, err := json.Marshal(&newRequest{Name: name, Player: player, Points: points, Reason: reason})
	if err != nil {
		return nil, nil, err
	}
	return e.exchange(ctx, &message{kind: requestNew, head: head})
}

// Parts returns what there is to decide about the library item that an edit, in the JSON form the client sends it in,
// would put on the character in data. It fails as Edit does.
func (e *Engine) Parts(ctx context.Context, data, change []byte) ([]*Part, error) {
	reply, err := e.request(ctx, &message{kind: requestParts, head: change, body: data})
	if err != nil {
		return nil, err
	}
	var parts []*Part
	err = json.Unmarshal(reply.head, &parts)
	return parts, err
}

// Template returns what a template edit, in the JSON form the client sends it in, would do to the character in data. It
// fails as Edit does.
func (e *Engine) Template(ctx context.Context, data, change []byte) (*Template, error) {
	reply, err := e.request(ctx, &message{kind: requestTemplate, head: change, body: data})
	if err != nil {
		return nil, err
	}
	var template Template
	err = json.Unmarshal(reply.head, &template)
	return &template, err
}

// Details returns the parts of the item an edit, in the JSON form the client sends it in, names that have forms of their
// own. It fails as Edit does.
func (e *Engine) Details(ctx context.Context, data, change []byte) (*Details, error) {
	reply, err := e.request(ctx, &message{kind: requestDetails, head: change, body: data})
	if err != nil {
		return nil, err
	}
	var details Details
	err = json.Unmarshal(reply.head, &details)
	return &details, err
}

// Library returns everything in the library that can be put on a character.
func (e *Engine) Library(ctx context.Context) ([]*LibraryItem, error) {
	reply, err := e.request(ctx, &message{kind: requestLibrary})
	if err != nil {
		return nil, err
	}
	var items []*LibraryItem
	err = json.Unmarshal(reply.head, &items)
	return items, err
}

func (e *Engine) exchange(ctx context.Context, request *message) (*Sheet, []byte, error) {
	reply, err := e.request(ctx, request)
	if err != nil {
		return nil, nil, err
	}
	var sheet Sheet
	if err = json.Unmarshal(reply.head, &sheet); err != nil {
		return nil, nil, err
	}
	if len(reply.body) == 0 {
		return &sheet, nil, nil
	}
	return &sheet, reply.body, nil
}

func (e *Engine) request(ctx context.Context, request *message) (*message, error) {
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
	reply, err := e.worker.exchange(e.timeout, request)
	if err != nil {
		e.stop()
		return nil, fmt.Errorf("%w: %w", ErrTooCostly, err)
	}
	switch reply.kind {
	case replyInvalid:
		return nil, fmt.Errorf("%w: %s", ErrInvalid, reply.head)
	case replyRejected:
		var rejected EditError
		if err = json.Unmarshal(reply.head, &rejected); err != nil {
			return nil, err
		}
		return nil, &rejected
	}
	return reply, nil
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
	cmd.Env = append(os.Environ(), workerDataDirEnv+"="+e.dataDir, workerLibraryDirEnv+"="+e.libraryDir,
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
	ready, err := e.worker.exchange(workerStartTimeout, nil)
	if err == nil && ready.kind != replyReady {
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

// exchange sends the request, if any, and returns the reply. It kills the process, which makes both fail, once the
// timeout ends.
func (w *worker) exchange(timeout time.Duration, request *message) (*message, error) {
	timer := time.AfterFunc(timeout, w.kill)
	defer timer.Stop()
	if request != nil {
		if err := writeMessage(w.in, request); err != nil {
			return nil, err
		}
	}
	return readMessage(w.out)
}
