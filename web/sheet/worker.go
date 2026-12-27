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
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"

	"github.com/richardwilkes/gcs/v5/model/gurps"
)

// Environment variables that make the process a worker.
const (
	workerDataDirEnv     = "GCSWEB_WORKER_DATA_DIR"
	workerLibraryDirEnv  = "GCSWEB_WORKER_LIBRARY_DIR"
	workerMemoryLimitEnv = "GCSWEB_WORKER_MEMORY_LIMIT"
)

// The kinds of requests. Those that change a character are answered with its file as well.
const (
	requestLoad       = 'L' // The head is empty and the body is a character file
	requestEdit       = 'E' // The head is an edit and the body is a character file
	requestNew        = 'N' // The head is a newRequest and the body is empty
	requestParts      = 'P' // The head is a take edit and the body is a character file
	requestTemplate   = 'T' // The head is a template edit and the body is a character file
	requestDetails    = 'D' // The head is an edit that names an item and the body is a character file
	requestCalculate  = 'C' // The head is a calculateRequest and the body is a character file
	requestExport     = 'X' // The head is an exportRequest and the body is a character file
	requestTransfer   = 'M' // The head is a Transfer and the body is transferFiles
	requestImportLoot = 'G' // The body is a loot file
	requestExportLoot = 'O' // The body is a character file
	requestLibrary    = 'B' // Both are empty
)

// The kinds of replies.
const (
	replyReady      = 'R'
	replySheet      = 'S' // The head is a Sheet and the body is a character file, or empty if it is unchanged
	replyInvalid    = 'I' // The head says what is wrong with the file
	replyRejected   = 'E' // The head is an EditError
	replyParts      = 'P' // The head is a list of Parts
	replyTemplate   = 'T' // The head is a Template
	replyDetails    = 'D' // The head is a Details
	replyCalculated = 'C' // The head is a Calculation
	replyExport     = 'X' // The head is a file name and the body is that file
	replyTransfer   = 'M' // The body is transferFiles
	replyLoot       = 'O' // The body is a loot file
	replyLibrary    = 'B' // The head is a list of LibraryItems
)

// message is a kind followed by the head and the body, each of which follows its length.
type message struct {
	head []byte
	body []byte
	kind byte
}

type newRequest struct {
	Name   string `json:"name"`
	Player string `json:"player"`
	Points string `json:"points"`
	Reason string `json:"reason"`
}

// RunWorkerIfRequested turns the process into a worker if an Engine started it as one, and then never returns. An
// Engine runs the current executable, so any that uses one must call this before anything else.
func RunWorkerIfRequested() {
	dataDir, ok := os.LookupEnv(workerDataDirEnv)
	if !ok {
		return
	}
	if err := runWorker(dataDir); err != nil {
		slog.Error("sheet worker failed", "error", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func runWorker(dataDir string) error {
	limit, err := strconv.ParseUint(os.Getenv(workerMemoryLimitEnv), 10, 64)
	if err != nil {
		return err
	}
	if err = limitMemory(limit); err != nil {
		return err
	}
	out := os.Stdout
	os.Stdout = os.Stderr // Anything else that writes there would corrupt the replies
	gurps.SettingsPath = filepath.Join(dataDir, "gcs_prefs.json")
	useLibrary(os.Getenv(workerLibraryDirEnv))
	if err = writeMessage(out, &message{kind: replyReady}); err != nil {
		return err
	}
	requests := make(chan *message)
	go func() {
		// Read apart from the calculations, so that the worker ends with the server even if one of them hangs.
		in := bufio.NewReader(os.Stdin)
		for {
			request, readErr := readMessage(in)
			if readErr != nil {
				os.Exit(0)
			}
			requests <- request
		}
	}()
	for request := range requests {
		reply, handleErr := handle(request)
		if handleErr != nil {
			if rejected, ok := errors.AsType[*EditError](handleErr); ok {
				reply = &message{kind: replyRejected}
				if reply.head, err = json.Marshal(rejected); err != nil {
					return err
				}
			} else {
				reply = &message{kind: replyInvalid, head: []byte(handleErr.Error())}
			}
		}
		if err = writeMessage(out, reply); err != nil {
			return err
		}
	}
	return nil
}

func handle(request *message) (reply *message, err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic while calculating a character", "panic", r, "stack", string(debug.Stack()))
			reply = nil
			err = fmt.Errorf("%w: %v", ErrInvalid, r)
		}
	}()
	if request.kind == requestLibrary {
		items, readErr := readLibrary()
		if readErr != nil {
			return nil, readErr
		}
		reply = &message{kind: replyLibrary}
		reply.head, err = json.Marshal(items)
		return reply, err
	}
	if reply, err = handleLoot(request); reply != nil || err != nil {
		return reply, err
	}
	var e *gurps.Entity
	changed := false
	switch request.kind {
	case requestNew:
		var data newRequest
		if err = json.Unmarshal(request.head, &data); err != nil {
			return nil, err
		}
		if e, err = newCharacter(data.Name, data.Player, data.Points, data.Reason); err != nil {
			return nil, err
		}
		changed = true
	case requestImportLoot:
		if e, err = parseLoot(request.body); err != nil {
			return nil, err
		}
		changed = true
	default:
		if e, err = parse(request.body); err != nil {
			return nil, err
		}
	}
	var change edit
	switch request.kind {
	case requestCalculate:
		var data calculateRequest
		if json.Unmarshal(request.head, &data) != nil {
			return nil, &EditError{Code: CodeBadEdit}
		}
		calculated, calculateErr := data.calculate(e)
		return answerWith(replyCalculated, calculated, calculateErr)
	case requestExport:
		var data exportRequest
		if err = json.Unmarshal(request.head, &data); err != nil {
			return nil, err
		}
		return data.export(e)
	case requestEdit, requestParts, requestTemplate, requestDetails:
		if json.Unmarshal(request.head, &change) != nil {
			return nil, &EditError{Code: CodeBadEdit}
		}
	}
	switch request.kind {
	case requestParts:
		parts, partsErr := change.partsToDecide(e)
		return answerWith(replyParts, parts, partsErr)
	case requestTemplate:
		template, templateErr := change.viewTemplate(e)
		return answerWith(replyTemplate, template, templateErr)
	case requestDetails:
		details, detailsErr := change.viewDetails(e)
		return answerWith(replyDetails, details, detailsErr)
	case requestEdit:
		if changed, err = apply(e, &change); err != nil {
			return nil, err
		}
	}
	reply = &message{kind: replySheet}
	if changed {
		if reply.body, err = save(e); err != nil {
			return nil, err
		}
	}
	reply.head, err = json.Marshal(build(e))
	return reply, err
}

// answerWith returns a reply with the JSON of the value as its head, unless there is an error.
func answerWith(kind byte, value any, err error) (*message, error) {
	if err != nil {
		return nil, err
	}
	head, err := json.Marshal(value)
	return &message{kind: kind, head: head}, err
}

func writeMessage(w io.Writer, m *message) error {
	if _, err := w.Write([]byte{m.kind}); err != nil {
		return err
	}
	for _, content := range [][]byte{m.head, m.body} {
		if err := binary.Write(w, binary.LittleEndian, uint32(len(content))); err != nil {
			return err
		}
		if _, err := w.Write(content); err != nil {
			return err
		}
	}
	return nil
}

func readMessage(r *bufio.Reader) (*message, error) {
	kind, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	m := &message{kind: kind}
	for _, content := range []*[]byte{&m.head, &m.body} {
		var size uint32
		if err = binary.Read(r, binary.LittleEndian, &size); err != nil {
			return nil, err
		}
		*content = make([]byte, size)
		if _, err = io.ReadFull(r, *content); err != nil {
			return nil, err
		}
	}
	return m, nil
}
