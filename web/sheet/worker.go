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
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"github.com/richardwilkes/gcs/v5/model/gurps"
)

// Environment variables that make the process a worker.
const (
	workerDataDirEnv     = "GCSWEB_WORKER_DATA_DIR"
	workerMemoryLimitEnv = "GCSWEB_WORKER_MEMORY_LIMIT"
)

// The kinds of messages a worker sends. Each is followed by the length of its content and the content.
const (
	replyReady   = 'R'
	replySheet   = 'S'
	replyInvalid = 'I'
)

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
	gurps.GlobalSettings()
	if err = writeMessage(out, replyReady, nil); err != nil {
		return err
	}
	requests := make(chan []byte)
	go func() {
		// Read apart from the calculations, so that the worker ends with the server even if one of them hangs.
		in := bufio.NewReader(os.Stdin)
		for {
			data, readErr := readContent(in)
			if readErr != nil {
				os.Exit(0)
			}
			requests <- data
		}
	}()
	for data := range requests {
		kind := byte(replySheet)
		var content []byte
		sheet, loadErr := load(data)
		if loadErr != nil {
			kind = replyInvalid
			content = []byte(loadErr.Error())
		} else if content, err = json.Marshal(sheet); err != nil {
			return err
		}
		if err = writeMessage(out, kind, content); err != nil {
			return err
		}
	}
	return nil
}

func writeContent(w io.Writer, content []byte) error {
	if err := binary.Write(w, binary.LittleEndian, uint32(len(content))); err != nil {
		return err
	}
	_, err := w.Write(content)
	return err
}

func readContent(r io.Reader) ([]byte, error) {
	var size uint32
	if err := binary.Read(r, binary.LittleEndian, &size); err != nil {
		return nil, err
	}
	content := make([]byte, size)
	_, err := io.ReadFull(r, content)
	return content, err
}

func writeMessage(w io.Writer, kind byte, content []byte) error {
	if _, err := w.Write([]byte{kind}); err != nil {
		return err
	}
	return writeContent(w, content)
}

func readMessage(r *bufio.Reader) (kind byte, content []byte, err error) {
	if kind, err = r.ReadByte(); err != nil {
		return 0, nil, err
	}
	content, err = readContent(r)
	return kind, content, err
}
