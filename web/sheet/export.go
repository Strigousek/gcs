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
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/gurps/export"
)

// exportDir is the directory of the library that holds the templates a character can be exported with.
const exportDir = "Output Templates"

// exportRequest asks for a character to be exported.
type exportRequest struct {
	Template string `json:"template"`
	// Name is that of the file to export to, without its extension. A template can put it in what it exports.
	Name string `json:"name"`
}

// ExportTemplates returns the names of the files in the library a character can be exported with.
func (e *Engine) ExportTemplates() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(e.libraryDir, exportDir))
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return names, err
}

// Export returns the character in data as the template with the given name makes it, and the name of a file to put that
// in, which starts with the given one. It fails as Edit does.
func (e *Engine) Export(ctx context.Context, data []byte, template, name string) (exported []byte, fileName string,
	err error,
) {
	names, err := e.ExportTemplates()
	if err != nil {
		return nil, "", err
	}
	if !slices.Contains(names, template) {
		return nil, "", &EditError{Code: CodeNotInLibrary}
	}
	head, err := json.Marshal(&exportRequest{Template: template, Name: name})
	if err != nil {
		return nil, "", err
	}
	reply, err := e.request(ctx, &message{kind: requestExport, head: head, body: data})
	if err != nil {
		return nil, "", err
	}
	return reply.body, string(reply.head), nil
}

func (r *exportRequest) export(e *gurps.Entity) (reply *message, err error) {
	dir, err := os.MkdirTemp("", "gcsweb-export-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil && err == nil {
			err = removeErr
		}
	}()
	name := r.Name + filepath.Ext(r.Template)
	template := filepath.Join(os.Getenv(workerLibraryDirEnv), exportDir, r.Template)
	if err = export.Export(e, template, filepath.Join(dir, name)); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	reply = &message{kind: replyExport}
	if len(files) == 1 {
		reply.head = []byte(name)
		reply.body, err = os.ReadFile(filepath.Join(dir, name))
		return reply, err
	}
	// Some templates put the portrait in a file of its own.
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	if err = archive.AddFS(os.DirFS(dir)); err != nil {
		return nil, err
	}
	if err = archive.Close(); err != nil {
		return nil, err
	}
	reply.head = []byte(r.Name + ".zip")
	reply.body = buffer.Bytes()
	return reply, nil
}
